package registry

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

type recordedRequest struct {
	calls  int
	method string
	path   string
	body   map[string]any
}

// runDomainAction executes one action against a local server and returns what it
// sent, what it printed and the error.
func runDomainAction(t *testing.T, domainName, actionName, format, response, stdin string, export *ExportConfig, args ...string) (recordedRequest, string, error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("UTEAMUP_TENANT_GUID", "52e73fd7-cd7b-45c6-9872-b6be9415203c")
	var got recordedRequest
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.calls++
		got.method, got.path = r.Method, r.URL.RequestURI()
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			if err := json.Unmarshal(raw, &got.body); err != nil {
				t.Error(err)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "test-token", AuthMethod: "oauth", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{}, logger), nil
	}
	command := buildActionCommand(findDomain(domainName), *findDomainAction(t, domainName, actionName), factory, logger, &format, export)
	command.SilenceUsage, command.SilenceErrors = true, true
	command.SetIn(strings.NewReader(stdin))
	command.SetArgs(args)
	var err error
	stdout := captureRegistryStdout(t, func() { err = command.Execute() })
	return got, stdout, err
}

const myDayJobGUID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"

func TestBriefingTodayReadsMyDayAndKeepsTheRolePack(t *testing.T) {
	for action, path := range map[string]string{
		"today":     "/api/dailybriefing/myday",
		"role-pack": "/api/dailybriefing/today",
		"decisions": "/api/dailybriefing/decisions",
	} {
		got, _, err := runDomainAction(t, "briefing", action, "json", `{}`, "", nil)
		if err != nil || got.method != http.MethodGet || got.path != path {
			t.Errorf("%s sent %s %s (%v), want GET %s", action, got.method, got.path, err, path)
		}
	}
}

func TestBriefingAnswerSendsOnlyWhatThePersonGave(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		body map[string]any
	}{
		{"whole day", []string{"--answer", "ok"}, map[string]any{"answer": "ok"}},
		{"one job", []string{"--answer", "cannot", "--workorder", myDayJobGUID, "--note", "No van"},
			map[string]any{"answer": "cannot", "workorderGuid": myDayJobGUID, "note": "No van"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := runDomainAction(t, "briefing", "answer", "json", `{}`, "", nil, tc.args...)
			if err != nil {
				t.Fatal(err)
			}
			if got.method != http.MethodPost || got.path != "/api/dailybriefing/myday/answers" || !reflect.DeepEqual(got.body, tc.body) {
				t.Errorf("sent %s %s %v, want %v", got.method, got.path, got.body, tc.body)
			}
		})
	}
	for _, args := range [][]string{
		{},
		{"--answer", "maybe"},
		{"--answer", "ok", "--workorder", "17"},
		{"--answer", "ok", "--workorder", emptyUUIDValue},
		{"ok", "--answer", "ok"},
	} {
		if got, _, err := runDomainAction(t, "briefing", "answer", "json", `{}`, "", nil, args...); err == nil || got.calls != 0 {
			t.Errorf("%v: err = %v, requests = %d; want refusal before any request", args, err, got.calls)
		}
	}
}

func TestWebhookCreateSendsContractAndMasksTheAddress(t *testing.T) {
	const canary = "T000/B000/address-canary"
	const address = "https://hooks.slack.com/services/" + canary
	for _, format := range []string{"json", "yaml", "table"} {
		exportDir := t.TempDir()
		got, stdout, err := runDomainAction(t, "webhook", "create", format,
			`{"guid":"`+myDayJobGUID+`","name":"Ops","url":"`+address+`","format":"slack"}`, "",
			&ExportConfig{Enabled: true, Dir: exportDir},
			"--name", "Ops", "--url", address, "--events", "alert.critical, approval.requested", "--format", "slack")
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"name": "Ops", "url": address, "format": "slack", "events": []any{"alert.critical", "approval.requested"}}
		if got.method != http.MethodPost || got.path != "/api/webhooks/subscriptions" || !reflect.DeepEqual(got.body, want) {
			t.Errorf("sent %s %s %v, want %v", got.method, got.path, got.body, want)
		}
		if strings.Contains(stdout, canary) || !strings.Contains(stdout, "https://hooks.slack.com/[REDACTED]") || !strings.Contains(stdout, myDayJobGUID) {
			t.Errorf("%s output must keep the record and hide the address: %s", format, stdout)
		}
		files, _ := filepath.Glob(filepath.Join(exportDir, "*"))
		if len(files) != 1 {
			t.Fatalf("exports = %v, want one file", files)
		}
		if exported, _ := os.ReadFile(files[0]); strings.Contains(string(exported), canary) {
			t.Error("the exported file contains the address")
		}
	}
}

func TestWebhookSecretComesFromProtectedInputOnly(t *testing.T) {
	const secret = "signing-secret-canary"
	base := []string{"--name", "ERP", "--url", "https://example.com/hook", "--events", "workorder.created"}

	got, stdout, err := runDomainAction(t, "webhook", "create", "json", `{"url":"https://example.com/hook"}`, secret+"\n", nil, append(base, "--secret-stdin")...)
	if err != nil || got.body["secret"] != secret || strings.Contains(stdout, secret) {
		t.Errorf("stdin secret: err = %v, sent = %v, output = %s", err, got.body["secret"], stdout)
	}
	got, _, err = runDomainAction(t, "webhook", "create", "json", `{}`, "", nil, append(base, "--secret-file", protectedRegistrySecret(t, secret))...)
	if err != nil || got.body["secret"] != secret {
		t.Errorf("file secret: err = %v, sent = %v", err, got.body["secret"])
	}
	got, _, err = runDomainAction(t, "webhook", "create", "json", `{}`, "", nil, append(base, "--secret", secret)...)
	if err == nil || strings.Contains(err.Error(), secret) || got.calls != 0 {
		t.Errorf("argv secret: err = %v, requests = %d; want refusal that does not repeat the secret", err, got.calls)
	}

	format := "json"
	command := buildActionCommand(findDomain("webhook"), *findDomainAction(t, "webhook", "create"), nil, logging.New(logging.LevelError), &format, nil)
	var help bytes.Buffer
	command.SetOut(&help)
	if err := command.Help(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(help.String(), "--secret ") || !strings.Contains(help.String(), "--secret-file") || !strings.Contains(help.String(), "--secret-stdin") {
		t.Errorf("help must offer only the protected inputs:\n%s", help.String())
	}
}

func TestWebhookCreateRefusesNoEvents(t *testing.T) {
	for _, events := range []string{"", " , "} {
		got, _, err := runDomainAction(t, "webhook", "create", "json", `{}`, "", nil,
			"--name", "Ops", "--url", "https://example.com/hook", "--events", events)
		if err == nil || got.calls != 0 {
			t.Errorf("events %q: err = %v, requests = %d; an empty list would subscribe to everything", events, err, got.calls)
		}
	}
}

func TestMaskURLFieldsNeverRepeatsAnUnreadableAddress(t *testing.T) {
	if _, err := maskURLFields(json.RawMessage(`https://x.test/canary`), []string{"url"}); err == nil || strings.Contains(err.Error(), "canary") {
		t.Errorf("err = %v", err)
	}
	got, err := maskURLFields(json.RawMessage(`{"url":"https://user:canary@x.test/a?sig=canary"}`), []string{"url"})
	if err != nil || strings.Contains(string(got), "canary") {
		t.Errorf("masked = %s, err = %v", got, err)
	}
}
