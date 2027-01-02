package registry

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testHolderGUID   = "71500000-0000-4000-8000-000000000006"
	testDocumentGUID = "71500000-0000-4000-8000-000000000007"
	testKid          = "pack-key-1"
	testEnvelope     = "uteamup-vessel-work-pack+jwt"
	testDrawing      = "the exact bytes of one drawing"
	testDrawingPath  = "/api/document/" + testDocumentGUID + "/versions/3/download"
)

// signedPack is a server with one pack. Each test changes one part of it.
type signedPack struct {
	key                      *ecdsa.PrivateKey
	header, claims, manifest map[string]any
	keys                     map[string]any
	profile                  string
	// work is the signed content of the one work order, and drawing what the server has of its document.
	work, document map[string]any
	drawing        string
	drawingStatus  int
	// drawingVersion is the version GUID the server names for the drawing.
	drawingVersion string
	versionsStatus int
	versions       []map[string]any
	// serve changes the content after it was signed. Empty means that it is gone.
	serve func(content string) string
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
	digest := sha256.Sum256([]byte(testDrawing))
	document := map[string]any{"documentGuid": testDocumentGUID, "documentVersionGuid": testAlertGUID, "versionNumber": 3,
		"fileName": "Teikning.PDF", "contentType": "application/pdf", "contentLengthBytes": len(testDrawing), "contentSha256": hex.EncodeToString(digest[:])}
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
			"crew": []any{map[string]any{"name": "Jón Jónsson"}}}),
		work: map[string]any{"workorderGuid": testWorkGUID, "documents": []any{document},
			"completeness": map[string]any{"isComplete": true, "unavailableComponents": []string{}}},
		document: document, drawing: testDrawing, drawingStatus: 206,
		drawingVersion: testAlertGUID, versionsStatus: 200,
		versions: []map[string]any{{"documentVersionGuid": testWorkGUID, "versionNumber": 4, "fileSize": 9},
			{"documentVersionGuid": testAlertGUID, "versionNumber": 3, "fileSize": 0}},
		keys: map[string]any{"kid": testKid, "kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig",
			"x": encode(point[1:33]), "y": encode(point[33:])},
		profile: testHolderGUID,
	}
}

// signEmptyDrawing makes the signed document a file of zero bytes.
func (p *signedPack) signEmptyDrawing() {
	digest := sha256.Sum256(nil)
	p.document["contentLengthBytes"], p.document["contentSha256"], p.drawing = 0, hex.EncodeToString(digest[:]), ""
}

// repeatDocument names the document a second time with one field changed.
func (p *signedPack) repeatDocument(field string, value any) {
	second := maps.Clone(p.document)
	second[field] = value
	p.work["documents"] = []any{p.document, second}
}

func (p *signedPack) content() string {
	data, _ := json.Marshal(p.work)
	return string(data)
}

