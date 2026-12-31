package registry

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	waitTestOrder  = "ca9cc908-c97f-4cdc-99e5-46c1be759e8d"
	waitTestGUID   = "6b0f6f0e-9a3e-4b55-9a53-0c4a1f0c7f11"
	waitTestSource = "f2b7a2de-6f0c-4c4a-8c39-5a5a2f4b9d10"
)

func TestWorkorderWaitingUsesContract(t *testing.T) {
	setPath := "/api/workorder/by-guid/" + waitTestOrder + "/waiting"
	set := func(reason string, extra ...string) []string {
		return append([]string{"set", waitTestOrder, "--reason", reason}, extra...)
	}
	for _, test := range []struct {
		args         []string
		method, path string
		query        map[string][]string
		body         map[string]any
	}{
		{[]string{"list"}, "GET", "/api/workorder/waiting", map[string][]string{"page": {"1"}, "pageSize": {"50"}}, nil},
		{[]string{"list", "--workorder-guid", waitTestOrder, "--reason", "sparePart", "--page", "2", "--page-size", "100"}, "GET", "/api/workorder/waiting",
			map[string][]string{"page": {"2"}, "pageSize": {"100"}, "reason": {"sparePart"}, "workorderGuid": {waitTestOrder}}, nil},
		{set("sparePart", "--source-guid", waitTestSource), "POST", setPath, nil, map[string]any{"reason": "sparePart", "sourceGuid": waitTestSource}},
		{set("permit", "--source-guid", waitTestSource), "POST", setPath, nil, map[string]any{"reason": "permit", "sourceGuid": waitTestSource}},
		{set("contractor"), "POST", setPath, nil, map[string]any{"reason": "contractor"}},
		{set("production"), "POST", setPath, nil, map[string]any{"reason": "production"}},
		{set("weather"), "POST", setPath, nil, map[string]any{"reason": "weather"}},
		{set("approval"), "POST", setPath, nil, map[string]any{"reason": "approval"}},
		{set("information", "--question", "Lestu mæli 4"), "POST", setPath, nil, map[string]any{"reason": "information", "question": "Lestu mæli 4"}},
		{set("information", "--question", strings.Repeat("😀", 120)), "POST", setPath, nil, map[string]any{"reason": "information", "question": strings.Repeat("😀", 120)}},
		{[]string{"resolve", waitTestOrder, waitTestGUID}, "POST", setPath + "/" + waitTestGUID + "/resolve", nil, map[string]any{"answer": nil}},
		{[]string{"resolve", waitTestOrder, waitTestGUID, "--answer", "42 bar"}, "POST", setPath + "/" + waitTestGUID + "/resolve", nil, map[string]any{"answer": "42 bar"}},
	} {
		requests, err := runRegisteredDomainCommand(t, "workorder", append([]string{"waiting"}, test.args...)...)
		if err != nil || len(requests) != 1 {
			t.Errorf("%v: %d requests, error %v", test.args, len(requests), err)
			continue
		}
		got := requests[0]
		if got.method != test.method || got.path != test.path || !reflect.DeepEqual(got.body, test.body) ||
			(len(got.query) != 0 || len(test.query) != 0) && !reflect.DeepEqual(got.query, test.query) {
			t.Errorf("%v sent %s %s query=%v body=%v", test.args, got.method, got.path, got.query, got.body)
		}
	}
}

func TestWorkorderWaitingRejectsInvalidInputBeforeRequest(t *testing.T) {
	for _, args := range [][]string{
		{"list", "extra"},
		{"list", "--workorder-guid", "42"},
		{"list", "--workorder-guid", emptyUUIDValue},
		{"list", "--reason", "part"},
		{"list", "--reason", "SparePart"},
		{"list", "--page", "0"},
		{"list", "--page-size", "0"},
		{"list", "--page-size", "101"},
		{"set"}, {"set", "42", "--reason", "weather"},
		{"set", waitTestOrder},
		{"set", waitTestOrder, "--reason", "lunch"},
		{"set", waitTestOrder, "--reason", "weather", "--source-guid", waitTestSource},
		{"set", waitTestOrder, "--reason", "permit", "--source-guid", emptyUUIDValue},
		{"set", waitTestOrder, "--reason", "permit", "--question", "When?"},
		{"set", waitTestOrder, "--reason", "information", "--question", " "},
		{"set", waitTestOrder, "--reason", "information", "--question", "one\ntwo"},
		{"set", waitTestOrder, "--reason", "information", "--question", "<b>Read</b>"},
		{"set", waitTestOrder, "--reason", "information", "--question", strings.Repeat("a", 241)},
		{"set", waitTestOrder, "--reason", "information", "--question", strings.Repeat("😀", 121)},
		{"resolve", waitTestOrder}, {"resolve", waitTestOrder, "7"},
		{"resolve", waitTestOrder, waitTestGUID, "--answer", ""},
		{"resolve", waitTestOrder, waitTestGUID, "--answer", strings.Repeat("a", 241)},
	} {
		requests, err := runRegisteredDomainCommand(t, "workorder", append([]string{"waiting"}, args...)...)
		if err == nil || len(requests) != 0 {
			t.Errorf("%q must be rejected before a request, got %d requests, error %v", args, len(requests), err)
		}
	}
}

