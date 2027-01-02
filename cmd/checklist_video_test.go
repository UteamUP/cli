package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	videoTenant = "be900a10-3d32-4ab4-bd2d-6619f3438bb4"
	otherTenant = "1f013a85-f30f-4286-927b-e009ce94a723"
	videoDraft  = "3f2a9c1e-5b7d-4e8f-9a0b-1c2d3e4f5a6b"
	videoReply  = `{"draftGuid":"3f2a9c1e-5b7d-4e8f-9a0b-1c2d3e4f5a6b","name":"Pump \u001b[31mcheck","durationMs":9000,"steps":[{"stepGuid":"11111111-1111-4111-8111-111111111111","content":"Close valve","startMs":0,"endMs":4500,"estimatedSeconds":10},{"stepGuid":"22222222-2222-4222-8222-222222222222","content":"Open cover","startMs":4500,"endMs":9000,"estimatedSeconds":20}],"estimatedSeconds":30,"creditsCharged":3,"creditState":"settled","replayed":false,"safetyReviewRequired":true,"errorCode":null,"secret":"drop-me"}`
)

type videoCall struct {
	method, path, token, tenant, credits, privacy, fileName, mime string
	video                                                         []byte
}

type videoFixture struct {
	t         *testing.T
	server    *httptest.Server
	calls     []videoCall
	price     string
	reply     string
	status    int
	dropFirst bool
	home      string
	file      string
	tenant    string
	onPrice   func()
}

func newVideoFixture(t *testing.T) *videoFixture {
	t.Helper()
	f := &videoFixture{t: t, home: t.TempDir(), status: 200, reply: videoReply, tenant: videoTenant,
		price: `{"maximumCredits":3,"maxBytes":20971520,"maxSeconds":60}`}
	t.Setenv("HOME", f.home)
	t.Setenv("USERPROFILE", f.home)
	f.file = filepath.Join(f.home, "Jon's private pump.mp4")
	if err := os.WriteFile(f.file, []byte("fake video bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		call := videoCall{method: r.Method, path: r.URL.RequestURI(), token: r.Header.Get("Authorization"), tenant: r.Header.Get("X-Tenant-Guid")}
		if r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
			t.Error("missing CSRF header")
		}
		if r.Method == http.MethodPost {
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
				return
			}
			call.credits, call.privacy = r.FormValue("maximumCredits"), r.FormValue("privacyConfirmed")
			part, header, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				return
			}
			call.fileName, call.mime = header.Filename, header.Header.Get("Content-Type")
			call.video, _ = io.ReadAll(part)
		}
		f.calls = append(f.calls, call)
		if strings.HasSuffix(r.URL.Path, "/price") {
			if f.onPrice != nil {
				f.onPrice()
			}
			_, _ = io.WriteString(w, f.price)
			return
		}
		if f.dropFirst {
			f.dropFirst = false
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, f.reply)
	}))
	t.Cleanup(f.server.Close)
	f.login("user-one", videoTenant)
	return f
}

func (f *videoFixture) login(token, tenant string) {
	f.t.Helper()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: f.server.URL, AccessToken: token, ExpiresAt: time.Now().Add(time.Hour), TenantGUID: tenant}); err != nil {
		f.t.Fatal(err)
	}
}

// run returns command output, the process stdout used by JSON and YAML, stderr and the error.
func (f *videoFixture) run(format string, args ...string) (string, string, error) {
	f.t.Helper()
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(f.server.URL, 5*time.Second, true, client.RetryOptions{MaxRetries: 2}, logging.New(logging.LevelError)).WithTenant(f.tenant), nil
	}
	root := &cobra.Command{Use: "checklist", SilenceErrors: true, SilenceUsage: true}
	root.AddCommand(newChecklistFromVideoCmd(factory, &format), newChecklistVideoDraftCmd(factory, &format))
	var out, stderr bytes.Buffer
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

func (f *videoFixture) accept(extra ...string) []string {
	return append([]string{"from-video", f.file, "--tenant", videoTenant, "--max-credits", "3", "--confirm-privacy"}, extra...)
}

func (f *videoFixture) uploads() (rows []videoCall) {
	for _, call := range f.calls {
		if call.method == http.MethodPost {
			rows = append(rows, call)
		}
	}
	return rows
}

func TestChecklistVideoShowsPriceAndSendsNothingWithoutConsent(t *testing.T) {
	f := newVideoFixture(t)
	out, _, err := f.run("table", "from-video", f.file)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Credit ceiling: 3", videoTenant, "Nothing was sent", "--max-credits 3", "face or name", "sampled frames"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	out, _, err = f.run("json", "from-video", f.file, "--tenant", videoTenant, "--max-credits", "3")
	var quote map[string]any
	if err != nil || json.Unmarshal([]byte(out), &quote) != nil || quote["uploaded"] != false || quote["maximumCredits"] != float64(3) {
		t.Fatalf("quote = %s, %v", out, err)
	}
	if len(f.uploads()) != 0 || len(f.calls) != 2 {
		t.Fatalf("calls = %+v", f.calls)
	}
}