func (p *signedPack) sign(t *testing.T) (string, string) {
	t.Helper()
	if p.manifest["workorders"] == nil {
		digest := sha256.Sum256([]byte(p.content()))
		p.manifest["workorders"] = []any{map[string]any{"workorderGuid": testWorkGUID,
			"contentSha256": hex.EncodeToString(digest[:]), "contentLengthBytes": len(p.content())}}
	}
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

// verify returns the output, the folder given to the command, the requests and the error.
func (p *signedPack) verify(t *testing.T, format string) (string, string, []icelandRequest, error) {
	t.Helper()
	previous := vesselDocumentPart
	vesselDocumentPart = 11
	t.Cleanup(func() { vesselDocumentPart = previous })
	folder := t.TempDir()
	manifest, compact := p.sign(t)
	if p.edit != nil {
		manifest, compact = p.edit(manifest, compact)
	}
	base := "/api/v1/vessel-packs/"
	out, requests, err := runIceland(t, "login", format, func(_ int, r icelandRequest) (int, string) {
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
			content := p.content()
			if p.serve != nil {
				content = p.serve(content)
			}
			if content == "" {
				return 404, ``
			}
			return 200, content
		case "/api/document/" + testDocumentGUID + "/versions":
			if p.versionsStatus >= 400 {
				return p.versionsStatus, ``
			}
			answer = p.versions
		case testDrawingPath:
			if r.Range == "" {
				if p.drawingStatus >= 400 {
					return p.drawingStatus, ``
				}
				return 200, p.drawing
			}
			r.Reply.Set("X-Uteamup-Document-Version", p.drawingVersion)
			var first, last int
			if _, err := fmt.Sscanf(r.Range, "bytes=%d-%d", &first, &last); err != nil || r.IfMatch != `"`+fmt.Sprint(p.document["contentSha256"])+`"` {
				return 400, ``
			}
			if p.drawingStatus >= 400 {
				return p.drawingStatus, ``
			}
			first = min(first, len(p.drawing))
			return p.drawingStatus, p.drawing[first:min(last+1, len(p.drawing))]
		default:
			return 500, `{}`
		}
		data, _ := json.Marshal(answer)
		return 200, string(data)
	}, "vessel", "pack", "verify", testPackGUID, "--output-dir", folder)
	return out, folder, requests, err
}

// wantNothingSaved also finds a staging folder that was left behind.
func wantNothingSaved(t *testing.T, folder string) {
	t.Helper()
	if files, _ := os.ReadDir(folder); len(files) != 0 {
		t.Errorf("%d files were left for a pack that is not complete", len(files))
	}
}

func TestVesselPackVerifySavesEveryWorkOrderAndDocument(t *testing.T) {
	pack := newSignedPack(t)
	out, folder, requests, err := pack.verify(t, "table")
	if err != nil {
		t.Fatal(err)
	}
	wantIcelandText(t, out, "verified", "all saved and checked", "1 of 1", "Hafdís", "emergency-cards", "unavailable aboard")
	if strings.Contains(out, "Jón") || strings.Contains(strings.ToLower(out), "ready") {
		t.Errorf("output names the crew or calls the ship ready:\n%s", out)
	}
	parts := 0
	for _, request := range requests {
		if request.Method != "GET" {
			t.Errorf("verify sent %s %s", request.Method, request.Path)
		}
		if request.Path == testDrawingPath {
			parts++
		}
	}
	if want := (len(testDrawing) + 10) / 11; parts != want {
		t.Errorf("document parts = %d, want %d", parts, want)
	}
	saved := filepath.Join(folder, "vessel-pack-"+testPackGUID)
	for name, want := range map[string]string{
		"workorder-" + testWorkGUID + ".json":      pack.content(),
		"document-" + testDocumentGUID + "-v3.PDF": testDrawing,
	} {
		if got, err := os.ReadFile(filepath.Join(saved, name)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v", name, got, err)
		}
	}
	if files, _ := os.ReadDir(saved); len(files) != 2 {
		t.Errorf("saved files = %d, want 2", len(files))
	}
}

