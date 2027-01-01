package registry

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testHolderGUID  = "71500000-0000-4000-8000-000000000006"
	testKid         = "pack-key-1"
	testEnvelope    = "uteamup-vessel-work-pack+jwt"
	testPackContent = "{\"b\":1,  \"a\":\"Dæla\"}"
)

// signedPack is a server with one pack. Each test changes one part of it.
type signedPack struct {
	key                      *ecdsa.PrivateKey
	header, claims, manifest map[string]any
	keys                     map[string]any
	profile, content         string
	// edit changes the finished answer of /signed.
	edit func(manifest, compact string) (string, string)
	// keysFrom is the number of the key request that first has the key.
	keysFrom, keyReads int
}

func newSignedPack(t *testing.T) *signedPack {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	// An uncompressed point is one byte, then X and Y of 32 bytes each.
	point, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	digest := sha256.Sum256([]byte(testPackContent))
	expires := time.Now().Add(240 * time.Hour).UTC().Format("2006-01-02T15:04:05.0000000Z")
	identity := func(extra map[string]any) map[string]any {
		extra["schemaVersion"], extra["packGuid"], extra["tenantGuid"] = 1, testPackGUID, testTenantGUID
		extra["connectorGuid"], extra["holderUserGuid"], extra["expiresAt"] = testConnectorGUID, testHolderGUID, expires
		return extra
	}
	return &signedPack{
		key:    key,
		header: map[string]any{"alg": "ES256", "typ": testEnvelope, "kid": testKid},
		claims: identity(map[string]any{"environment": "Production"}),
		manifest: identity(map[string]any{"vesselName": "Hafdís", "unavailableComponents": []string{"emergency-cards"},
			"crew": []any{map[string]any{"name": "Jón Jónsson"}},
			"workorders": []any{map[string]any{"workorderGuid": testWorkGUID, "contentSha256": hex.EncodeToString(digest[:]),
				"contentLengthBytes": len(testPackContent)}}}),
		keys: map[string]any{"kid": testKid, "kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig",
			"x": encode(point[1:33]), "y": encode(point[33:])},
		profile: testHolderGUID, content: testPackContent,
	}
}