func TestChecklistVideoRefusesBeforeUpload(t *testing.T) {
	f := newVideoFixture(t)
	webm := filepath.Join(f.home, "clip.webm")
	empty := filepath.Join(f.home, "empty.mov")
	large := filepath.Join(f.home, "large.mp4")
	for name, size := range map[string]int64{webm: 1, empty: 0, large: checklistVideoMaxBytes + 1} {
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(name, size); err != nil {
			t.Fatal(err)
		}
	}
	cases := map[string][]string{
		"no ceiling":     {"from-video", f.file, "--tenant", videoTenant, "--confirm-privacy"},
		"no company":     {"from-video", f.file, "--max-credits", "3", "--confirm-privacy"},
		"other company":  {"from-video", f.file, "--tenant", otherTenant, "--max-credits", "3", "--confirm-privacy"},
		"lower ceiling":  {"from-video", f.file, "--tenant", videoTenant, "--max-credits", "2", "--confirm-privacy"},
		"higher ceiling": {"from-video", f.file, "--tenant", videoTenant, "--max-credits", "4", "--confirm-privacy"},
		"type":           {"from-video", webm},
		"empty":          {"from-video", empty},
		"large":          {"from-video", large},
		"missing":        {"from-video", filepath.Join(f.home, "none.mp4")},
		"directory":      {"from-video", f.home},
	}
	for name, args := range cases {
		if _, _, err := f.run("table", args...); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	for _, price := range []string{`{}`, `{"maximumCredits":-1,"maxBytes":20971520,"maxSeconds":60}`, `{"maximumCredits":3,"maxBytes":20971521,"maxSeconds":60}`, `{"maximumCredits":3,"maxBytes":20971520,"maxSeconds":61}`, `<html>`} {
		f.price = price
		if _, _, err := f.run("table", f.accept()...); err == nil {
			t.Errorf("price %s accepted", price)
		}
	}
	if len(f.uploads()) != 0 {
		t.Fatal("recording sent after a refusal")
	}
}

func TestChecklistVideoUploadsExactBytesAndLinksLocalClips(t *testing.T) {
	f := newVideoFixture(t)
	out, stderr, err := f.run("json", f.accept()...)
	if err != nil {
		t.Fatal(err)
	}
	uploads := f.uploads()
	if len(uploads) != 1 || uploads[0].path != "/api/listgeneration/video/draft" || uploads[0].credits != "3" || uploads[0].privacy != "true" ||
		uploads[0].mime != "video/mp4" || uploads[0].fileName != "recording.mp4" || string(uploads[0].video) != "fake video bytes" || uploads[0].tenant != videoTenant {
		t.Fatalf("uploads = %+v", uploads)
	}
	if !strings.Contains(stderr, "Credit ceiling: 3") || strings.Contains(out, "drop-me") {
		t.Fatalf("stderr %q, out %q", stderr, out)
	}
	var draft struct {
		checklistVideoDraft
		Warning, Review string
	}
	if err := json.Unmarshal([]byte(out), &draft); err != nil {
		t.Fatal(err)
	}
	clip := draft.Steps[1].Clip
	if len(draft.Steps) != 2 || clip == nil || clip.File != f.file || clip.StartMs != 4500 || clip.EndMs != 9000 ||
		!strings.HasPrefix(clip.URI, "file:///") || !strings.HasSuffix(clip.URI, "#t=4.500,9.000") || strings.Contains(clip.URI, " ") {
		t.Fatalf("clip = %+v", clip)
	}
	if !strings.Contains(draft.Warning, "safety steps may be missing") || !strings.Contains(draft.Review, "cannot approve") {
		t.Fatal("missing review guidance")
	}
	out, _, err = f.run("table", f.accept()...)
	if err != nil || strings.ContainsRune(out, '\x1b') || !strings.Contains(out, "4.500–9.000") || !strings.Contains(out, "WARNING") || !strings.Contains(out, "Charged: 3 credits") {
		t.Fatalf("table = %q, %v", out, err)
	}
}

func TestChecklistVideoRecoversWithIdenticalBytesAfterALostReply(t *testing.T) {
	f := newVideoFixture(t)
	f.dropFirst = true
	_, _, err := f.run("table", f.accept()...)
	if err == nil || !strings.Contains(err.Error(), "without a second charge") || len(f.uploads()) != 1 {
		t.Fatalf("lost reply: %v, %d uploads", err, len(f.uploads()))
	}
	f.reply = strings.Replace(videoReply, `"replayed":false`, `"replayed":true`, 1)
	out, _, err := f.run("table", f.accept()...)
	uploads := f.uploads()
	if err != nil || len(uploads) != 2 || !bytes.Equal(uploads[0].video, uploads[1].video) || !strings.Contains(out, "No new analysis") {
		t.Fatalf("replay: %v %s", err, out)
	}
}

func TestChecklistVideoKeepsOneLoginAndFollowsLaterSwitches(t *testing.T) {
	f := newVideoFixture(t)
	f.tenant = ""
	f.onPrice = func() { f.login("user-two", otherTenant) }
	if _, _, err := f.run("table", f.accept()...); err != nil {
		t.Fatal(err)
	}
	upload := f.uploads()[0]
	if upload.token != "Bearer user-one" || upload.tenant != videoTenant {
		t.Fatalf("switched between price and upload: %+v", upload)
	}
	f.onPrice = nil
	if _, _, err := f.run("table", f.accept()...); err == nil || len(f.uploads()) != 1 {
		t.Fatal("recording sent to the newly selected company")
	}
	f.status, f.reply = 404, "private detail"
	_, _, err := f.run("table", "video-draft", videoDraft)
	last := f.calls[len(f.calls)-1]
	if err == nil || strings.Contains(err.Error(), "private detail") || last.token != "Bearer user-two" || last.tenant != otherTenant {
		t.Fatalf("other user read: %v %+v", err, last)
	}
}

func TestChecklistVideoReportsDenialsAndErrorCodesAsFailures(t *testing.T) {
	f := newVideoFixture(t)
	for _, status := range []int{307, 400, 401, 403, 404, 409, 413, 429, 500} {
		f.status, f.reply = status, "private detail"
		before := len(f.uploads())
		_, _, err := f.run("table", f.accept()...)
		if err == nil || strings.Contains(err.Error(), "private detail") || len(f.uploads()) != before+1 {
			t.Errorf("status %d: %v", status, err)
		}
	}
	f.status = 200
	for _, code := range []string{"price_changed", "quota_exhausted", "request_in_progress", "request_conflict", "new_code"} {
		f.reply = strings.Replace(videoReply, `"errorCode":null`, fmt.Sprintf(`"errorCode":%q`, code), 1)
		out, _, err := f.run("json", f.accept()...)
		if err == nil || out != "" || !strings.Contains(err.Error(), code) || !strings.Contains(err.Error(), videoDraft) {
			t.Errorf("%s: %q %v", code, out, err)
		}
	}
	f.reply = strings.NewReplacer(`"errorCode":null`, `"errorCode":"analysis_unavailable"`, `"creditsCharged":3`, `"creditsCharged":null`, `"settled"`, `"reconciliation-required"`).Replace(videoReply)
	if _, _, err := f.run("table", f.accept()...); err == nil || !strings.Contains(err.Error(), "not confirmed (reconciliation-required)") {
		t.Errorf("unknown charge: %v", err)
	}
}

func TestChecklistVideoRejectsMalformedDrafts(t *testing.T) {
	f := newVideoFixture(t)
	for _, change := range [][2]string{
		{`"safetyReviewRequired":true`, `"safetyReviewRequired":false`},
		{`"startMs":4500`, `"startMs":0`},
		{`"startMs":0,`, ``},
		{`"endMs":9000`, `"endMs":9001`},
		{`"endMs":4500`, `"endMs":0`},
		{`"durationMs":9000`, `"durationMs":60001`},
		{`22222222-2222-4222-8222-222222222222`, `11111111-1111-4111-8111-111111111111`},
		{`"content":"Open cover"`, `"content":" "`},
	} {
		f.reply = strings.Replace(videoReply, change[0], change[1], 1)
		if f.reply == videoReply {
			t.Fatalf("fixture did not change: %v", change)
		}
		if out, _, err := f.run("json", f.accept()...); err == nil || out != "" {
			t.Errorf("accepted %v", change)
		}
	}
}

func TestChecklistVideoDraftReadsPrivatelyWithoutUploading(t *testing.T) {
	f := newVideoFixture(t)
	out, _, err := f.run("json", "video-draft", videoDraft, "--file", f.file)
	if err != nil || !strings.Contains(out, "#t=4.500,9.000") {
		t.Fatalf("%s %v", out, err)
	}
	if out, _, err = f.run("json", "video-draft", videoDraft); err != nil || strings.Contains(out, `"clip"`) {
		t.Fatalf("%s %v", out, err)
	}
	if len(f.calls) != 2 || f.calls[0].method != http.MethodGet || f.calls[0].path != "/api/listgeneration/video/"+videoDraft {
		t.Fatalf("calls = %+v", f.calls)
	}
	if _, _, err = f.run("json", "video-draft", otherTenant); err == nil {
		t.Fatal("accepted another draft's reply")
	}
	if _, _, err = f.run("json", "video-draft", "../price"); err == nil || len(f.calls) != 3 {
		t.Fatal("invalid GUID was sent")
	}
}

func TestChecklistVideoURIAndRegistration(t *testing.T) {
	if runtime.GOOS != "windows" {
		if got := checklistVideoURI("/tmp/a #1?.mov", 0, 60000); got != "file:///tmp/a%20%231%3F.mov#t=0.000,60.000" {
			t.Fatal(got)
		}
	}
	parent, _, err := rootCmd.Find([]string{"checklist"})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, command := range parent.Commands() {
		names[command.Name()] = true
	}
	if !names["from-video"] || !names["video-draft"] || !names["list"] || names["video-approve"] || names["approve"] {
		t.Fatalf("checklist commands = %v", names)
	}
}
