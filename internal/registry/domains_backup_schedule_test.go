package registry

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const backupScheduleGUID = "5b2c3d4e-0000-4000-8000-000000000052"

type backupScheduleRequest struct {
	method string
	path   string
	query  string
	body   map[string]any
}

func runBackupScheduleAction(t *testing.T, actionName string, cliArgs ...string) (*backupScheduleRequest, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	var received *backupScheduleRequest
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured := &backupScheduleRequest{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery}
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			_ = json.Unmarshal(raw, &captured.body)
		}
		received = captured
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"backupScheduleGuid":"` + backupScheduleGUID + `"}`))
	}))
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "backup-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	domain := findDomain("backup-schedule")
	if domain == nil {
		t.Fatal("backup-schedule domain missing")
	}
	var action *Action
	for i := range domain.Actions {
		if domain.Actions[i].Name == actionName {
			action = &domain.Actions[i]
		}
	}
	if action == nil {
		t.Fatalf("backup-schedule %s missing", actionName)
	}
	logger := logging.New(logging.LevelError)
	format := "json"
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logger), nil
	}
	command := buildActionCommand(domain, *action, factory, logger, &format, nil)
	command.SilenceErrors = true
	command.SilenceUsage = true
	command.SetArgs(cliArgs)
	return received, command.Execute()
}

func writeBackupScheduleFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "schedule.json")
	body := `{"scheduleType":"Daily","cronExpression":"0 2 * * *","timezone":"UTC","retentionDays":30,` +
		`"retentionTierPolicy":{"dailyDays":30,"weeklyDays":90,"monthlyDays":365,"hotDays":30,"coldDays":2555,"coldAccessTier":"Archive"},` +
		`"externalStorageDestinationGuid":"6c3d4e5f-0000-4000-8000-000000000063"}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBackupScheduleActionsMirrorTheControllerAndMcpTools(t *testing.T) {
	domain := findDomain("backup-schedule")
	if domain == nil {
		t.Fatal("backup-schedule domain missing")
	}
	if domain.APIPath != "/api/backup/schedule" {
		t.Fatalf("APIPath = %s", domain.APIPath)
	}
	expected := map[string]string{
		"list":               "UteamupBackupScheduleList",
		"get":                "UteamupBackupScheduleGet",
		"lifecycle-estimate": "UteamupBackupScheduleLifecycleEstimate",
		"create":             "UteamupBackupScheduleCreate",
		"update":             "UteamupBackupScheduleUpdate",
	}
	for _, action := range domain.Actions {
		if action.ToolName != expected[action.Name] {
			t.Errorf("%s maps to %q", action.Name, action.ToolName)
		}
		for _, arg := range action.Args {
			if arg.Name != "backupScheduleGuid" || arg.Type != "non-empty-uuid" {
				t.Errorf("%s exposes non-GUID argument %s", action.Name, arg.Name)
			}
		}
		for _, flag := range action.Flags {
			name := strings.ToLower(flag.Name)
			if strings.Contains(name, "tenant") || strings.HasSuffix(name, "id") {
				t.Errorf("%s exposes identity override --%s", action.Name, flag.Name)
			}
		}
		delete(expected, action.Name)
	}
	if len(expected) != 0 {
		t.Fatalf("missing actions: %v", expected)
	}
}

func TestBackupScheduleReadsUseGuidRoutes(t *testing.T) {
	for action, path := range map[string]string{
		"get":                "/api/backup/schedule/" + backupScheduleGUID,
		"lifecycle-estimate": "/api/backup/schedule/" + backupScheduleGUID + "/lifecycle-estimate",
	} {
		request, err := runBackupScheduleAction(t, action, backupScheduleGUID)
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		if request.method != http.MethodGet || request.path != path || request.query != "" {
			t.Fatalf("%s sent %s %s?%s", action, request.method, request.path, request.query)
		}
	}
	request, err := runBackupScheduleAction(t, "list")
	if err != nil {
		t.Fatal(err)
	}
	if request.method != http.MethodGet || request.path != "/api/backup/schedule" {
		t.Fatalf("list sent %s %s", request.method, request.path)
	}
}

func TestBackupScheduleRefusesEmptyMalformedOrExtraGuidsBeforeSending(t *testing.T) {
	for _, action := range []string{"get", "lifecycle-estimate"} {
		for _, args := range [][]string{
			{"00000000-0000-0000-0000-000000000000"},
			{"../../admin"},
			{backupScheduleGUID, "extra"},
		} {
			request, err := runBackupScheduleAction(t, action, args...)
			if err == nil || request != nil {
				t.Fatalf("%s %v must be refused before sending; err=%v", action, args, err)
			}
		}
	}
}

func TestBackupScheduleCreateSendsTheHotColdPolicyAndDestinationGuid(t *testing.T) {
	request, err := runBackupScheduleAction(t, "create", "--file", writeBackupScheduleFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if request.method != http.MethodPost || request.path != "/api/backup/schedule" {
		t.Fatalf("create sent %s %s", request.method, request.path)
	}
	policy, _ := request.body["retentionTierPolicy"].(map[string]any)
	if policy["hotDays"] != float64(30) || policy["coldDays"] != float64(2555) || policy["coldAccessTier"] != "Archive" {
		t.Fatalf("hot/cold policy not sent: %v", request.body)
	}
	if request.body["externalStorageDestinationGuid"] != "6c3d4e5f-0000-4000-8000-000000000063" {
		t.Fatalf("destination GUID not sent: %v", request.body)
	}
}

func TestBackupScheduleUpdatePutsTheFileToTheGuidRoute(t *testing.T) {
	request, err := runBackupScheduleAction(t, "update", backupScheduleGUID, "--file", writeBackupScheduleFile(t))
	if err != nil {
		t.Fatal(err)
	}
	if request.method != http.MethodPut || request.path != "/api/backup/schedule/"+backupScheduleGUID {
		t.Fatalf("update sent %s %s", request.method, request.path)
	}
	if _, leaked := request.body["backupScheduleGuid"]; leaked {
		t.Fatalf("route GUID must not be duplicated into the body: %v", request.body)
	}
	if policy, _ := request.body["retentionTierPolicy"].(map[string]any); policy["coldAccessTier"] != "Archive" {
		t.Fatalf("hot/cold policy not sent: %v", request.body)
	}
}

func TestBackupScheduleWritesRequireTheSettingsFile(t *testing.T) {
	if request, err := runBackupScheduleAction(t, "create"); err == nil || request != nil {
		t.Fatalf("create without --file must fail before sending; err=%v", err)
	}
	if request, err := runBackupScheduleAction(t, "update", backupScheduleGUID); err == nil || request != nil {
		t.Fatalf("update without --file must fail before sending; err=%v", err)
	}
}