func (p *signedPack) sign(t *testing.T) (string, string) {
	t.Helper()
	encode := func(value any) string {
		data, _ := json.Marshal(value)
		return base64.RawURLEncoding.EncodeToString(data)
	}
	manifest, _ := json.Marshal(p.manifest)
	if p.claims["manifestSha256"] == nil {
		digest := sha256.Sum256(manifest)
		p.claims["manifestSha256"] = hex.EncodeToString(digest[:])
	}
	input := encode(p.header) + "." + encode(p.claims)
	digest := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, p.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return string(manifest), input + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func (p *signedPack) verify(t *testing.T, format string, flags ...string) (string, []icelandRequest, error) {
	t.Helper()
	manifest, compact := p.sign(t)
	if p.edit != nil {
		manifest, compact = p.edit(manifest, compact)
	}
	base := "/api/v1/vessel-packs/"
	return runIceland(t, "login", format, func(_ int, r icelandRequest) (int, string) {
		var answer any
		switch r.Path {
		case base + "signing-keys":
			p.keyReads++
			keys := []any{}
			if p.keyReads >= p.keysFrom {
				keys = append(keys, p.keys)
			}
			answer = map[string]any{"environment": "Production", "envelopeType": testEnvelope, "keys": keys}
		case base + testPackGUID:
			answer = map[string]any{"packGuid": testPackGUID, "state": "Aboard", "connectorGuid": testConnectorGUID, "workorderCount": 1}
		case base + testPackGUID + "/signed":
			answer = map[string]any{"packGuid": testPackGUID, "manifest": manifest, "compactJws": compact}
		case "/api/auth/profile":
			answer = map[string]any{"userGuid": p.profile}
		case base + testPackGUID + "/workorders/" + testWorkGUID + "/content":
			if p.content == "" {
				return 404, ``
			}
			return 200, p.content
		default:
			return 500, `{}`
		}
		data, _ := json.Marshal(answer)
		return 200, string(data)
	}, append([]string{"vessel", "pack", "verify", testPackGUID}, flags...)...)
}

func TestVesselPackVerifyPassesAndSavesOnlyVerifiedContent(t *testing.T) {
	folder := t.TempDir()
	out, requests, err := newSignedPack(t).verify(t, "table", "--output-dir", folder)
	if err != nil {
		t.Fatal(err)
	}
	wantIcelandText(t, out, "VERIFIED", "Hafdís", "emergency-cards", "Saved:")
	if strings.Contains(out, "Jón") {
		t.Error("crew names do not belong in the output")
	}
	for _, request := range requests {
		if request.Method != "GET" {
			t.Errorf("verify sent %s %s", request.Method, request.Path)
		}
	}
	saved, err := os.ReadFile(filepath.Join(folder, "vessel-pack-"+testWorkGUID+".json"))
	if err != nil || string(saved) != testPackContent {
		t.Errorf("saved = %q, %v", saved, err)
	}

	out, _, err = newSignedPack(t).verify(t, "table")
	if err != nil {
		t.Fatal(err)
	}
	wantIcelandText(t, out, "No files were saved")
}

func TestVesselPackVerifyAsksForAnUnknownKeyOnceMore(t *testing.T) {
	pack := newSignedPack(t)
	pack.keysFrom = 2
	if _, _, err := pack.verify(t, "json"); err != nil || pack.keyReads != 2 {
		t.Errorf("err = %v, key reads = %d", err, pack.keyReads)
	}
	pack = newSignedPack(t)
	pack.keysFrom = 99
	if _, _, err := pack.verify(t, "json"); err == nil || pack.keyReads != 2 {
		t.Errorf("an unpublished key: err = %v, key reads = %d", err, pack.keyReads)
	}
}

func TestVesselPackVerifyRefusesEverythingElse(t *testing.T) {
	other := testAlertGUID
	replaceSignature := func(change func([]byte) []byte) func(string, string) (string, string) {
		return func(manifest, compact string) (string, string) {
			at := strings.LastIndex(compact, ".") + 1
			signature, _ := base64.RawURLEncoding.DecodeString(compact[at:])
			return manifest, compact[:at] + base64.RawURLEncoding.EncodeToString(change(signature))
		}
	}
	cases := map[string]struct {
		change func(*signedPack)
		reason string
	}{
		"algorithm none":      {func(p *signedPack) { p.header["alg"] = "none" }, "not allowed"},
		"algorithm HS256":     {func(p *signedPack) { p.header["alg"] = "HS256" }, "not allowed"},
		"offline lease type":  {func(p *signedPack) { p.header["typ"] = "uteamup-offline-lease+jwt" }, "not allowed"},
		"critical extension":  {func(p *signedPack) { p.header["crit"] = []string{"x"} }, "not allowed"},
		"no key id":           {func(p *signedPack) { delete(p.header, "kid") }, "not allowed"},
		"unknown key":         {func(p *signedPack) { p.header["kid"] = "other" }, "does not publish"},
		"key for encryption":  {func(p *signedPack) { p.keys["use"] = "enc" }, "not a P-256"},
		"another private key": {func(p *signedPack) { p.key, _ = ecdsa.GenerateKey(elliptic.P256(), rand.Reader) }, "signature is wrong"},
		"changed signature": {func(p *signedPack) {
			p.edit = replaceSignature(func(s []byte) []byte { s[40] ^= 1; return s })
		}, "signature is wrong"},
		"longer signature": {func(p *signedPack) {
			p.edit = replaceSignature(func(s []byte) []byte { return append(s, 0) })
		}, "signature is wrong"},
		"no signature": {func(p *signedPack) {
			p.edit = replaceSignature(func([]byte) []byte { return nil })
		}, "signature is wrong"},
		"not a signature":     {func(p *signedPack) { p.edit = func(m, _ string) (string, string) { return m, "x" } }, "expected form"},
		"another environment": {func(p *signedPack) { p.claims["environment"] = "Staging" }, "another environment"},
		"another pack":        {func(p *signedPack) { p.claims["packGuid"] = other }, "another pack"},
		"another company":     {func(p *signedPack) { p.claims["tenantGuid"] = other }, "another company"},
		"another vessel":      {func(p *signedPack) { p.claims["connectorGuid"] = other }, "another vessel"},
		"another holder":      {func(p *signedPack) { p.claims["holderUserGuid"] = other }, "another person"},
		"someone else here":   {func(p *signedPack) { p.profile = other }, "another person"},
		"person unknown":      {func(p *signedPack) { p.profile = "" }, "person is unknown"},
		"expired":             {func(p *signedPack) { p.claims["expiresAt"] = "2020-01-01T00:00:00Z" }, "expired"},
		"no expiry":           {func(p *signedPack) { delete(p.claims, "expiresAt") }, "expiry cannot be read"},
		"newer format":        {func(p *signedPack) { p.claims["schemaVersion"] = 2 }, "update the CLI"},
		"changed manifest": {func(p *signedPack) {
			p.edit = func(m, c string) (string, string) { return strings.Replace(m, "Hafdís", "Freyja", 1), c }
		}, "not the one that was signed"},
		"fewer work orders": {func(p *signedPack) { p.manifest["workorders"] = []any{} }, "0 of 1 work orders"},
		"changed content":   {func(p *signedPack) { p.content = strings.Replace(testPackContent, "1", "2", 1) }, "content of work order"},
		"missing content":   {func(p *signedPack) { p.content = "" }, "is missing"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			pack := newSignedPack(t)
			test.change(pack)
			folder := t.TempDir()
			out, _, err := pack.verify(t, "table", "--output-dir", folder)
			if err == nil || out != "" {
				t.Fatalf("err = %v, out = %q", err, out)
			}
			wantIcelandText(t, err.Error(), "NOT verified", "must not depart", test.reason)
			if files, _ := os.ReadDir(folder); len(files) != 0 {
				t.Errorf("%d files were saved for a refused pack", len(files))
			}
		})
	}
}

