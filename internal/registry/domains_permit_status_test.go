package registry

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	permitStatusWorkorderGUID = "55555555-5555-4555-8555-555555555555"
	permitStatusPermitGUID    = "66666666-6666-4666-8666-666666666666"
)

// runPermit executes one permit command and returns stderr, the request count and the error.
func runPermit(t *testing.T, stdin io.Reader, code int, body string, args ...string) (string, int32, error) {
	t.Helper()
	var calls atomic.Int32
	api := projectTransportClient(t, "login", client.RetryOptions{}, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		want := "GET /api/workpermit/linked/workorder/" + permitStatusWorkorderGUID
		if args[0] == "revoke" {
			want = "POST /api/workpermit/by-guid/" + permitStatusPermitGUID + "/revoke"
		}
		if got := r.Method + " " + r.URL.RequestURI(); got != want {
			t.Errorf("request = %s, want %s", got, want)
		}
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	})
	format := "json"
	command := buildDomainCommand(findDomain("work-permit-lifecycle"), func() (*client.APIClient, error) { return api, nil },
		logging.New(logging.LevelError), &format, &ExportConfig{})
	var stderr bytes.Buffer
	command.SilenceErrors, command.SilenceUsage = true, true
	command.SetIn(stdin)
	command.SetOut(io.Discard)
	command.SetErr(&stderr)
	command.SetArgs(args)
	err := command.Execute()
	return stderr.String(), calls.Load(), err
}

func TestPermitStatusReadsLinkedPermits(t *testing.T) {
	row := `{"guid":"` + permitStatusPermitGUID + `","title":"Hot work","status":"active","startDate":"2027-01-01T08:00:00Z","endDate":null}`
	for name, test := range map[string]struct {
		code           int
		body, note, er string
	}{
		"linked":     {200, "[" + row + "]", "", ""},
		"none":       {200, "[]", "No permit is linked", ""},
		"full page":  {200, "[" + strings.TrimSuffix(strings.Repeat(row+",", permitStatusLimit), ",") + "]", "may be incomplete", ""},
		"null":       {200, "null", "", "status is unknown"},
		"not a list": {200, `{"items":[]}`, "", "status is unknown"},
		"no status":  {200, `[{"guid":"` + permitStatusPermitGUID + `"}]`, "", "status is unknown"},
		"forbidden":  {403, `{"error":"Forbidden"}`, "", "403"},
	} {
		t.Run(name, func(t *testing.T) {
			stderr, calls, err := runPermit(t, strings.NewReader(""), test.code, test.body, "status", "--workorder", permitStatusWorkorderGUID)
			if calls != 1 {
				t.Fatalf("requests = %d, want 1", calls)
			}
			if (test.er == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), test.er)) {
				t.Fatalf("error = %v, want %q", err, test.er)
			}
			if test.note == "" && stderr != "" || !strings.Contains(stderr, test.note) {
				t.Fatalf("stderr = %q, want %q", stderr, test.note)
			}
		})
	}
}

func TestPermitRevokeAsksBeforeSending(t *testing.T) {
	for answer, wantCalls := range map[string]int32{"y\n": 1, "YES\n": 1, "n\n": 0, "\n": 0, "": 0, "yep\n": 0} {
		stderr, calls, err := runPermit(t, strings.NewReader(answer), 200, `{"status":"revoked"}`, "revoke", permitStatusPermitGUID)
		if calls != wantCalls || (err == nil) != (wantCalls == 1) {
			t.Fatalf("answer %q: requests = %d, error = %v", answer, calls, err)
		}
		if !strings.Contains(stderr, permitStatusPermitGUID) || !strings.Contains(stderr, "[y/N]") {
			t.Fatalf("answer %q: the question must name the permit: %q", answer, stderr)
		}
	}
}

func TestPermitRevokeNeedsATerminal(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	_, _ = writer.WriteString("y\n")
	_ = writer.Close()
	_, calls, err := runPermit(t, reader, 200, `{"status":"revoked"}`, "revoke", permitStatusPermitGUID)
	if calls != 0 || err == nil || !strings.Contains(err.Error(), "terminal") {
		t.Fatalf("requests = %d, error = %v", calls, err)
	}
}

func TestPermitRevokeReportsTheOutcome(t *testing.T) {
	for name, test := range map[string]struct {
		code       int
		body, want string
		unknown    bool
	}{
		"closed permit":  {400, `{"error":"Cannot revoke a permit with status Completed."}`, "Cannot revoke a permit with status Completed.", false},
		"forbidden":      {403, `{"error":"Forbidden"}`, "403", false},
		"server failure": {500, `{}`, "may or may not be revoked", true},
		"not confirmed":  {200, `{"status":"active"}`, "did not confirm", false},
	} {
		t.Run(name, func(t *testing.T) {
			_, calls, err := runPermit(t, strings.NewReader("y\n"), test.code, test.body, "revoke", permitStatusPermitGUID)
			if calls != 1 || err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("requests = %d, error = %v, want %q", calls, err, test.want)
			}
			if strings.Contains(err.Error(), "may or may not") != test.unknown {
				t.Fatalf("outcome wording is wrong: %v", err)
			}
		})
	}
}

func TestPermitStatusAndRevokeRejectBadInputBeforeSending(t *testing.T) {
	for _, args := range [][]string{
		{"status"}, {"status", "--workorder", "12"}, {"status", "--workorder", permitStatusWorkorderGUID, "extra"},
		{"revoke"}, {"revoke", "12"}, {"revoke", permitStatusPermitGUID, "extra"}, {"revoke", permitStatusPermitGUID, "--yes"},
	} {
		stderr, calls, err := runPermit(t, strings.NewReader("y\n"), 200, "[]", args...)
		if err == nil || calls != 0 || strings.Contains(stderr, "[y/N]") {
			t.Fatalf("%v: requests = %d, error = %v, stderr = %q", args, calls, err, stderr)
		}
	}
}
