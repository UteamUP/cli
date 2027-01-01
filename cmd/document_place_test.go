package cmd

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/registry"
)

// placeServer answers like the placement API and records what the command sent.
type placeServer struct {
	price         int
	canRead       bool
	listStatus    int
	uploadStatus  map[string]int    // file name -> refusal
	stored        map[string]string // sha256 -> document GUID
	outcomes      map[string]string // file name -> extra suggestion JSON
	waiting       []string          // suggestion items, newest first
	calls         []string
	keys          map[string]bool
	readBodies    []map[string]any
	readStatus    int
	readErrorBody string
}

func placeGUID(n int) string { return fmt.Sprintf("405c920e-6215-4beb-8ca6-%012d", n) }

func placeItem(name, guid, extra string) string {
	return fmt.Sprintf(`{"fileName":%q,"suggestion":{"documentGuid":%q,"version":1,"readState":"None",%s}}`, name, strings.ToUpper(guid), extra)
}

func (s *placeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.calls = append(s.calls, r.Method+" "+r.URL.Path)
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.URL.Path == placeSuggestionsPath:
		if s.listStatus != 0 {
			w.WriteHeader(s.listStatus)
			return
		}
		var page int
		_, _ = fmt.Sscan(r.URL.Query().Get("page"), &page)
		start := min((page-1)*placePageSize, len(s.waiting))
		end := min(start+placePageSize, len(s.waiting))
		fmt.Fprintf(w, `{"maturity":"Preview","page":%d,"hasMore":%t,"canRead":%t,"creditsPerRead":%d,"items":[%s]}`,
			page, end < len(s.waiting), s.canRead, s.price, strings.Join(s.waiting[start:end], ","))
	case strings.HasPrefix(r.URL.Path, "/api/document/by-hash/"):
		if guid := s.stored[filepath.Base(r.URL.Path)]; guid != "" {
			fmt.Fprintf(w, `{"guid":%q}`, guid)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case r.URL.Path == "/api/document/upload":
		file, header, err := r.FormFile("file")
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		content, _ := io.ReadAll(file)
		if status := s.uploadStatus[header.Filename]; status != 0 {
			w.WriteHeader(status)
			return
		}
		key := r.Header.Get("Idempotency-Key")
		if !validPublicGUID(key) || s.keys[key] {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s.keys[key] = true
		guid := placeGUID(100 + len(s.waiting))
		sum := sha256.Sum256(content)
		s.stored[hex.EncodeToString(sum[:])] = guid
		extra := s.outcomes[header.Filename]
		if extra == "" {
			extra = `"outcome":"NoExactMatch"`
		}
		s.waiting = append([]string{placeItem(header.Filename, guid, extra)}, s.waiting...)
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintf(w, `{"guid":%q}`, guid)
	case r.URL.Path == placeReadPath:
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.readBodies = append(s.readBodies, body)
		if s.readStatus != 0 {
			w.WriteHeader(s.readStatus)
			_, _ = io.WriteString(w, s.readErrorBody)
			return
		}
		count := len(body["sources"].([]any))
		fmt.Fprintf(w, `{"queued":%d,"alreadyQueued":0,"alreadyRead":0,"maximumCredits":%d}`, count, count*s.price)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (s *placeServer) count(call string) int {
	total := 0
	for _, made := range s.calls {
		if made == call {
			total++
		}
	}
	return total
}

func runPlace(t *testing.T, server *placeServer, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	if server.stored == nil {
		server.stored = map[string]string{}
	}
	server.keys = map[string]bool{}
	factory := newJournalImagesTestClient(t, server.ServeHTTP)
	format := "table"
	for _, command := range registry.DefaultRegistry.BuildCommands(factory, logging.New(logging.LevelError), &format, &registry.ExportConfig{}) {
		if command.Name() != "document" {
			continue
		}
		addDocumentPlaceFolder(command, factory, &format)
		var out, progress bytes.Buffer
		command.SilenceUsage, command.SilenceErrors = true, true
		command.SetOut(&out)
		command.SetErr(&progress)
		command.SetArgs(append([]string{"place"}, args...))
		err = command.Execute()
		return out.String(), progress.String(), err
	}
	t.Fatal("document command is missing")
	return "", "", nil
}

func placeFolder(t *testing.T, files map[string]string) string {
	t.Helper()
	folder := t.TempDir()
	for name, content := range files {
		path := filepath.Join(folder, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return folder
}

func wantLine(t *testing.T, text string, parts ...string) {
	t.Helper()
lines:
	for _, line := range strings.Split(text, "\n") {
		for _, part := range parts {
			if !strings.Contains(line, part) {
				continue lines
			}
		}
		return
	}
	t.Errorf("no line contains %q in:\n%s", parts, text)
}

func TestDocumentPlaceDryRunOnlyReads(t *testing.T) {
	folder := placeFolder(t, map[string]string{
		"pump.pdf": "pump", "copy.pdf": "pump", "known.pdf": "known", "setup.exe": "x", "empty.pdf": "",
		".hidden.pdf": "h", "~$open.docx": "lock", "sub/deep.pdf": "deep",
	})
	sum := sha256.Sum256([]byte("known"))
	server := &placeServer{price: 7, canRead: true, stored: map[string]string{hex.EncodeToString(sum[:]): placeGUID(1)}}
	out, _, err := runPlace(t, server, folder, "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range server.calls {
		if !strings.HasPrefix(call, "GET ") {
			t.Errorf("dry run sent %s", call)
		}
	}
	wantLine(t, out, "copy.pdf", placeWouldUpload)
	wantLine(t, out, "pump.pdf", placeSkipped, "same content as copy.pdf")
	wantLine(t, out, "known.pdf", placeAlreadyStored)
	wantLine(t, out, "setup.exe", placeSkipped, "not supported")
	wantLine(t, out, "empty.pdf", placeSkipped, "empty")
	wantLine(t, out, "1 files would be uploaded", "Nothing was changed")
	wantLine(t, out, "up to 7 credits per file")
	for _, hidden := range []string{".hidden.pdf", "open.docx", "deep.pdf"} {
		if strings.Contains(out, hidden) {
			t.Errorf("%s should not be listed", hidden)
		}
	}
	if out, _, err = runPlace(t, server, folder, "--dry-run", "--recursive"); err != nil {
		t.Fatal(err)
	}
	wantLine(t, out, "sub/deep.pdf", placeWouldUpload)
}

func TestDocumentPlaceUploadsAndListsSuggestionsWithoutReadingOrApproving(t *testing.T) {
	folder := placeFolder(t, map[string]string{"pump.pdf": "pump", "two.pdf": "two", "other.txt": "other", "bad.pdf": "bad"})
	asset := placeGUID(50)
	server := &placeServer{price: 5, canRead: true, uploadStatus: map[string]int{"bad.pdf": http.StatusBadRequest}, outcomes: map[string]string{
		"pump.pdf": `"outcome":"Suggested","assetGuid":"` + asset + `","assetName":"Pump\u001b[31m 7","evidence":[{"field":"SerialNumber","origin":"FileName","page":null}],"documentType":"Certificate","validUntil":"2027-06-01"`,
		"two.pdf":  `"outcome":"Ambiguous","candidates":[{"assetGuid":"` + asset + `","assetName":"Fan A"},{"assetGuid":"` + asset + `","assetName":"Fan B"}]`,
	}}
	out, _, err := runPlace(t, server, folder)
	if err == nil || !strings.Contains(err.Error(), "some files were not uploaded") {
		t.Fatalf("error = %v, want the refused file reported", err)
	}
	wantLine(t, out, "pump.pdf", placeUploaded, "Pump", "SerialNumber (file name)", "Certificate", "valid until 2027-06-01? (confirm)")
	wantLine(t, out, "two.pdf", placeUploaded, "several assets match: Fan A, Fan B")
	wantLine(t, out, "other.txt", placeUploaded, "no exact match")
	wantLine(t, out, "bad.pdf", placeFailed, "400")
	wantLine(t, out, "AI can read 1 files", "--max-credits-per-file 5")
	wantLine(t, out, "approve at /documents/pending")
	if strings.Contains(out, "\x1b") {
		t.Error("an asset name reached the terminal unescaped")
	}
	if server.count("POST /api/document/upload") != 4 || len(server.readBodies) != 0 {
		t.Errorf("calls = %v", server.calls)
	}

	// A second run finds the stored content and uploads only the refused file again.
	server.calls, server.uploadStatus = nil, nil
	if out, _, err = runPlace(t, server, folder); err != nil {
		t.Fatal(err)
	}
	wantLine(t, out, "pump.pdf", placeAlreadyStored, "SerialNumber (file name)")
	if server.count("POST /api/document/upload") != 1 {
		t.Errorf("calls = %v", server.calls)
	}
}

func TestDocumentPlaceReadsOnlyWithinTheLimit(t *testing.T) {
	files := map[string]string{"match.pdf": "match"}
	for i := range 45 {
		files[fmt.Sprintf("f%02d.pdf", i)] = fmt.Sprint("content ", i)
	}
	folder := placeFolder(t, files)
	outcomes := map[string]string{
		"match.pdf": `"outcome":"Suggested"`,
		"f00.pdf":   `"outcome":"NoExactMatch","readState":"Failed","readProblem":"Interrupted"`,
	}
	server := &placeServer{price: 5, canRead: true, outcomes: outcomes}
	out, progress, err := runPlace(t, server, folder, "--max-credits-per-file", "6")
	if err != nil {
		t.Fatal(err)
	}
	if len(server.readBodies) != 2 || len(server.readBodies[0]["sources"].([]any)) != 40 || len(server.readBodies[1]["sources"].([]any)) != 4 {
		t.Fatalf("read requests = %v", server.readBodies)
	}
	for _, body := range server.readBodies {
		if body["maximumCreditsPerFile"] != float64(6) || len(body) != 2 {
			t.Errorf("read body = %v", body)
		}
	}
	wantLine(t, progress, "44 files", "up to 5 credits each", "220 in all", "limit is 6")
	wantLine(t, out, "44 queued", "220 credits")
	wantLine(t, out, "f00.pdf", "AI read failed: Interrupted")

	for name, server := range map[string]*placeServer{
		"above your limit": {price: 7, canRead: true},
		"AI.Use":           {price: 1},
	} {
		if _, _, err := runPlace(t, server, folder, "--max-credits-per-file", "6"); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("error = %v, want %q", err, name)
		}
		if len(server.calls) != 1 {
			t.Errorf("%s: calls = %v, want only the list", name, server.calls)
		}
	}
}

func TestDocumentPlaceReportsAReadThatWasRefusedAfterUpload(t *testing.T) {
	folder := placeFolder(t, map[string]string{"a.pdf": "a"})
	for status, want := range map[int]string{http.StatusConflict: "price went above your limit", http.StatusInternalServerError: "not confirmed"} {
		server := &placeServer{price: 5, canRead: true, readStatus: status, readErrorBody: `{"code":"document_read_price_changed"}`}
		out, _, err := runPlace(t, server, folder, "--max-credits-per-file", "5")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want %q", err, want)
		}
		wantLine(t, out, "a.pdf", placeUploaded)
		if len(server.readBodies) != 1 {
			t.Errorf("the read was sent %d times", len(server.readBodies))
		}
	}
}

func TestDocumentPlaceStopsWhenAnUploadIsNotConfirmed(t *testing.T) {
	folder := placeFolder(t, map[string]string{"a.pdf": "a", "b.pdf": "b"})
	for status, want := range map[int]string{http.StatusBadGateway: placeUnknown, http.StatusForbidden: placeFailed} {
		server := &placeServer{uploadStatus: map[string]int{"a.pdf": status}}
		out, _, err := runPlace(t, server, folder)
		if err == nil || server.count("POST /api/document/upload") != 1 {
			t.Errorf("error = %v, calls = %v", err, server.calls)
		}
		wantLine(t, out, "a.pdf", want)
		wantLine(t, out, "b.pdf", placeNotSent)
	}
}

func TestDocumentPlaceStopsBeforeUploadWithoutAccess(t *testing.T) {
	folder := placeFolder(t, map[string]string{"a.pdf": "a"})
	for _, extra := range [][]string{nil, {"--dry-run"}} {
		server := &placeServer{listStatus: http.StatusForbidden}
		_, _, err := runPlace(t, server, append([]string{folder}, extra...)...)
		if err == nil || !strings.Contains(err.Error(), "DocumentPlacementPreview") || len(server.calls) != 1 {
			t.Errorf("error = %v, calls = %v", err, server.calls)
		}
	}
}

func TestDocumentPlaceRejectsBadInputLocally(t *testing.T) {
	folder := placeFolder(t, map[string]string{"a.pdf": "a"})
	refs := filepath.Join(t.TempDir(), "refs.json")
	if err := os.WriteFile(refs, []byte(`[{"documentGuid":"`+placeGUID(1)+`","version":1}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	many := map[string]string{}
	for i := range 101 {
		many[fmt.Sprintf("%d.pdf", i)] = fmt.Sprint(i)
	}
	for _, args := range [][]string{
		{}, {"--dry-run"}, {folder, folder}, {filepath.Join(folder, "missing")}, {placeFolder(t, many)},
		{placeFolder(t, map[string]string{"a.exe": "a"})}, {folder, "--max-credits-per-file", "-1"}, {folder, "--max-credits-per-file", "10001"},
		{"--sources-file", refs}, {"--sources-file", refs, "--dry-run=false"}, {folder, "--sources-file", refs, "--dry-run"},
		{"--sources-file", refs, "--dry-run", "--max-credits-per-file", "5"},
	} {
		server := &placeServer{price: 1, canRead: true}
		if _, _, err := runPlace(t, server, args...); err == nil || len(server.calls) != 0 {
			t.Errorf("args %q: error = %v, calls = %v", args, err, server.calls)
		}
	}
	server := &placeServer{}
	_, _, _ = runPlace(t, server, "--sources-file", refs, "--dry-run")
	if len(server.calls) != 1 || server.calls[0] != "POST /api/documentplacement/asset-preview" {
		t.Errorf("calls = %v, want the existing preview", server.calls)
	}
}
