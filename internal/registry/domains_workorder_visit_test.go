package registry

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	visitTestGUID     = "6b0f6f0e-9a3e-4b55-9a53-0c4a1f0c7f11"
	visitTestOrder    = "ca9cc908-c97f-4cdc-99e5-46c1be759e8d"
	visitTestRevision = "f2b7a2de-6f0c-4c4a-8c39-5a5a2f4b9d10"
	visitTestLink     = "https://app.uteamup.com/public/visit#private-one-time-token-0123456789abcdefghijklmnop"
	visitTestReview   = "https://app.uteamup.com/workorders/" + visitTestOrder + "?visit=" + visitTestGUID
)

type visitRun struct {
	requests       []recordedDomainRequest
	stdout, stderr string
	diagnostics    string // debug log lines
	exportDir      string
	err            error
}

func runVisit(t *testing.T, authMethod, format, response string, args ...string) visitRun {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	run := visitRun{exportDir: t.TempDir()}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorded := recordedDomainRequest{method: r.Method, path: r.URL.Path, query: r.URL.Query(), header: r.Header.Clone()}
		if body, _ := io.ReadAll(r.Body); len(body) > 0 {
			if err := json.Unmarshal(body, &recorded.body); err != nil {
				t.Errorf("decode body: %v", err)
			}
		}
		run.requests = append(run.requests, recorded)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin: server.URL, AccessToken: "visit-session", AuthMethod: authMethod,
		ExpiresAt: time.Now().Add(time.Hour), TenantGUID: "55555555-5555-4555-8555-555555555555",
	}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelDebug)
	apiClient := client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{}, logger)
	command := buildDomainCommand(findDomain("workorder"), func() (*client.APIClient, error) { return apiClient, nil },
		logger, &format, &ExportConfig{Enabled: true, Dir: run.exportDir})
	command.SilenceErrors, command.SilenceUsage = true, true
	command.SetArgs(append([]string{"visit"}, args...))
	var stderr bytes.Buffer
	command.SetErr(&stderr)
	debugLog, err := os.CreateTemp(t.TempDir(), "debug")
	if err != nil {
		t.Fatal(err)
	}
	originalStderr := os.Stderr
	os.Stderr = debugLog
	run.stdout = captureRegistryStdout(t, func() { run.err = command.Execute() })
	os.Stderr = originalStderr
	_ = debugLog.Close()
	logged, err := os.ReadFile(debugLog.Name())
	if err != nil {
		t.Fatal(err)
	}
	run.diagnostics = string(logged)
	run.stderr = stderr.String()
	return run
}

func TestWorkorderVisitUsesStaffContract(t *testing.T) {
	for _, test := range []struct {
		args         []string
		method, path string
		body         map[string]any
	}{
		{[]string{"create", "--workorder-guid", visitTestOrder, "--email", " contractor@example.com "}, "POST", "/api/workorder/visits",
			map[string]any{"workorderGuid": visitTestOrder, "email": "contractor@example.com", "expiresInDays": float64(7), "language": "en"}},
		{[]string{"create", "--workorder-guid", visitTestOrder, "--email", "contractor@example.com", "--expires-in-days", "30", "--language", "is"}, "POST", "/api/workorder/visits",
			map[string]any{"workorderGuid": visitTestOrder, "email": "contractor@example.com", "expiresInDays": float64(30), "language": "is"}},
		{[]string{"list", visitTestOrder}, "GET", "/api/workorder/visits/by-workorder/" + visitTestOrder, nil},
		{[]string{"accept", visitTestGUID, "--revision", visitTestRevision}, "POST", "/api/workorder/visits/" + visitTestGUID + "/accept",
			map[string]any{"revision": visitTestRevision}},
		{[]string{"return", visitTestGUID, "--revision", visitTestRevision, "--note", "Add a photo"}, "POST", "/api/workorder/visits/" + visitTestGUID + "/return",
			map[string]any{"revision": visitTestRevision, "note": "Add a photo"}},
		{[]string{"revoke", visitTestGUID}, "POST", "/api/workorder/visits/" + visitTestGUID + "/revoke", nil},
	} {
		run := runVisit(t, "login", "json", `{}`, test.args...)
		if run.err != nil || len(run.requests) != 1 {
			t.Fatalf("%v: %d requests, error %v", test.args, len(run.requests), run.err)
		}
		got, _ := json.Marshal(run.requests[0].body)
		want, _ := json.Marshal(test.body)
		if run.requests[0].method != test.method || run.requests[0].path != test.path || len(run.requests[0].query) != 0 || !bytes.Equal(got, want) {
			t.Errorf("%v sent %s %s %s", test.args, run.requests[0].method, run.requests[0].path, got)
		}
		assertOnlyFiles(t, run.exportDir)
	}
}

