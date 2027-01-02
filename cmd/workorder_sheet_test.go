package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	sheetTestTenant    = "be900a10-3d32-4ab4-bd2d-6619f3438bb4"
	sheetTestWorkorder = "3f2a9c1e-5b7d-4e8f-9a0b-1c2d3e4f5a6b"
	sheetTestReading   = "11111111-1111-4111-8111-111111111111"
	sheetTestDocument  = "22222222-2222-4222-8222-222222222222"

	sheetTestQueued = `{"readingGuid":"` + sheetTestReading + `","status":"Queued","creditsCharged":0,"revision":1,"lines":[]}`
	sheetTestNeeds  = `{"readingGuid":"` + sheetTestReading + `","status":"NeedsSheet","reason":"sheet_code_unclear","creditsCharged":7,"revision":3,"lines":[]}`
	sheetTestReady  = `{"readingGuid":"` + sheetTestReading + `","status":"Ready","creditsCharged":7,"revision":3,"sheetCode":"7K2QF-9M4XD","printedAt":"2026-12-31T08:00:00Z","ticketId":"WO-9","workorderName":"Pump \u001b[31mcheck","lines":[
{"number":1,"kind":"Checkbox","label":"Close valve","state":"Read","done":true},
{"number":2,"kind":"Measurement","label":"Pressure","unit":"bar","minValue":1,"maxValue":5,"state":"Read","value":"7.5","outOfRange":true},
{"number":3,"kind":"Measurement","label":"Heat","unit":"C","state":"Unclear","reason":"number","value":"GUESS"},
{"number":4,"kind":"Text","label":"Notes","state":"Blank"},
{"number":5,"kind":"Task","group":"Daily","label":"Clean","state":"Read","done":true,"changedSincePrint":true},
{"number":6,"kind":"Time","label":"","state":"Read","workerName":"Anna","date":"2026-12-31","start":"08:00","end":"10:30"},
{"number":7,"kind":"WorkerSignature","label":"","state":"Read","handwrittenSignature":true},
{"number":8,"kind":"CustomerSignature","label":"","state":"NotOnPhoto"}]}`
)

type sheetCall struct {
	method, uri, tenant, key, fileType string
	body                               map[string]any
	file                               []byte
}

type sheetFixture struct {
	t       *testing.T
	server  *httptest.Server
	calls   []sheetCall
	replies map[string]string
	fail    map[string]int
	photo   string
	onPrice func()
}

func newSheetFixture(t *testing.T) *sheetFixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	f := &sheetFixture{t: t, photo: filepath.Join(home, "sheet.jpg"), fail: map[string]int{}, replies: map[string]string{
		"GET /api/workorder-sheets/price":                                  `{"credits":7,"availableCredits":50,"canAfford":true}`,
		"POST /api/document/upload":                                        `{"guid":"` + sheetTestDocument + `"}`,
		"POST /api/workorder-sheets/readings":                              sheetTestQueued,
		"GET /api/workorder-sheets/readings/" + sheetTestReading:           sheetTestReady,
		"PUT /api/workorder-sheets/readings/" + sheetTestReading + "/code": sheetTestReady,
		"GET /api/workorder-sheets/readings":                               `[` + sheetTestNeeds + `]`,
		"POST /api/workorder-sheets/print/" + sheetTestWorkorder: `{"code":"7K2QF-9M4XD","printedAt":"2026-12-31T08:00:00Z","ticketId":"WO-9","workorderName":"Pump","lines":[
{"number":1,"kind":"PassFail","label":"Guard"},{"number":2,"kind":"Meter","group":"Pump 1","label":"Hours","unit":"h","minValue":0,"maxValue":9.5},{"number":3,"kind":"CustomerSignature","label":""}],
"leftOut":[{"label":"Sign off","reason":"needs_electronic_signature"},{"label":"Photo","reason":"needs_photo"}]}`,
	}}
	if err := os.WriteFile(f.photo, []byte("\xff\xd8\xff\xe0 photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := sheetCall{method: r.Method, uri: r.URL.RequestURI(), tenant: r.Header.Get("X-Tenant-Guid"), key: r.Header.Get("Idempotency-Key")}
		if r.URL.Path == "/api/document/upload" {
			part, header, err := r.FormFile("File")
			if err != nil {
				t.Error(err)
				return
			}
			call.fileType = header.Header.Get("Content-Type")
			call.file, _ = io.ReadAll(part)
		} else if r.Method != http.MethodGet {
			_ = json.NewDecoder(r.Body).Decode(&call.body)
		}
		f.calls = append(f.calls, call)
		route := r.Method + " " + r.URL.Path
		if route == "GET /api/workorder-sheets/price" && f.onPrice != nil {
			f.onPrice()
		}
		reply, ok := f.replies[route]
		if !ok {
			t.Errorf("unexpected request %s", route)
		}
		if status := f.fail[route]; status != 0 {
			w.WriteHeader(status)
		}
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(f.server.Close)
	f.login(sheetTestTenant)
	return f
}

func (f *sheetFixture) login(tenant string) {
	f.t.Helper()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: f.server.URL, AccessToken: "user", ExpiresAt: time.Now().Add(time.Hour), TenantGUID: tenant}); err != nil {
		f.t.Fatal(err)
	}
}

