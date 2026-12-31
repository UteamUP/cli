//go:build !windows

package itagent

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testTenant    = "11111111-1111-4111-8111-111111111111"
	testAgent     = "22222222-2222-4222-8222-222222222222"
	sharedEnv     = "33333333-3333-4333-8333-333333333333"
	dedicatedEnv  = "44444444-4444-4444-8444-444444444444"
	dedicatedHost = "vesturberg.api.uteamup.com"
	testVersion   = "6.7.0"
)

var testCode = strings.Repeat("a1", 32)

// backend mimics the P69 agent channel, including its uniform 404 and one-time tickets.
type backend struct {
	t          *testing.T
	mu         sync.Mutex
	roots      *x509.CertPool
	address    string
	key        *rsa.PrivateKey
	state      string
	pin        [32]byte
	enrolled   map[string]string
	origin     string
	env        string
	reads      []string
	tickets    map[string]string
	samples    []sample
	raw        []string
	hits       []string
	down       map[string]bool
	refuse     int
	proof      Proof
	loseEnroll bool
}

func newBackend(t *testing.T) *backend {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	must(t, err)
	b := &backend{t: t, key: key, state: "issued", origin: DirectoryOrigin, env: sharedEnv,
		tickets: map[string]string{}, down: map[string]bool{}, roots: x509.NewCertPool()}

	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	must(t, err)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test root"}, IsCA: true, BasicConstraintsValid: true,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	must(t, err)
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: []string{"api.uteamup.com", dedicatedHost},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, &caKey.PublicKey, caKey)
	must(t, err)
	root, err := x509.ParseCertificate(caDER)
	must(t, err)
	b.roots.AddCert(root)

	server := httptest.NewUnstartedServer(b)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leafDER}, PrivateKey: caKey}},
		ClientAuth: tls.RequestClientCert, ClientCAs: b.roots} // the advertised CA did not issue the agent's certificate
	server.StartTLS()
	t.Cleanup(server.Close)
	b.address = server.Listener.Addr().String()
	return b
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (b *backend) tune(transport *http.Transport) {
	transport.TLSClientConfig.RootCAs = b.roots
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, b.address)
	}
}

