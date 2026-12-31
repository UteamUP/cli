// Package itagent is the opt-in, read-only host agent behind "uteamup it agent".
// It enrolls one server, waits for a person to approve it, and sends only the readings
// that person switched on. It never listens on a port and never runs a command it was sent.
package itagent

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const certificateLifetime = 365 * 24 * time.Hour

var (
	guidPattern    = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	codePattern    = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)
)

const emptyGUID = "00000000-0000-0000-0000-000000000000"

// ParseGUID returns the lowercase hyphenated form the channel signs over.
func ParseGUID(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if !guidPattern.MatchString(value) || value == emptyGUID {
		return "", errors.New("must be a GUID")
	}
	return value, nil
}

func newGUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand never returns an error
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// ValidVersion reports whether value is the plain major.minor.patch the server accepts.
func ValidVersion(value string) bool { return versionPattern.MatchString(value) }

func versionLess(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range 3 {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m < n
		}
	}
	return false
}

// State is the enrollment, including the private keys. It exists only on this server.
type State struct {
	Schema         int       `json:"schema"`
	Tenant         string    `json:"tenantGuid"`
	Agent          string    `json:"agentGuid"`
	Installation   string    `json:"installationGuid"`
	KeyGeneration  string    `json:"keyGenerationGuid"`
	Name           string    `json:"name"`
	Machine        string    `json:"machine"`
	Origin         string    `json:"apiOrigin"`
	Environment    string    `json:"environmentGuid"`
	Proxy          string    `json:"proxy,omitempty"`
	Certificate    []byte    `json:"certificate"`
	TLSKey         []byte    `json:"tlsKey"`
	SigningKey     []byte    `json:"signingKey"`
	RecipientKey   []byte    `json:"recipientKey"`
	QueueKey       []byte    `json:"queueKey"`
	Version        string    `json:"agentVersion"`
	MinimumVersion string    `json:"minimumVersion,omitempty"`
	LastRelease    time.Time `json:"lastRelease,omitzero"`
	// Recipients pins the public key of each environment this server has been moved to.
	Recipients map[string][]byte `json:"recipients,omitempty"`
}

func newState(tenant, agent, name, machine string, now time.Time) (*State, error) {
	s := &State{Schema: 1, Tenant: tenant, Agent: agent, Installation: newGUID(), KeyGeneration: newGUID(),
		Name: name, Machine: machine, QueueKey: make([]byte, 32), Recipients: map[string][]byte{}}
	_, _ = rand.Read(s.QueueKey)

	tlsKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	signing, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	recipient, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return nil, err
	}
	for _, k := range []struct {
		out *[]byte
		key any
	}{{&s.TLSKey, tlsKey}, {&s.SigningKey, signing}, {&s.RecipientKey, recipient}} {
		if *k.out, err = x509.MarshalPKCS8PrivateKey(k.key); err != nil {
			return nil, err
		}
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return nil, err
	}
	// The subject carries no host or company name: TLS metadata may be logged on the way.
	leaf := &x509.Certificate{
		SerialNumber: serial.Add(serial, big.NewInt(1)), Subject: pkix.Name{CommonName: s.Installation},
		NotBefore: now.Add(-24 * time.Hour), NotAfter: now.Add(certificateLifetime),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	s.Certificate, err = x509.CreateCertificate(rand.Reader, leaf, leaf, &tlsKey.PublicKey, tlsKey)
	return s, err
}

func (s *State) valid() error {
	for _, g := range []string{s.Tenant, s.Agent, s.Installation, s.KeyGeneration, s.Environment} {
		if v, err := ParseGUID(g); err != nil || v != g {
			return errors.New("the saved enrollment is damaged")
		}
	}
	if s.Schema != 1 || len(s.QueueKey) != 32 || s.Machine == "" {
		return errors.New("the saved enrollment is damaged")
	}
	return validOrigin(s.Origin)
}

func (s *State) scope() string {
	return strings.Join([]string{s.Tenant, s.Environment, s.Agent, s.Installation, s.KeyGeneration}, "/")
}

func (s *State) tlsCertificate() (*tls.Certificate, error) {
	key, err := x509.ParsePKCS8PrivateKey(s.TLSKey)
	if err != nil {
		return nil, errors.New("the saved connection key is damaged")
	}
	leaf, err := x509.ParseCertificate(s.Certificate)
	if err != nil {
		return nil, errors.New("the saved certificate is damaged")
	}
	return &tls.Certificate{Certificate: [][]byte{s.Certificate}, PrivateKey: key, Leaf: leaf}, nil
}

func (s *State) signer() (*ecdsa.PrivateKey, error) {
	key, err := x509.ParsePKCS8PrivateKey(s.SigningKey)
	if signer, ok := key.(*ecdsa.PrivateKey); err == nil && ok && signer.Curve == elliptic.P256() {
		return signer, nil
	}
	return nil, errors.New("the saved signing key is damaged")
}

func (s *State) publicKeys() (signing, recipient []byte, err error) {
	signer, err := s.signer()
	if err != nil {
		return nil, nil, err
	}
	key, err := x509.ParsePKCS8PrivateKey(s.RecipientKey)
	receiver, ok := key.(*rsa.PrivateKey)
	if err != nil || !ok {
		return nil, nil, errors.New("the saved recipient key is damaged")
	}
	if signing, err = x509.MarshalPKIXPublicKey(&signer.PublicKey); err != nil {
		return nil, nil, err
	}
	recipient, err = x509.MarshalPKIXPublicKey(&receiver.PublicKey)
	return signing, recipient, err
}

func (s *State) certificateExpires() time.Time {
	leaf, err := x509.ParseCertificate(s.Certificate)
	if err != nil {
		return time.Time{}
	}
	return leaf.NotAfter
}

// machineHash keeps the raw hardware identifiers out of the saved state.
func machineHash(parts ...string) string {
	sum := sha256.Sum256([]byte("uteamup-agent-machine-v1\n" + strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

// hostName turns the computer name into the DNS-style label a reviewer sees.
func hostName(raw string) string {
	var b strings.Builder
	for _, c := range raw {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' {
			b.WriteRune(c)
		} else {
			b.WriteByte('-')
		}
	}
	name := strings.Trim(b.String(), "-.")
	if len(name) > 128 {
		name = strings.TrimRight(name[:128], "-.")
	}
	return name
}