// run returns stdout (including the process stdout used by JSON and YAML), stderr and the error.
func (f *sheetFixture) run(format, stdin string, args ...string) (string, string, error) {
	f.t.Helper()
	root := newWorkorderSheetCmd(func() (*client.APIClient, error) {
		return client.NewAPIClient(f.server.URL, 5*time.Second, true, client.RetryOptions{}, logging.New(logging.LevelError)), nil
	}, &format)
	root.SilenceErrors, root.SilenceUsage = true, true
	var out, stderr bytes.Buffer
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&stderr)
	root.SetArgs(args)
	reader, writer, err := os.Pipe()
	if err != nil {
		f.t.Fatal(err)
	}
	previous := os.Stdout
	os.Stdout = writer
	runErr := root.Execute()
	os.Stdout = previous
	_ = writer.Close()
	structured, _ := io.ReadAll(reader)
	return out.String() + string(structured), stderr.String(), runErr
}

func (f *sheetFixture) routes() (routes []string) {
	for _, call := range f.calls {
		routes = append(routes, call.method+" "+call.uri)
	}
	return routes
}

func wantAll(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestSheetPrintShowsCodeLinesAndWhatPaperCannotAnswer(t *testing.T) {
	f := newSheetFixture(t)
	out, _, err := f.run("table", "", "print", sheetTestWorkorder)
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "7K2QF-9M4XD", "[ ] Pass  [ ] Fail  [ ] Flag", "Pump 1: Hours", "h (0 to 9.5)", "Customer signature",
		"Cannot be answered on paper", "Sign off: needs an electronic signature", "Photo: needs a photo")
	if _, _, err := f.run("table", "", "print", "12"); err == nil || len(f.calls) != 1 {
		t.Fatalf("an invalid GUID must not reach the server: %v %v", err, f.routes())
	}
}

func TestSheetReadSendsNothingWithoutAcceptance(t *testing.T) {
	for name, tc := range map[string]struct {
		stdin, price, want string
		args               []string
	}{
		"no answer":       {want: "--max-credits 7"},
		"declined":        {stdin: "n\n", want: "nothing was sent"},
		"price too high":  {args: []string{"--max-credits", "6"}, stdin: "y\n", want: "above your ceiling of 6"},
		"too few credits": {args: []string{"--max-credits", "9"}, price: `{"credits":7,"availableCredits":2,"canAfford":false}`, want: "not enough AI credits"},
		"invalid price":   {args: []string{"--max-credits", "9"}, price: `{}`, want: "nothing was sent"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSheetFixture(t)
			if tc.price != "" {
				f.replies["GET /api/workorder-sheets/price"] = tc.price
			}
			_, _, err := f.run("table", tc.stdin, append([]string{"read", f.photo}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v", err)
			}
			if got := f.routes(); !slices.Equal(got, []string{"GET /api/workorder-sheets/price"}) {
				t.Fatalf("sent %v", got)
			}
		})
	}
}