// runWaitingResponse runs one waiting action against a fixed response and returns stdout and debug logs.
func runWaitingResponse(t *testing.T, format string, status int, response string, args ...string) (string, string, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin: server.URL, AccessToken: "waiting-session", AuthMethod: "apikey",
		ExpiresAt: time.Now().Add(time.Hour), TenantGUID: "55555555-5555-4555-8555-555555555555",
	}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelDebug)
	apiClient := client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{}, logger)
	command := buildDomainCommand(findDomain("workorder"), func() (*client.APIClient, error) { return apiClient, nil }, logger, &format, &ExportConfig{})
	command.SilenceErrors, command.SilenceUsage = true, true
	command.SetArgs(append([]string{"waiting"}, args...))
	command.SetErr(&bytes.Buffer{})
	debugLog, err := os.CreateTemp(t.TempDir(), "debug")
	if err != nil {
		t.Fatal(err)
	}
	originalStderr := os.Stderr
	os.Stderr = debugLog
	var runErr error
	stdout := captureRegistryStdout(t, func() { runErr = command.Execute() })
	os.Stderr = originalStderr
	_ = debugLog.Close()
	logged, err := os.ReadFile(debugLog.Name())
	if err != nil {
		t.Fatal(err)
	}
	return stdout, string(logged), runErr
}

func TestWorkorderWaitingListShowsLaterQuestionsAndKeepsJSON(t *testing.T) {
	response := `{"items":[` +
		`{"waitGuid":"` + waitTestSource + `","workorderGuid":"` + waitTestOrder + `","workorderName":"Pump","reason":"contractor","resolved":true,"readyToResume":false},` +
		`{"waitGuid":"` + waitTestGUID + `","workorderGuid":"` + waitTestOrder + `","workorderName":"Pump","reason":"information","question":"Read meter 4","resolved":false,"readyToResume":false}` +
		`],"page":1,"pageSize":50,"totalCount":2}`
	table, _, err := runWaitingResponse(t, "table", http.StatusOK, response, "list")
	if err != nil || !strings.Contains(table, "QUESTION") || !strings.Contains(table, "Read meter 4") || !strings.Contains(table, "Showing 2 of 2") {
		t.Errorf("table must show a question below a row without one: %v\n%s", err, table)
	}
	raw, _, err := runWaitingResponse(t, "json", http.StatusOK, response, "list")
	var got, want any
	if err != nil || json.Unmarshal([]byte(raw), &got) != nil || json.Unmarshal([]byte(response), &want) != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("JSON must keep the API shape: %v\n%s", err, raw)
	}
}

func TestWorkorderWaitingReportsServerDenial(t *testing.T) {
	for _, args := range [][]string{
		{"list"},
		{"set", waitTestOrder, "--reason", "permit", "--source-guid", waitTestSource},
		{"resolve", waitTestOrder, waitTestGUID},
	} {
		stdout, _, err := runWaitingResponse(t, "json", http.StatusForbidden, `{}`, args...)
		if err == nil || stdout != "" {
			t.Errorf("%s: a denied request must fail without a result: %v %s", args[0], err, stdout)
		}
	}
}

func TestWorkorderWaitingKeepsTextOutOfDiagnostics(t *testing.T) {
	for _, args := range [][]string{
		{"set", waitTestOrder, "--reason", "information", "--question", "Private remark"},
		{"resolve", waitTestOrder, waitTestGUID, "--answer", "Private remark"},
	} {
		_, diagnostics, err := runWaitingResponse(t, "json", http.StatusOK, `{}`, args...)
		if err != nil || !strings.Contains(diagnostics, "/waiting") {
			t.Fatalf("%s: expected a debug line for the request: %v", args[0], err)
		}
		if strings.Contains(diagnostics, "Private remark") {
			t.Errorf("%s writes the text to diagnostics", args[0])
		}
	}
}