// The signature is right in every case here. That must never look like a complete pack.
func TestVesselPackVerifyNeverCallsAPackWithoutItsDocumentsComplete(t *testing.T) {
	for name, change := range map[string]func(*signedPack){
		"document is gone":       func(p *signedPack) { p.drawingStatus = 404 },
		"no right to documents":  func(p *signedPack) { p.drawingStatus = 403 },
		"version has changed":    func(p *signedPack) { p.drawingStatus = 409 },
		"other bytes, same size": func(p *signedPack) { p.drawing = strings.Replace(testDrawing, "exact", "wrong", 1) },
		"only part of the file":  func(p *signedPack) { p.drawing = testDrawing[:20] },
		"empty file":             func(p *signedPack) { p.drawing = "" },
		"another version":        func(p *signedPack) { p.drawingVersion = testWorkGUID },
		"version not named":      func(p *signedPack) { p.drawingVersion = "" },
		"not a part":             func(p *signedPack) { p.drawingStatus = 200 },
		// A signed file of zero bytes matches its checksum without any answer, so the server must confirm it.
		"signed empty, gone":            func(p *signedPack) { p.signEmptyDrawing(); p.drawingStatus = 404 },
		"signed empty, no right":        func(p *signedPack) { p.signEmptyDrawing(); p.drawingStatus = 403 },
		"signed empty, versions gone":   func(p *signedPack) { p.signEmptyDrawing(); p.versionsStatus = 404 },
		"signed empty, versions denied": func(p *signedPack) { p.signEmptyDrawing(); p.versionsStatus = 403 },
		"signed empty, not listed":      func(p *signedPack) { p.signEmptyDrawing(); p.versions = p.versions[:1] },
		"signed empty, other version":   func(p *signedPack) { p.signEmptyDrawing(); p.versions[1]["documentVersionGuid"] = testWorkGUID },
		"signed empty, listed bigger":   func(p *signedPack) { p.signEmptyDrawing(); p.versions[1]["fileSize"] = 5 },
		"signed empty, size unknown":    func(p *signedPack) { p.signEmptyDrawing(); delete(p.versions[1], "fileSize") },
		"signed empty, has bytes":       func(p *signedPack) { p.signEmptyDrawing(); p.drawing = "x" },
	} {
		t.Run(name, func(t *testing.T) {
			pack := newSignedPack(t)
			change(pack)
			out, folder, _, err := pack.verify(t, "json")
			if err == nil {
				t.Fatal("a pack without its document passed")
			}
			wantIcelandText(t, err.Error(), "signature is right", "NOT complete", testDocumentGUID+"-v3")
			wantIncomplete(t, out, 0)
			wantNothingSaved(t, folder)
		})
	}
	pack := newSignedPack(t)
	pack.drawingStatus = 404
	out, _, _, err := pack.verify(t, "table")
	if err == nil {
		t.Fatal("expected a refusal")
	}
	wantIcelandText(t, out, "NOT COMPLETE", "0 of 1", "nothing was saved")
}

func TestVesselPackVerifyConfirmsAnEmptyDocumentWithTheServer(t *testing.T) {
	pack := newSignedPack(t)
	pack.signEmptyDrawing()
	_, folder, requests, err := pack.verify(t, "json")
	if err != nil {
		t.Fatal(err)
	}
	asked := map[string]int{}
	for _, request := range requests {
		asked[request.Path]++
	}
	if asked["/api/document/"+testDocumentGUID+"/versions"] != 1 || asked[testDrawingPath] != 1 {
		t.Errorf("requests = %v", asked)
	}
	saved, err := os.Stat(filepath.Join(folder, "vessel-pack-"+testPackGUID, "document-"+testDocumentGUID+"-v3.PDF"))
	if err != nil || saved.Size() != 0 {
		t.Errorf("saved = %v, %v", saved, err)
	}
}

func TestVesselPackVerifyFetchesARepeatedVersionOnce(t *testing.T) {
	pack := newSignedPack(t)
	pack.work["documents"] = []any{pack.document, pack.document}
	out, _, requests, err := pack.verify(t, "json")
	if err != nil {
		t.Fatal(err)
	}
	wantIcelandText(t, out, `"documentsRequired": 1`)
	first := 0
	for _, request := range requests {
		if request.Path == testDrawingPath && strings.HasPrefix(request.Range, "bytes=0-") {
			first++
		}
	}
	if first != 1 {
		t.Errorf("the document was fetched %d times", first)
	}
}

func wantIncomplete(t *testing.T, out string, documents int) {
	t.Helper()
	var result struct {
		SignatureVerified, FilesComplete bool
		DocumentsRequired                int
		DocumentsVerified                int
		Verified                         *bool
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("%v in %s", err, out)
	}
	if !result.SignatureVerified || result.FilesComplete || result.Verified != nil || result.DocumentsRequired != 1 || result.DocumentsVerified != documents {
		t.Errorf("result = %s", out)
	}
}