func TestSheetReadUploadsOnceAndQueuesWithTheAcceptedCeiling(t *testing.T) {
	for name, tc := range map[string]struct {
		stdin   string
		args    []string
		credits float64
		code    any
	}{
		"asked":  {stdin: "y\n", credits: 7},
		"preset": {args: []string{"--max-credits", "10", "--code", "7k2qf-9m4xd"}, credits: 10, code: "7k2qf-9m4xd"},
	} {
		t.Run(name, func(t *testing.T) {
			f := newSheetFixture(t)
			// Another process switches company after the price was shown.
			f.onPrice = func() { f.login("1f013a85-f30f-4286-927b-e009ce94a723") }
			out, stderr, err := f.run("json", tc.stdin, append([]string{"read", f.photo}, tc.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			if got := f.routes(); !slices.Equal(got, []string{"GET /api/workorder-sheets/price", "POST /api/document/upload", "POST /api/workorder-sheets/readings"}) {
				t.Fatalf("sent %v", got)
			}
			for _, call := range f.calls {
				if call.tenant != sheetTestTenant {
					t.Errorf("%s went to company %s", call.uri, call.tenant)
				}
			}
			upload, queued := f.calls[1], f.calls[2]
			if !validPublicGUID(upload.key) || upload.fileType != "image/jpeg" || string(upload.file) != "\xff\xd8\xff\xe0 photo" {
				t.Errorf("upload %+v", upload)
			}
			if queued.body["documentGuid"] != sheetTestDocument || queued.body["maximumCredits"] != tc.credits || queued.body["sheetCode"] != tc.code {
				t.Errorf("queued %v", queued.body)
			}
			wantAll(t, stderr, "Price: 7 credits", "Available: 50 credits")
			var reply map[string]any
			if json.Unmarshal([]byte(out), &reply) != nil || reply["status"] != "Queued" {
				t.Fatalf("stdout must be clean JSON:\n%s", out)
			}
			wantAll(t, out, "signed-in person")
		})
	}
}

func TestSheetReadRejectsBadInputBeforeAnyRequest(t *testing.T) {
	f := newSheetFixture(t)
	text := filepath.Join(filepath.Dir(f.photo), "text.png")
	if err := os.WriteFile(text, []byte("not a photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"read", text}, {"read", f.photo + ".gif"}, {"read", filepath.Dir(f.photo) + "/missing.jpg"},
		{"read", f.photo, "--code", "short"}, {"read", f.photo, "--code", ""}, {"read", f.photo, "--max-credits", "0"},
		{"reading-get", "x"}, {"reading-list", "--status", "Done"}, {"reading-list", "--take", "101"},
		{"reading-list", "--workorder", ""}, {"reading-set-code", sheetTestReading, "--code", "short"},
	} {
		if _, _, err := f.run("table", "y\n", args...); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("sent %v", f.routes())
	}
}

func TestSheetReadKeepsTheDocumentGuidWhenQueueingFails(t *testing.T) {
	f := newSheetFixture(t)
	f.fail["POST /api/workorder-sheets/readings"] = 404
	f.replies["POST /api/workorder-sheets/readings"] = `{"code":"sheet_code_unknown","error":"No sheet has this code.","lines":[]}`
	_, _, err := f.run("table", "y\n", "read", f.photo)
	if err == nil {
		t.Fatal("expected an error")
	}
	wantAll(t, err.Error(), sheetTestDocument, "No sheet has this code. (sheet_code_unknown)", "not charged twice")
}

func TestSheetReadingMarksUnclearLinesWithoutAGuess(t *testing.T) {
	f := newSheetFixture(t)
	out, _, err := f.run("table", "", "reading-get", sheetTestReading)
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, "UNCLEAR: check the paper (the number is not certain)", "Unclear lines: 1", "7.5 bar; OUT OF RANGE",
		"Daily: Clean", "CHANGED since printing", "Anna, 2026-12-31 08:00 to 10:30", "not an electronic signature",
		"Not on the photo", "Blank", "cannot approve or reject")
	if strings.Contains(out, "GUESS") || strings.Contains(out, "\x1b") {
		t.Fatalf("a guess or a terminal code was shown:\n%s", out)
	}
	for _, format := range []string{"json", "yaml"} {
		out, _, err = f.run(format, "", "reading-get", sheetTestReading)
		if err != nil {
			t.Fatal(err)
		}
		wantAll(t, out, "Unclear", "7.5", "review", "signed-in person")
		if strings.Contains(out, "GUESS") {
			t.Fatalf("%s shows a guess:\n%s", format, out)
		}
	}
}

func TestSheetReadingListAndCode(t *testing.T) {
	f := newSheetFixture(t)
	out, _, err := f.run("table", "", "reading-list", "--workorder", sheetTestWorkorder, "--status", "needssheet")
	if err != nil {
		t.Fatal(err)
	}
	wantAll(t, out, sheetTestReading, "NeedsSheet", "could not be read with certainty")
	wantAll(t, f.calls[0].uri, "status=NeedsSheet", "workorderGuid="+sheetTestWorkorder, "take=50")

	if _, _, err := f.run("table", "", "reading-set-code", sheetTestReading, "--code", "7K2QF-9M4XD"); err == nil {
		t.Fatal("a reading that is Ready must not take a code")
	}
	f.replies["GET /api/workorder-sheets/readings/"+sheetTestReading] = sheetTestNeeds
	if _, _, err := f.run("table", "", "reading-set-code", sheetTestReading, "--code", "7K2QF-9M4XD"); err != nil {
		t.Fatal(err)
	}
	last := f.calls[len(f.calls)-1]
	if last.method != http.MethodPut || last.body["sheetCode"] != "7K2QF-9M4XD" || last.body["revision"] != float64(3) {
		t.Fatalf("sent %+v", last)
	}
}

func TestSheetSwitchedOffIsExplained(t *testing.T) {
	f := newSheetFixture(t)
	f.fail["GET /api/workorder-sheets/price"] = 404
	f.replies["GET /api/workorder-sheets/price"] = `{"code":"paper_sheets_not_available","error":"x","lines":[]}`
	_, _, err := f.run("table", "", "price")
	if err == nil || !strings.Contains(err.Error(), "not available for this company") {
		t.Fatalf("got %v", err)
	}
}

func TestSheetIsUnderWorkorderAndCannotDecide(t *testing.T) {
	sheet, _, err := rootCmd.Find([]string{"wo", "sheet"})
	if err != nil || sheet.Name() != "sheet" {
		t.Fatalf("got %v %v", sheet, err)
	}
	var names []string
	for _, sub := range sheet.Commands() {
		names = append(names, sub.Name())
	}
	slices.Sort(names)
	if want := []string{"price", "print", "read", "reading-get", "reading-list", "reading-set-code"}; !slices.Equal(names, want) {
		t.Fatalf("commands %v", names)
	}
	parent := sheet.Parent()
	if get, _, err := parent.Find([]string{"get"}); err != nil || get.Name() != "get" {
		t.Fatalf("workorder get is missing: %v", err)
	}
}