func TestWorkorderVisitRejectsInvalidInputBeforeRequest(t *testing.T) {
	create := []string{"create", "--workorder-guid", visitTestOrder, "--email"}
	review := []string{"return", visitTestGUID, "--revision", visitTestRevision}
	for _, args := range [][]string{
		{"create", "--email", "contractor@example.com"},
		{"create", "--workorder-guid", "42", "--email", "contractor@example.com"},
		append(create[:4:4], "Contractor <contractor@example.com>"),
		append(create[:4:4], "a@example.com,b@example.com"),
		append(create[:4:4], strings.Repeat("a", 250)+"@example.com"),
		append(create[:4:4], "contractor@example.com", "--expires-in-days", "0"),
		append(create[:4:4], "contractor@example.com", "--expires-in-days", "31"),
		append(create[:4:4], "contractor@example.com", "--language", "eng"),
		{"list"}, {"list", "7"}, {"list", visitTestOrder, "extra"},
		{"accept", visitTestGUID}, {"accept", visitTestGUID, "--revision", emptyUUIDValue},
		{"accept", visitTestGUID, "--revision", visitTestRevision, "--note", "no"},
		review, append(review[:4:4], "--note", "  "),
		append(review[:4:4], "--note", strings.Repeat("a", 1001)),
		append(review[:4:4], "--note", strings.Repeat("😀", 501)),
		{"return", visitTestGUID, "--note", "Add a photo"},
		{"revoke"}, {"revoke", emptyUUIDValue},
	} {
		run := runVisit(t, "login", "json", `{}`, args...)
		if run.err == nil || len(run.requests) != 0 {
			t.Errorf("%v must be rejected before a request", args)
		}
	}
	run := runVisit(t, "login", "json", `{}`, "revoke", visitTestLink)
	if run.err == nil || strings.Contains(run.err.Error()+run.stderr, "private-one-time-token") {
		t.Error("a link pasted by mistake must be rejected without repeating it")
	}
	run = runVisit(t, "login", "json", `{}`, append(review[:4:4], "--note", strings.Repeat("😀", 500))...)
	if run.err != nil || len(run.requests) != 1 {
		t.Errorf("a 1000-unit note must be sent: %v", run.err)
	}
}

func mcpVisitResponse(payload string) string {
	text, _ := json.Marshal(payload)
	return `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":` + string(text) + `}]}}`
}

func TestWorkorderVisitAcceptByPerson(t *testing.T) {
	for _, method := range []string{"login", "saml", "browser"} {
		run := runVisit(t, method, "json", `{"visitGuid":"`+visitTestGUID+`","status":"accepted"}`, "accept", visitTestGUID, "--revision", visitTestRevision)
		if run.err != nil || len(run.requests) != 1 || !strings.HasSuffix(run.requests[0].path, "/accept") || !strings.Contains(run.stdout, `"accepted"`) {
			t.Errorf("%s: a signed-in person must reach the decision route: %v", method, run.err)
		}
	}
}