func TestVesselPackCreateStopsUntilThePackCanBeSigned(t *testing.T) {
	args := append(append([]string{}, createArgs...), "--operation-guid", testDepartureGUID)
	preparing := func(at time.Time) string {
		return strings.Replace(packJSON("Preparing", 0), `"workorderCount"`, `"signingNotBefore":"`+at.UTC().Format(time.RFC3339)+`","workorderCount"`, 1)
	}
	at := time.Now().Add(15 * time.Minute)
	out, first, err := runIceland(t, "login", "table", always(200, preparing(at)), args...)
	if err == nil || len(first) != 1 {
		t.Fatalf("err = %v, requests = %d", err, len(first))
	}
	wantIcelandText(t, err.Error(), at.UTC().Format(time.RFC3339), testDepartureGUID, "must not depart")
	wantIcelandText(t, out, "Cannot be signed before:", "NOT ready for departure", "locked ashore")

	// After that time the same command sends the same request and carries on until Aboard.
	_, second, err := runIceland(t, "login", "table", func(n int, _ icelandRequest) (int, string) {
		if n == 1 {
			return 200, preparing(time.Now().Add(-time.Minute))
		}
		return 200, packJSON("Aboard", 2)
	}, args...)
	if err != nil || len(second) != 2 || string(second[0].Raw) != string(first[0].Raw) {
		t.Errorf("err = %v, requests = %d", err, len(second))
	}
}

func TestVesselPackCreateSaysWhetherTheIdentityCanBeUsedAgain(t *testing.T) {
	args := append(append([]string{}, createArgs...), "--operation-guid", testDepartureGUID)
	refusal := func(code string) string { return `{"code":"` + code + `"}` }

	_, requests, err := runIceland(t, "login", "table", always(409, refusal("vessel-pack.changed")), args...)
	if err == nil || len(requests) != 1 {
		t.Fatalf("err = %v, requests = %d", err, len(requests))
	}
	wantIcelandText(t, err.Error(), "this request locked nothing", "try again shortly with --operation-guid "+testDepartureGUID)

	for _, code := range vesselDepartureOff {
		for _, preparing := range []int{0, 1} {
			out, requests, err := runIceland(t, "login", "table", func(n int, _ icelandRequest) (int, string) {
				if n <= preparing {
					return 200, packJSON("Preparing", 1)
				}
				return 422, refusal(code)
			}, args...)
			// An earlier answer said the work was locked. That is no longer true, so it is not shown.
			if err == nil || len(requests) != preparing+1 || out != "" {
				t.Fatalf("%s: err = %v, requests = %d, out = %q", code, err, len(requests), out)
			}
			wantIcelandText(t, err.Error(), code, "holds no work", "new --operation-guid")
			if apiErrorHints[code] == "" {
				t.Errorf("%s has no explanation", code)
			}
		}
	}

	// A change during preparation leaves the lock in place, so the same identity continues.
	_, _, err = runIceland(t, "login", "table", func(n int, _ icelandRequest) (int, string) {
		if n == 1 {
			return 200, packJSON("Preparing", 1)
		}
		return 409, refusal("vessel-pack.changed")
	}, args...)
	if err == nil {
		t.Fatal("expected a refusal")
	}
	wantIcelandText(t, err.Error(), "may still be locked", testDepartureGUID)
}