func (b *backend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	defer b.mu.Unlock()
	action := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	b.hits = append(b.hits, r.Host+" "+action)
	if b.down[r.Host] {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	var fields map[string]json.RawMessage
	valid := json.NewDecoder(r.Body).Decode(&fields) == nil
	if raw, ok := fields["proof"]; ok {
		valid = valid && action == "enroll" && json.Unmarshal(raw, &b.proof) == nil
		delete(fields, "proof")
	}
	body := map[string]string{}
	for name, raw := range fields {
		var text string
		valid = valid && json.Unmarshal(raw, &text) == nil
		body[name] = text
	}
	if !valid || r.Method != http.MethodPost || r.TLS.Version != tls.VersionTLS13 ||
		len(r.TLS.PeerCertificates) != 1 || r.URL.Path != "/api/itmanagement/agent-channel/"+testTenant+"/"+testAgent+"/"+action {
		http.NotFound(w, r)
		return
	}
	leaf := r.TLS.PeerCertificates[0]
	peer := b.state == "active" && sha256.Sum256(leaf.Raw) == b.pin
	mine := peer && "https://"+r.Host == b.origin && body["keyGenerationGuid"] == b.enrolled["keyGenerationGuid"]
	if mine && (action == "challenge" || action == "values") && body["installationGuid"] != b.enrolled["installationGuid"] {
		b.state = "quarantined"
		mine = false
	}
	reply := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch {
	case action == "directory" && (peer || b.state == "issued" && body["code"] == testCode):
		reply(map[string]string{"apiOrigin": b.origin, "environmentGuid": b.env})
	case action == "enroll" && b.state == "issued" && body["code"] == testCode:
		if len(body) != 9 || !b.genuine(&b.proof) || body["platform"] != runtime.GOOS || !ValidVersion(body["version"]) || leaf.IsCA ||
			!slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageClientAuth) || leaf.KeyUsage&x509.KeyUsageDigitalSignature == 0 {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		b.state, b.enrolled, b.pin = "pending", body, sha256.Sum256(leaf.Raw)
		if b.loseEnroll {
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(http.StatusNoContent)
	case action == "challenge" && mine:
		nonce, ticket := newGUID(), newGUID()
		b.tickets[ticket] = nonce
		spki, _ := x509.MarshalPKIXPublicKey(&b.key.PublicKey)
		reply(map[string]any{"nonce": nonce, "ticket": ticket, "environmentGuid": b.env,
			"recipientSpki": base64.StdEncoding.EncodeToString(spki), "reads": append([]string{}, b.reads...)})
	case action == "values" && mine && b.refuse > 0:
		b.refuse--
		http.NotFound(w, r)
	case action == "values" && mine && b.tickets[body["ticket"]] != "":
		nonce := b.tickets[body["ticket"]]
		delete(b.tickets, body["ticket"])
		payload, err := b.open(nonce, body["envelope"])
		var s sample
		if err != nil || json.Unmarshal(payload, &s) != nil || !b.genuine(s.Proof) || len(b.samples) > 0 && s.Sequence <= b.samples[len(b.samples)-1].Sequence {
			b.t.Errorf("refused envelope: %v", err)
			http.NotFound(w, r)
			return
		}
		b.samples, b.raw = append(b.samples, s), append(b.raw, string(payload))
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

// genuine is the P101 rule: the proof names this very test program and no invented block.
func (b *backend) genuine(p *Proof) bool {
	program, err := os.Executable()
	must(b.t, err)
	digest, err := fileDigest(program)
	must(b.t, err)
	return p != nil && *p == Proof{Arch: runtime.GOARCH, SHA256: digest}
}

// open follows the P91 receive rules independently of seal.
func (b *backend) open(nonce, envelope string) ([]byte, error) {
	parts := strings.Split(envelope, ".")
	if len(parts) != 5 {
		return nil, errors.New("parts")
	}
	raw := make([][]byte, 5)
	for i, p := range parts {
		var err error
		if raw[i], err = base64.RawURLEncoding.DecodeString(p); err != nil {
			return nil, err
		}
	}
	if string(raw[0]) != `{"alg":"RSA-OAEP-256","enc":"A256GCM","cty":"JOSE"}` || len(raw[2]) != 12 || len(raw[4]) != 16 {
		return nil, errors.New("outer")
	}
	key, err := rsa.DecryptOAEP(sha256.New(), nil, b.key, raw[1], nil)
	if err != nil {
		return nil, err
	}
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	inner, err := aead.Open(nil, raw[2], append(raw[3], raw[4]...), []byte(parts[0]))
	if err != nil {
		return nil, err
	}
	jws := strings.Split(string(inner), ".")
	spki, _ := x509.MarshalPKIXPublicKey(&b.key.PublicKey)
	audience := sha256.Sum256(spki)
	want := fmt.Sprintf(`{"alg":"ES256","typ":"uteamup-it-v1","scope":"%s/%s/%s/%s/%s","kind":"Values","nonce":"%s","recipient":"%s"}`,
		testTenant, b.env, testAgent, b.enrolled["installationGuid"], b.enrolled["keyGenerationGuid"], nonce, base64.RawURLEncoding.EncodeToString(audience[:]))
	if len(jws) != 3 || jws[0] != base64.RawURLEncoding.EncodeToString([]byte(want)) {
		return nil, errors.New("inner header")
	}
	signer, err := base64.StdEncoding.DecodeString(b.enrolled["signingSpki"])
	if err != nil {
		return nil, err
	}
	public, err := x509.ParsePKIXPublicKey(signer)
	if err != nil {
		return nil, err
	}
	signature, _ := base64.RawURLEncoding.DecodeString(jws[2])
	digest := sha256.Sum256([]byte(jws[0] + "." + jws[1]))
	if len(signature) != 64 || !ecdsa.Verify(public.(*ecdsa.PublicKey), digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		return nil, errors.New("signature")
	}
	return base64.RawURLEncoding.DecodeString(jws[1])
}

func options() EnrollOptions {
	return EnrollOptions{Platform: runtime.GOOS, Tenant: strings.ToUpper(testTenant), Agent: testAgent, Name: "web_01 prod", Version: testVersion,
		Code: func() ([]byte, error) { return []byte(testCode), nil }}
}

func testStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "agent"), true)
	must(t, err)
	return store
}

func enrolled(t *testing.T, b *backend) (*Store, *Enrollment) {
	t.Helper()
	if _, err := machineID(t.Context()); err != nil && runtime.GOOS == "linux" {
		t.Skip("this container has no machine identity")
	}
	store := testStore(t)
	result, err := enroll(t.Context(), store, options(), b.tune)
	must(t, err)
	return store, result
}

func full(context.Context, []string) sample {
	uptime, cpu, reboot, inodes := int64(5), 12.5, true, int64(7)
	return sample{Uptime: &uptime, CPU: &cpu, Memory: &cpu, Reboot: &reboot,
		Disks: []disk{{"root", 100, 40, &inodes}}, Services: []service{{"nginx", running}}}
}

func started(t *testing.T, b *backend, store *Store) *agent {
	t.Helper()
	a, err := newAgent(store, testVersion, b.tune)
	must(t, err)
	a.collect, a.cpuTime = full, func() time.Duration { return 0 }
	return a
}

func TestEnrollThenApprovalThenOptIn(t *testing.T) {
	b := newBackend(t)
	store, result := enrolled(t, b)
	if b.enrolled["installationGuid"] != result.Installation || b.enrolled["keyGenerationGuid"] != result.KeyGeneration || result.Installation == result.KeyGeneration {
		t.Fatalf("the reviewer would compare different GUIDs: %+v %+v", result, b.enrolled)
	}
	if b.enrolled["name"] != "web-01-prod" || b.enrolled["keyStorage"] != keyStorage {
		t.Fatalf("enrollment: %+v", b.enrolled)
	}
	saved, err := store.read(stateFile)
	must(t, err)
	if strings.Contains(string(saved), testCode) {
		t.Fatal("the setup code was saved")
	}

	a := started(t, b, store)
	a.collect = func(context.Context, []string) sample { t.Fatal("read before approval"); return sample{} }
	must(t, a.cycle(t.Context()))
	if a.status.State != "waiting for approval" || len(b.samples) != 0 {
		t.Fatalf("pending: %+v", a.status)
	}

	b.state, a.nextTry = "active", time.Time{}
	asked := []string{"unset"}
	a.collect = func(ctx context.Context, reads []string) sample { asked = reads; return full(ctx, reads) }
	must(t, a.cycle(t.Context()))
	if len(asked) != 0 || len(b.raw) != 1 || a.status.State != "connected" {
		t.Fatalf("default is not off: asked %v sent %v", asked, b.raw)
	}
	var keys map[string]any
	must(t, json.Unmarshal([]byte(b.raw[0]), &keys))
	if len(keys) != 3 { // sequence, version and proof only
		t.Fatalf("sent without permission: %s", b.raw[0])
	}

	b.reads = []string{"cpu", "disks", "files"} // a permission this version does not know is ignored
	must(t, a.cycle(t.Context()))
	last := b.samples[len(b.samples)-1]
	if last.CPU == nil || len(last.Disks) != 1 || last.Uptime != nil || last.Memory != nil || last.Reboot != nil || last.Services != nil {
		t.Fatalf("permission not respected: %s", b.raw[len(b.raw)-1])
	}
	if slices.Contains(a.status.Reads, "files") {
		t.Fatal("unknown permission accepted")
	}
}

func TestEnrollRefusals(t *testing.T) {
	b := newBackend(t)
	for name, change := range map[string]func(*EnrollOptions){
		"platform": func(o *EnrollOptions) { o.Platform = "plan9" },
		"tenant":   func(o *EnrollOptions) { o.Tenant = "1" },
		"agent":    func(o *EnrollOptions) { o.Agent = emptyGUID },
		"version":  func(o *EnrollOptions) { o.Version = "dev" },
		"proxy":    func(o *EnrollOptions) { o.Proxy = "http://user:pw@proxy:1" },
	} {
		o := options()
		o.Code = func() ([]byte, error) { t.Errorf("%s: asked for the code", name); return nil, nil }
		change(&o)
		if _, err := enroll(t.Context(), testStore(t), o, b.tune); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if len(b.hits) != 0 {
		t.Fatalf("contacted the server: %v", b.hits)
	}

	store := testStore(t)
	o := options()
	o.Code = func() ([]byte, error) { return []byte(strings.Repeat("b2", 32)), nil }
	_, err := enroll(t.Context(), store, o, b.tune)
	if err == nil || strings.Contains(err.Error(), "b2b2") {
		t.Fatalf("wrong code: %v", err)
	}
	if _, err = store.LoadState(); !errors.Is(err, ErrNotEnrolled) {
		t.Fatalf("a refused enrollment was kept: %v", err)
	}
}

func TestLostEnrollAnswerKeepsTheKeys(t *testing.T) {
	b := newBackend(t)
	b.loseEnroll = true
	store, result := enrolled(t, b)
	if !result.Unconfirmed {
		t.Fatal("the lost answer was not reported")
	}
	b.state = "active"
	a := started(t, b, store)
	must(t, a.cycle(t.Context()))
	if len(b.samples) != 1 {
		t.Fatalf("the accepted enrollment does not work: %+v", a.status)
	}
	if _, err := enroll(t.Context(), store, options(), b.tune); err == nil {
		t.Fatal("a second enrollment replaced the keys")
	}
}

func TestInterceptedConnectionSendsNothing(t *testing.T) {
	b := newBackend(t)
	other := newBackend(t)
	tune := func(transport *http.Transport) { b.tune(transport); transport.TLSClientConfig.RootCAs = other.roots }
	_, err := enroll(t.Context(), testStore(t), options(), tune)
	if err == nil || !strings.Contains(err.Error(), "TLS inspection") || !strings.Contains(err.Error(), "api.uteamup.com") {
		t.Fatalf("error: %v", err)
	}
	if len(b.hits) != 0 {
		t.Fatalf("the code reached the interceptor: %v", b.hits)
	}
}

func TestOldTLSIsRefused(t *testing.T) {
	b := newBackend(t)
	tune := func(transport *http.Transport) {
		b.tune(transport)
		transport.TLSClientConfig.MaxVersion = tls.VersionTLS12
	}
	if _, err := enroll(t.Context(), testStore(t), options(), tune); err == nil || len(b.hits) != 0 {
		t.Fatalf("TLS 1.2: %v %v", err, b.hits)
	}
}

func TestMoveAndOutageNeverUseTheSharedEnvironment(t *testing.T) {
	b := newBackend(t)
	store, _ := enrolled(t, b)
	b.state, b.reads = "active", []string{"cpu"}
	a := started(t, b, store)
	must(t, a.cycle(t.Context()))

	// The company moves. The next round follows without a new enrollment.
	b.origin, b.env = "https://"+dedicatedHost, dedicatedEnv
	must(t, a.cycle(t.Context()))
	if a.state.Origin != b.origin || len(b.samples) != 2 || a.status.State != "connected" {
		t.Fatalf("did not follow the move: %+v", a.status)
	}

	b.down[dedicatedHost], b.hits = true, nil
	for range 3 {
		a.nextTry = time.Time{}
		must(t, a.cycle(t.Context()))
	}
	for _, hit := range b.hits {
		if strings.HasPrefix(hit, "api.uteamup.com") && !strings.HasSuffix(hit, " directory") {
			t.Fatalf("used the shared environment: %v", b.hits)
		}
	}
	if len(a.queue) != 3 || a.status.State != "not connected" || len(b.samples) != 2 {
		t.Fatalf("queue %d, %+v", len(a.queue), a.status)
	}
	sealed, err := store.read(queueFile)
	must(t, err)
	if strings.Contains(string(sealed), "cpuPercent") {
		t.Fatal("the queue is readable")
	}

	// The service restarts, the environment returns, and permission was withdrawn meanwhile.
	b.down[dedicatedHost], b.reads = false, nil
	a = started(t, b, store)
	must(t, a.cycle(t.Context()))
	if len(b.samples) != 6 || len(a.queue) != 0 {
		t.Fatalf("sent %d, waiting %d", len(b.samples), len(a.queue))
	}
	for _, s := range b.samples[2:] {
		if s.CPU != nil {
			t.Fatal("sent a waiting reading after permission was withdrawn")
		}
	}
}

func TestRevokedStopsReadingAndDeletesTheQueue(t *testing.T) {
	b := newBackend(t)
	store, _ := enrolled(t, b)
	b.state, b.reads = "active", []string{"cpu"}
	a := started(t, b, store)
	must(t, a.cycle(t.Context()))
	b.down["api.uteamup.com"] = true
	must(t, a.cycle(t.Context()))
	if len(a.queue) != 1 {
		t.Fatalf("queue %d", len(a.queue))
	}
	b.down["api.uteamup.com"], b.state, a.nextTry = false, "revoked", time.Time{}
	a.collect = func(context.Context, []string) sample { t.Fatal("read after revocation"); return sample{} }
	must(t, a.cycle(t.Context()))
	must(t, a.cycle(t.Context()))
	if _, err := os.Stat(store.path(queueFile)); !os.IsNotExist(err) || len(a.queue) != 0 || len(b.samples) != 1 || len(a.status.Reads) != 0 {
		t.Fatalf("revoked: %+v", a.status)
	}
}

func TestChangedEnvironmentKeyIsRefused(t *testing.T) {
	b := newBackend(t)
	store, _ := enrolled(t, b)
	b.state = "active"
	a := started(t, b, store)
	must(t, a.cycle(t.Context()))
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	must(t, err)
	b.key = key
	must(t, a.cycle(t.Context()))
	if len(b.samples) != 1 || !strings.Contains(a.status.Problem, "encryption key") {
		t.Fatalf("%+v", a.status)
	}
}

func TestCopiedServerQuarantinesTheEnrollment(t *testing.T) {
	b := newBackend(t)
	store, _ := enrolled(t, b)
	b.state = "active"
	a := started(t, b, store)
	a.reportCopy(t.Context())
	if b.state != "quarantined" {
		t.Fatalf("state %s", b.state)
	}
	must(t, a.cycle(t.Context()))
	if len(b.samples) != 0 {
		t.Fatal("a quarantined server sent readings")
	}
}

func TestRefusedReadingIsRetriedOnceThenDropped(t *testing.T) {
	b := newBackend(t)
	store, _ := enrolled(t, b)
	b.state, b.refuse = "active", 2
	a := started(t, b, store)
	must(t, a.cycle(t.Context()))
	if len(a.queue) != 0 || a.status.Dropped != 1 || len(b.samples) != 0 {
		t.Fatalf("%+v", a.status)
	}
	must(t, a.cycle(t.Context()))
	if len(b.samples) != 1 {
		t.Fatal("one refused reading blocked the rest")
	}
}

func TestQueueIsBoundedAndSequenceNeverGoesBack(t *testing.T) {
	b := newBackend(t)
	store, _ := enrolled(t, b)
	a := started(t, b, store)
	a.progress.Approved = true
	future := time.Now().Add(48 * time.Hour)
	a.now = func() time.Time { return future }
	for range maxQueue + 5 {
		a.taken = false
		a.enqueue(t.Context(), false)
	}
	if len(a.queue) != maxQueue || a.status.Dropped != 5 {
		t.Fatalf("queue %d dropped %d", len(a.queue), a.status.Dropped)
	}
	last := a.progress.Sequence
	a = started(t, b, store) // the clock is corrected backwards
	a.enqueue(t.Context(), false)
	if a.progress.Sequence <= last || len(a.queue) != maxQueue {
		t.Fatalf("sequence %d after %d, queue %d", a.progress.Sequence, last, len(a.queue))
	}
	must(t, os.Remove(store.path(progressFile))) // a lost file must not restart from one
	a = started(t, b, store)
	a.progress.Approved = true
	a.enqueue(t.Context(), false)
	if a.progress.Sequence < time.Now().Add(-time.Minute).UnixMilli() {
		t.Fatalf("sequence restarted at %d", a.progress.Sequence)
	}
}

func TestDeliberateStops(t *testing.T) {
	b := newBackend(t)
	store, _ := enrolled(t, b)
	a := started(t, b, store)
	a.now = func() time.Time { return time.Now().Add(certificateLifetime + time.Hour) }
	if err := a.cycle(t.Context()); !Stopped(err) || a.status.State != "stopped" {
		t.Fatalf("expired: %v", err)
	}
	a = started(t, b, store)
	a.state.MinimumVersion = "6.7.1"
	if err := a.cycle(t.Context()); !Stopped(err) {
		t.Fatalf("withdrawn: %v", err)
	}
}

func TestAgentRestsWhenItUsesTooMuch(t *testing.T) {
	b := newBackend(t)
	store, _ := enrolled(t, b)
	a := started(t, b, store)
	now, used := time.Now(), time.Duration(0)
	a.cpuTime = func() time.Duration { return used }
	for i := range 7 {
		if resting := a.tooBusy(now); resting != (i >= cpuStrikes) {
			t.Fatalf("round %d: resting %v", i, resting)
		}
		now, used = now.Add(time.Minute), used+20*time.Second
	}
	if a.tooBusy(now.Add(restFor)) {
		t.Fatal("never resumed")
	}
}

func TestOriginsOutsideUteamUPAreRefused(t *testing.T) {
	for origin, ok := range map[string]bool{
		"https://api.uteamup.com": true, "https://vesturberg.api.uteamup.com": true,
		"http://api.uteamup.com": false, "https://api.uteamup.com.evil.is": false, "https://evilapi.uteamup.com": false,
		"https://x.api.uteamup.com:8443": false, "https://x.api.uteamup.com/path": false, "https://u@api.uteamup.com": false,
		"https://.api.uteamup.com": false, "https://X.api.uteamup.com": false, "https://api.uteamup.com\n": false, "": false,
	} {
		if (validOrigin(origin) == nil) != ok {
			t.Errorf("%q accepted=%v", origin, !ok)
		}
	}
	b := newBackend(t)
	b.origin = "https://evil.example.com"
	if _, err := enroll(t.Context(), testStore(t), options(), b.tune); err == nil || len(b.hits) != 1 {
		t.Fatalf("followed an unknown address: %v %v", err, b.hits)
	}
}

func TestStoreRefusesUnsafeFolders(t *testing.T) {
	dir := t.TempDir()
	open := filepath.Join(dir, "open")
	must(t, os.Mkdir(open, 0o755))
	must(t, os.Symlink(open, filepath.Join(dir, "link")))
	for _, name := range []string{"open", "link"} {
		if _, err := OpenStore(filepath.Join(dir, name), true); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := OpenStore(filepath.Join(dir, "none"), false); !errors.Is(err, ErrNotEnrolled) {
		t.Errorf("missing: %v", err)
	}
	store := testStore(t)
	must(t, store.write("x", []byte("y")))
	info, err := os.Stat(store.path("x"))
	must(t, err)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	unlock, err := lockFile(store.path(lockName))
	must(t, err)
	if _, err = lockFile(store.path(lockName)); err == nil {
		t.Error("two agents can run at once")
	}
	unlock()
}

func TestPublicRootsTrustNothingLocal(t *testing.T) {
	if len(publicRoots().Subjects()) < 50 { //nolint:staticcheck // not a system pool
		t.Fatal("the built-in list is missing")
	}
}

func TestWaitingReadingsCarryCurrentProof(t *testing.T) {
	b := newBackend(t)
	store, _ := enrolled(t, b)
	b.state = "active"
	a := started(t, b, store)
	must(t, a.cycle(t.Context()))
	b.down["api.uteamup.com"] = true
	a.taken = false
	a.enqueue(t.Context(), false)
	a.saveQueue()
	for _, s := range store.loadQueue(a.state) {
		if s.Proof != nil {
			t.Fatal("a waiting reading was saved with a fingerprint that may be old by the time it is sent")
		}
	}

	// Without proof nothing is sent and nothing is lost.
	b.down["api.uteamup.com"] = false
	sent, waiting, prove := len(b.samples), len(a.queue), a.proof
	a.proof = func() (*Proof, error) { return nil, errors.New("unreadable") }
	if err := a.exchange(t.Context(), false); err == nil || len(b.samples) != sent || len(a.queue) != waiting {
		t.Fatalf("sent without proof: %v, %d waiting", err, len(a.queue))
	}
	a.proof = prove
	must(t, a.exchange(t.Context(), false))
	if len(b.samples) != sent+waiting || len(a.queue) != 0 { // the backend checks each proof
		t.Fatalf("%d sent, %d waiting", len(b.samples), len(a.queue))
	}
}