func TestWorkorderVisitAcceptWithKeyOnlyReturnsReviewLink(t *testing.T) {
	accept := []string{"accept", visitTestGUID, "--revision", visitTestRevision}
	for _, format := range []string{"json", "yaml", "table"} {
		run := runVisit(t, "apikey", format, mcpVisitResponse(`{"visitGuid":"`+visitTestGUID+`","reviewUrl":"`+visitTestReview+`","requiresPerson":true}`), accept...)
		if run.err != nil || len(run.requests) != 1 || run.requests[0].path != "/mcp" {
			t.Fatalf("a key must only use MCP, got %v, error %v", run.requests, run.err)
		}
		params, _ := run.requests[0].body["params"].(map[string]any)
		arguments, _ := params["arguments"].(map[string]any)
		if params["name"] != "uteamup_workorder_visit_accept" || len(arguments) != 2 ||
			arguments["visitGuid"] != visitTestGUID || arguments["revision"] != visitTestRevision {
			t.Errorf("unexpected tool call %v", params)
		}
		if !strings.Contains(run.stdout, visitTestReview) || !strings.Contains(run.stderr, "Not accepted") {
			t.Errorf("%s must show the full review link and say nothing was accepted: %s", format, run.stdout)
		}
	}
	for _, payload := range []string{
		`{"visitGuid":"` + visitTestGUID + `","status":"accepted","reviewUrl":"` + visitTestReview + `"}`,
		`{"visitGuid":"` + visitTestGUID + `","reviewUrl":"` + visitTestReview + `","requiresPerson":false}`,
		`{"visitGuid":"` + visitTestOrder + `","reviewUrl":"` + visitTestReview + `","requiresPerson":true}`,
		`{"visitGuid":"` + visitTestGUID + `","reviewUrl":"javascript:alert(1)","requiresPerson":true}`,
		`{"visitGuid":"` + visitTestGUID + `","requiresPerson":true}`, `[]`,
	} {
		run := runVisit(t, "apikey", "json", mcpVisitResponse(payload), accept...)
		if run.err == nil || run.stdout != "" {
			t.Errorf("a key must never show %s", payload)
		}
	}
}

func TestWorkorderVisitAcceptFailsClosedForUnknownSession(t *testing.T) {
	for _, method := range []string{"", "unknown", "Global Admin"} {
		run := runVisit(t, method, "json", `{}`, "accept", visitTestGUID, "--revision", visitTestRevision)
		if run.err == nil || len(run.requests) != 0 || !strings.Contains(run.err.Error(), "ut login") {
			t.Errorf("session %q must be refused before a request: %v", method, run.err)
		}
	}
}

func TestWorkorderVisitCreateShowsLinkOnceAndWarnsWhenEmailFails(t *testing.T) {
	create := []string{"create", "--workorder-guid", visitTestOrder, "--email", "contractor@example.com"}
	response := func(sent string) string {
		return `{"visit":{"visitGuid":"` + visitTestGUID + `","status":"invited"},"visitUrl":"` + visitTestLink + `","emailSent":` + sent + `}`
	}
	for _, format := range []string{"json", "yaml", "table"} {
		run := runVisit(t, "login", format, response("false"), create...)
		if run.err != nil || strings.Count(run.stdout, visitTestLink) != 1 || !strings.Contains(run.stdout, visitTestGUID) {
			t.Errorf("%s must show the visit and the full link once: %s", format, run.stdout)
		}
		if !strings.Contains(run.stderr, "email was not sent") || strings.Contains(run.stderr, "private-one-time-token") {
			t.Errorf("%s must warn without repeating the link: %s", format, run.stderr)
		}
		assertOnlyFiles(t, run.exportDir)
	}
	if run := runVisit(t, "login", "json", response("true"), create...); run.err != nil || run.stderr != "" {
		t.Errorf("a sent email needs no warning: %s %v", run.stderr, run.err)
	}
}

func TestWorkorderVisitKeepsPrivateValuesOutOfDiagnostics(t *testing.T) {
	invitation := `{"visit":{"visitGuid":"` + visitTestGUID + `"},"visitUrl":"` + visitTestLink + `","emailSent":true}`
	for _, args := range [][]string{
		{"create", "--workorder-guid", visitTestOrder, "--email", "contractor@example.com"},
		{"return", visitTestGUID, "--revision", visitTestRevision, "--note", "Private remark"},
	} {
		run := runVisit(t, "login", "json", invitation, args...)
		if run.err != nil || !strings.Contains(run.diagnostics, "/api/workorder/visits") {
			t.Fatalf("%s: expected a debug line for the request: %v", args[0], run.err)
		}
		for _, private := range []string{"contractor@example.com", "Private remark", "private-one-time-token"} {
			if strings.Contains(run.diagnostics, private) {
				t.Errorf("%s writes %q to diagnostics", args[0], private)
			}
		}
	}
}
