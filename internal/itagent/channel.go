package itagent

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/x509roots/fallback/bundle"
)

const (
	// DirectoryOrigin is fixed in the program. No flag, profile or environment variable changes it.
	DirectoryOrigin  = "https://api.uteamup.com"
	maxReply         = 64 * 1024
	requestTimeout   = 30 * time.Second
	messageForValues = "Values"
)

var (
	// errDenied covers waiting for approval, revoked, expired and quarantined. The server
	// answers all of them the same way on purpose.
	errDenied           = errors.New("UteamUP has not given this server access")
	errRecipientChanged = errors.New("the encryption key of this UteamUP environment changed; nothing was sent. Contact UteamUP support before enrolling again")
	originPattern       = regexp.MustCompile(`^https://(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)*api\.uteamup\.com$`)
	readNames           = []string{"uptime", "cpu", "memory", "disks", "services", "reboot"}
)

// validOrigin accepts only UteamUP's own HTTPS API hosts, without port, path or credentials.
func validOrigin(origin string) error {
	if len(origin) > 253 || !originPattern.MatchString(origin) {
		return errors.New("the API address did not come from UteamUP")
	}
	return nil
}

func validProxy(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("--proxy must look like http://proxy.example.com:8080, without a user name or password")
	}
	return u, nil
}

// publicRoots is the public Web PKI list compiled into the program. Certificates added to
// the operating system, for example by a TLS inspection proxy, are deliberately not trusted.
func publicRoots() *x509.CertPool {
	pool := x509.NewCertPool()
	for root := range bundle.Roots() {
		cert, err := x509.ParseCertificate(root.Certificate)
		if err != nil {
			continue
		}
		if root.Constraint != nil {
			pool.AddCertWithConstraint(cert, root.Constraint)
		} else {
			pool.AddCert(cert)
		}
	}
	return pool
}

type directoryReply struct {
	Origin      string `json:"apiOrigin"`
	Environment string `json:"environmentGuid"`
}

type challengeReply struct {
	Nonce       string   `json:"nonce"`
	Ticket      string   `json:"ticket"`
	Environment string   `json:"environmentGuid"`
	Recipient   string   `json:"recipientSpki"`
	Reads       []string `json:"reads"`
}

type channel struct {
	state *State
	http  *http.Client
	skew  time.Duration
	now   func() time.Time
}

// tune lets tests supply their own roots and dialer. Production passes nil.
func newChannel(state *State, tune func(*http.Transport)) (*channel, error) {
	cert, err := state.tlsCertificate()
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS13,
			RootCAs:    publicRoots(),
			// Certificates alone would be skipped when the server lists CAs that did not issue it.
			GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return cert, nil },
		},
		TLSHandshakeTimeout: 15 * time.Second,
		IdleConnTimeout:     30 * time.Second,
		MaxIdleConns:        2,
	}
	if state.Proxy != "" {
		proxy, err := validProxy(state.Proxy)
		if err != nil {
			return nil, err
		}
		// CONNECT only: the TLS session still runs between this server and UteamUP.
		transport.Proxy = http.ProxyURL(proxy)
	}
	if tune != nil {
		tune(transport)
	}
	return &channel{state: state, now: time.Now, http: &http.Client{
		Transport: transport, Timeout: requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *channel) post(ctx context.Context, origin, action string, body, reply any) error {
	if err := validOrigin(origin); err != nil {
		return err
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	defer clear(payload)
	address := origin + "/api/itmanagement/agent-channel/" + c.state.Tenant + "/" + c.state.Agent + "/" + action
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	// Before the headers are written the server cannot have acted on the request.
	var written atomic.Bool
	request = request.WithContext(httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		WroteHeaders: func() { written.Store(true) },
	}))
	response, err := c.http.Do(request)
	if err != nil {
		if err = connectionError(origin, err); written.Load() {
			return lostError{err}
		}
		return err
	}
	defer response.Body.Close()
	if date, err := http.ParseTime(response.Header.Get("Date")); err == nil {
		c.skew = c.now().Sub(date)
	}
	switch response.StatusCode {
	case http.StatusOK, http.StatusNoContent:
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return errDenied
	default:
		if err = fmt.Errorf("UteamUP answered with status %d", response.StatusCode); response.StatusCode >= 500 {
			return lostError{err}
		}
		return err
	}
	if reply == nil {
		if response.StatusCode != http.StatusNoContent {
			return errors.New("UteamUP did not confirm the request")
		}
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, maxReply+1))
	if err != nil || len(data) > maxReply || json.Unmarshal(data, reply) != nil {
		return errors.New("the answer did not come from UteamUP in the expected form")
	}
	return nil
}

