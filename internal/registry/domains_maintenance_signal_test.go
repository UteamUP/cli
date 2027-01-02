package registry

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	signalTestGUID   = "9f0c2b1e-7a35-4c1d-8e42-6b1f0d3a5c77"
	signalTestTenant = "55555555-5555-4555-8555-555555555555"
	signalTestBase   = "/api/maintenance-signals"
)

type signalRequest struct {
	method, uri, tenant, authorization string
	body                               map[string]any
}

// runSignalCommand returns the requests, everything written to stdout and stderr, and the error.
func runSignalCommand(t *testing.T, status int, reply, format string, export *ExportConfig, domain string, args ...string) ([]signalRequest, string, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	var requests []signalRequest
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen := signalRequest{method: r.Method, uri: r.URL.RequestURI(), tenant: r.Header.Get("X-Tenant-Guid"), authorization: r.Header.Get("Authorization")}
		if data, _ := io.ReadAll(r.Body); len(data) > 0 {
			if err := json.Unmarshal(data, &seen.body); err != nil {
				t.Errorf("request body: %v", err)
			}
		}
		requests = append(requests, seen)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "session", ExpiresAt: time.Now().Add(time.Hour), TenantGUID: signalTestTenant}); err != nil {
		t.Fatal(err)
	}

	stderrFile, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	originalStderr := os.Stderr
	os.Stderr = stderrFile
	defer func() { os.Stderr = originalStderr; _ = stderrFile.Close() }()

	logger := logging.New(logging.LevelDebug)
	api := client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 2}, logger)
	command := buildDomainCommand(findDomain(domain), func() (*client.APIClient, error) { return api, nil }, logger, &format, export)
	command.SilenceErrors, command.SilenceUsage = true, true
	command.SetArgs(args)
	var runErr error
	stdout := captureRegistryStdout(t, func() { runErr = command.Execute() })
	logged, err := os.ReadFile(stderrFile.Name())
	if err != nil {
		t.Fatal(err)
	}
	return requests, stdout + string(logged), runErr
}

func TestMaintenanceSignalRoutes(t *testing.T) {
	for _, test := range []struct {
		domain, method, uri string
		args                []string
	}{
		{"signal-source", "POST", "/sources/" + signalTestGUID + "/test", []string{"test", signalTestGUID}},
		{"signal-source", "POST", "/sources/" + signalTestGUID + "/revoke", []string{"revoke", signalTestGUID}},
		{"energy", "GET", "/energy", []string{"anomalies"}},
		{"energy", "GET", "/energy?meterGuid=" + signalTestGUID + "&proposalGuid=" + signalTestGUID,
			[]string{"anomalies", "--meter-guid", signalTestGUID, "--proposal-guid", signalTestGUID}},
		{"energy", "GET", "/energy/effect/" + signalTestGUID, []string{"effect", signalTestGUID}},
		{"sensor", "GET", "/sensor", []string{"proposals"}},
		{"sensor", "GET", "/sensor?proposalGuid=" + signalTestGUID, []string{"proposals", "--proposal-guid", signalTestGUID}},
	} {
		t.Run(test.domain+" "+strings.Join(test.args, " "), func(t *testing.T) {
			requests, _, err := runSignalCommand(t, http.StatusOK, `{}`, "json", nil, test.domain, test.args...)
			if err != nil || len(requests) != 1 {
				t.Fatalf("requests = %+v, error = %v", requests, err)
			}
			got := requests[0]
			if got.method != test.method || got.uri != signalTestBase+test.uri || len(got.body) != 0 {
				t.Errorf("request = %+v, want %s %s without a body", got, test.method, test.uri)
			}
			if got.tenant != signalTestTenant || got.authorization != "Bearer session" {
				t.Errorf("request left the selected tenant or session: %+v", got)
			}
		})
	}
}

func TestMaintenanceSignalRevokeAcceptsNoContent(t *testing.T) {
	requests, _, err := runSignalCommand(t, http.StatusNoContent, "", "table", nil, "signal-source", "revoke", signalTestGUID)
	if err != nil || len(requests) != 1 {
		t.Fatalf("requests = %+v, error = %v", requests, err)
	}
}