func TestVesselPackVerifyNamesWhatTheServerLeftOut(t *testing.T) {
	for name, completeness := range map[string]map[string]any{
		"documents": {"isComplete": false, "unavailableComponents": []string{"documents", "meters"}},
		"unknown":   {"isComplete": false, "unavailableComponents": []string{}},
	} {
		pack := newSignedPack(t)
		pack.work["completeness"] = completeness
		out, folder, _, err := pack.verify(t, "json")
		if err == nil {
			t.Fatalf("%s: a pack with missing information passed", name)
		}
		wantIcelandText(t, err.Error(), "NOT complete", "1 work orders")
		wantIcelandText(t, out, name, testWorkGUID)
		wantIncomplete(t, out, 1)
		// What is there has been checked, so the crew can still take it.
		if _, err := os.Stat(filepath.Join(folder, "vessel-pack-"+testPackGUID)); err != nil {
			t.Error(err)
		}
	}
}

func TestVesselPackVerifyAsksForAnUnknownKeyOnceMore(t *testing.T) {
	pack := newSignedPack(t)
	pack.keysFrom = 2
	if _, _, _, err := pack.verify(t, "json"); err != nil || pack.keyReads != 2 {
		t.Errorf("err = %v, key reads = %d", err, pack.keyReads)
	}
	pack = newSignedPack(t)
	pack.keysFrom = 99
	if _, _, _, err := pack.verify(t, "json"); err == nil || pack.keyReads != 2 {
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
		"changed content": {func(p *signedPack) {
			p.serve = func(content string) string { return strings.Replace(content, "true", "null", 1) }
		}, "not the one that was signed"},
		"missing content":            {func(p *signedPack) { p.serve = func(string) string { return "" } }, "is missing"},
		"no document list":           {func(p *signedPack) { delete(p.work, "documents") }, "does not say which files"},
		"null document list":         {func(p *signedPack) { p.work["documents"] = nil }, "does not say which files"},
		"no completeness":            {func(p *signedPack) { delete(p.work, "completeness") }, "does not say which files"},
		"no missing list":            {func(p *signedPack) { p.work["completeness"] = map[string]any{"isComplete": true} }, "does not say which files"},
		"document checksum":          {func(p *signedPack) { p.document["contentSha256"] = "" }, "without a usable version"},
		"document version":           {func(p *signedPack) { p.document["versionNumber"] = 0 }, "without a usable version"},
		"document path":              {func(p *signedPack) { p.document["documentGuid"] = "../x" }, "without a usable version"},
		"another work order":         {func(p *signedPack) { p.work["workorderGuid"] = other }, "another work order"},
		"no version GUID":            {func(p *signedPack) { delete(p.document, "documentVersionGuid") }, "without a usable version"},
		"empty version GUID":         {func(p *signedPack) { p.document["documentVersionGuid"] = emptyUUIDValue }, "without a usable version"},
		"repeated, other size":       {func(p *signedPack) { p.repeatDocument("contentLengthBytes", 1) }, "disagrees about document"},
		"repeated, other GUID":       {func(p *signedPack) { p.repeatDocument("documentVersionGuid", testWorkGUID) }, "disagrees about document"},
		"GUID used for two versions": {func(p *signedPack) { p.repeatDocument("versionNumber", 4) }, "disagrees about document"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			pack := newSignedPack(t)
			test.change(pack)
			out, folder, _, err := pack.verify(t, "table")
			if err == nil || out != "" {
				t.Fatalf("err = %v, out = %q", err, out)
			}
			wantIcelandText(t, err.Error(), "NOT verified", "must not depart", test.reason)
			wantNothingSaved(t, folder)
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