func connectionError(origin string, err error) error {
	host := strings.TrimPrefix(origin, "https://")
	var unknown x509.UnknownAuthorityError
	var wrongHost x509.HostnameError
	var invalid x509.CertificateInvalidError
	switch {
	case errors.As(err, &unknown), errors.As(err, &wrongHost):
		return fmt.Errorf("the connection to %s is being opened on the way, probably by a proxy or TLS inspection. Nothing was sent. Exempt %s from TLS inspection", host, host)
	case errors.As(err, &invalid) && invalid.Reason == x509.Expired:
		return fmt.Errorf("the certificate of %s is not valid at this server's time. Check the clock on this server", host)
	}
	// The URL in a net/http error repeats the tenant and agent GUIDs. Keep only the cause.
	var wrapped *url.Error
	if errors.As(err, &wrapped) {
		err = wrapped.Err
	}
	return fmt.Errorf("could not reach %s: %w", host, err)
}

func (c *channel) directory(ctx context.Context, code string) (directoryReply, error) {
	body := map[string]string{}
	if code != "" {
		body["code"] = code
	}
	var reply directoryReply
	if err := c.post(ctx, DirectoryOrigin, "directory", body, &reply); err != nil {
		return reply, err
	}
	if err := validOrigin(reply.Origin); err != nil {
		return directoryReply{}, err
	}
	environment, err := ParseGUID(reply.Environment)
	if err != nil {
		return directoryReply{}, errors.New("UteamUP did not name the environment")
	}
	reply.Environment = environment
	return reply, nil
}

func (c *channel) enroll(ctx context.Context, code, version, platform string, proof *Proof) error {
	signing, recipient, err := c.state.publicKeys()
	if err != nil {
		return err
	}
	return c.post(ctx, c.state.Origin, "enroll", map[string]any{
		"code": code, "installationGuid": c.state.Installation, "keyGenerationGuid": c.state.KeyGeneration,
		"name": c.state.Name, "platform": platform, "version": version, "keyStorage": keyStorage,
		"signingSpki":   base64.StdEncoding.EncodeToString(signing),
		"recipientSpki": base64.StdEncoding.EncodeToString(recipient), "proof": proof,
	}, nil)
}

func (c *channel) challenge(ctx context.Context, installation string) (challengeReply, []byte, error) {
	var reply challengeReply
	err := c.post(ctx, c.state.Origin, "challenge",
		map[string]string{"installationGuid": installation, "keyGenerationGuid": c.state.KeyGeneration}, &reply)
	if err != nil {
		return reply, nil, err
	}
	environment, err := ParseGUID(reply.Environment)
	if err != nil || environment != c.state.Environment {
		return reply, nil, errors.New("the answer came from another UteamUP environment")
	}
	if reply.Nonce, err = ParseGUID(reply.Nonce); err != nil || reply.Ticket == "" || len(reply.Ticket) > 1024 {
		return reply, nil, errors.New("the answer did not come from UteamUP in the expected form")
	}
	// A name this version does not know is never collected.
	reply.Reads = slices.DeleteFunc(reply.Reads, func(name string) bool { return !slices.Contains(readNames, name) })
	spki, err := base64.StdEncoding.DecodeString(reply.Recipient)
	if err != nil {
		return reply, nil, errors.New("UteamUP sent an encryption key this agent does not accept")
	}
	if _, err = parseRecipient(spki); err != nil {
		return reply, nil, err
	}
	if pinned, known := c.state.Recipients[environment]; known && !bytes.Equal(pinned, spki) {
		return reply, nil, errRecipientChanged
	}
	return reply, spki, nil
}

func (c *channel) values(ctx context.Context, challenge challengeReply, spki, payload []byte) error {
	signer, err := c.state.signer()
	if err != nil {
		return err
	}
	envelope, err := seal(c.state.scope(), messageForValues, challenge.Nonce, payload, signer, spki)
	if err != nil {
		return err
	}
	return c.post(ctx, c.state.Origin, "values", map[string]string{
		"installationGuid": c.state.Installation, "keyGenerationGuid": c.state.KeyGeneration,
		"ticket": challenge.Ticket, "envelope": envelope,
	}, nil)
}

// lostError marks a request that may have been carried out even though no answer arrived.
type lostError struct{ error }

func (e lostError) Unwrap() error { return e.error }

func unanswered(err error) bool {
	var lost lostError
	return errors.As(err, &lost)
}