func TestMaintenanceSignalRejectsInvalidInputBeforeRequest(t *testing.T) {
	taken := filepath.Join(t.TempDir(), "taken")
	if err := os.WriteFile(taken, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	free := filepath.Join(t.TempDir(), "token")
	for _, args := range [][]string{
		{"signal-source", "test", "7"},
		{"signal-source", "revoke", emptyUUIDValue},
		{"signal-source", "revoke"},
		{"signal-source", "test", signalTestGUID, "extra"},
		{"signal-source", "create", "--name", "Pump", "--asset-guid", signalTestGUID},
		{"signal-source", "create", "--name", "Pump", "--asset-guid", "7", "--token-file", free},
		{"signal-source", "create", "--name", "Pump", "--asset-guid", signalTestGUID, "--token-file", ""},
		{"signal-source", "create", "--name", "Pump", "--asset-guid", signalTestGUID, "--token-file", taken},
		{"signal-source", "create", "--name", "Pump", "--asset-guid", signalTestGUID, "--token-file", filepath.Join(free, "missing", "token")},
		{"energy", "effect", "latest"},
		{"energy", "anomalies", "--meter-guid", "7"},
		{"sensor", "proposals", "--proposal-guid", "7"},
	} {
		t.Run(strings.Join(args[:2], " "), func(t *testing.T) {
			requests, _, err := runSignalCommand(t, http.StatusOK, `{}`, "json", nil, args[0], args[1:]...)
			if err == nil || len(requests) != 0 {
				t.Errorf("%v sent %d requests, error = %v", args, len(requests), err)
			}
		})
	}
	if kept, _ := os.ReadFile(taken); string(kept) != "keep" {
		t.Error("an existing token file was overwritten")
	}
}

func TestSignalSourceCreateKeepsTokenOutOfOutput(t *testing.T) {
	token := strings.Repeat("AB12", 16)
	reply := `{"sourceGuid":"` + signalTestGUID + `","tenantGuid":"` + signalTestTenant + `","assetGuid":"` + signalTestGUID + `","name":"Pump","token":"` + token + `"}`
	for _, format := range []string{"table", "json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "pump.token")
			exports := t.TempDir()
			requests, printed, err := runSignalCommand(t, http.StatusOK, reply, format, &ExportConfig{Enabled: true, Dir: exports},
				"signal-source", "create", "--name", "Pump", "--asset-guid", signalTestGUID, "--token-file", path)
			if err != nil || len(requests) != 1 {
				t.Fatalf("requests = %+v, error = %v", requests, err)
			}
			got := requests[0]
			if got.method != "POST" || got.uri != signalTestBase+"/sources" || got.tenant != signalTestTenant ||
				len(got.body) != 2 || got.body["name"] != "Pump" || got.body["assetGuid"] != signalTestGUID {
				t.Errorf("request = %+v", got)
			}
			if strings.Contains(printed, token[:16]) {
				t.Error("the token reached the output or the log")
			}
			if !strings.Contains(printed, signalTestGUID) || !strings.Contains(printed, "tokenFile") {
				t.Errorf("output does not identify the source and its token file: %s", printed)
			}
			if saved, err := os.ReadFile(path); err != nil || string(saved) != token {
				t.Errorf("saved token does not match, error = %v", err)
			}
			if info, err := os.Stat(path); runtime.GOOS != "windows" && (err != nil || info.Mode().Perm() != 0600) {
				t.Errorf("token file is not owner-only: %v, %v", info, err)
			}
			assertOnlyFiles(t, exports)
		})
	}
}

func TestSignalSourceCreateReportsMissingToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pump.token")
	for _, reply := range []string{`{"sourceGuid":"` + signalTestGUID + `"}`, `not json`} {
		if _, _, err := runSignalCommand(t, http.StatusOK, reply, "json", nil,
			"signal-source", "create", "--name", "Pump", "--asset-guid", signalTestGUID, "--token-file", path); err == nil {
			t.Errorf("%s was accepted without a token", reply)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Error("a token file was created without a token")
		}
	}
}

func TestSaveResponseSecretFailureNamesTheRecordOnly(t *testing.T) {
	action := *findDomainAction(t, "signal-source", "create")
	_, err := saveResponseSecret(action, filepath.Join(t.TempDir(), "missing", "token"),
		json.RawMessage(`{"sourceGuid":"`+signalTestGUID+`","token":"private-value"}`))
	if err == nil || !strings.Contains(err.Error(), signalTestGUID) || strings.Contains(err.Error(), "private-value") {
		t.Errorf("error = %v, want the source GUID without the token", err)
	}
}

func TestMaintenanceSignalDeniedAccessFailsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pump.token")
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		for _, args := range [][]string{
			{"signal-source", "create", "--name", "Pump", "--asset-guid", signalTestGUID, "--token-file", path},
			{"signal-source", "test", signalTestGUID},
			{"signal-source", "revoke", signalTestGUID},
			{"energy", "anomalies"},
			{"energy", "effect", signalTestGUID},
			{"sensor", "proposals"},
		} {
			requests, _, err := runSignalCommand(t, status, `{}`, "json", nil, args[0], args[1:]...)
			if err == nil || len(requests) != 1 {
				t.Errorf("%v with status %d: requests = %d, error = %v", args[:2], status, len(requests), err)
			}
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("a denied request created a token file")
	}
}

func TestEnergyEffectShowsHiddenHistoryWithoutInventingValues(t *testing.T) {
	reply := `{"proposalGuid":"` + signalTestGUID + `","signal":"energy\u001b[2J","points":[],"state":"completed","effect":"uncertain","before":null,"after":null}`
	_, printed, err := runSignalCommand(t, http.StatusOK, reply, "table", nil, "energy", "effect", signalTestGUID)
	if err != nil || !strings.Contains(printed, "uncertain") || strings.Contains(printed, "\x1b[2J") {
		t.Errorf("output = %q, error = %v", printed, err)
	}
}

func TestMaintenanceSignalsHaveNoDecisionCommand(t *testing.T) {
	want := map[string]string{"signal-source": "create test revoke", "energy": "anomalies effect", "sensor": "proposals"}
	for name, actions := range want {
		var got []string
		for _, action := range findDomain(name).Actions {
			got = append(got, action.Name)
		}
		if strings.Join(got, " ") != actions {
			t.Errorf("%s actions = %v, want %s", name, got, actions)
		}
	}
}
