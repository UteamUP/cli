package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
)

func setupITTestEnv(t *testing.T, baseURL string, authMethod string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)

	uteamupDir := filepath.Join(home, ".uteamup")
	if err := os.MkdirAll(uteamupDir, 0o700); err != nil {
		t.Fatalf("mkdir .uteamup: %v", err)
	}

	cfg := map[string]any{
		"activeProfile": "test",
		"profiles": map[string]any{
			"test": map[string]any{
				"baseUrl":    baseURL,
				"tenantGuid": "11111111-1111-1111-1111-111111111111",
			},
		},
	}
	cfgBytes, _ := json.Marshal(cfg)
	if err := os.WriteFile(filepath.Join(uteamupDir, "config.json"), cfgBytes, 0o600); err != nil {
		t.Fatalf("write config.json: %v", err)
	}

	token := &auth.TokenData{
		APIOrigin:   baseURL,
		AccessToken: "test-token",
		ExpiresAt:   time.Now().Add(time.Hour),
		AuthMethod:  authMethod,
		Profile:     "test",
		TenantGUID:  "11111111-1111-1111-1111-111111111111",
	}
	if err := auth.SaveToken(token); err != nil {
		t.Fatalf("SaveToken: %v", err)
	}

	profileName = "test"
	outputFormat = "json"
}

func TestITCommandListApproveBlock(t *testing.T) {
	agentGUID := "22222222-2222-2222-2222-222222222222"
	cmdGUID := "33333333-3333-3333-3333-333333333333"
	revGUID := "44444444-4444-4444-4444-444444444444"
	sha := strings.Repeat("a", 64)

	var approvedCalled, blockCmdCalled, blockHostCalled bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/itmanagement/agents/"+agentGUID+"/commands":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(ITCommandListResponse{
				AgentGUID: agentGUID,
				Revision:  revGUID,
				CanBlock:  true,
				Commands: []ITCommandItem{
					{
						CommandGUID:    cmdGUID,
						Name:           "restart_spooler",
						Version:        1,
						SHA256:         sha,
						Runtime:        "powershell",
						TimeoutSeconds: 60,
						MaxOutputBytes: 65536,
						Status:         "pending",
						CanApprove:     true,
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/itmanagement/agents/"+agentGUID+"/commands/"+cmdGUID+"/approve":
			approvedCalled = true
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/itmanagement/agents/"+agentGUID+"/commands/"+cmdGUID+"/block":
			blockCmdCalled = true
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/itmanagement/agents/"+agentGUID+"/commands/block":
			blockHostCalled = true
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	origTransport := http.DefaultTransport
	http.DefaultTransport = srv.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = origTransport })

	setupITTestEnv(t, srv.URL, "login")

	itCommandListCmd.SetContext(context.Background())
	itCommandApproveCmd.SetContext(context.Background())
	itCommandBlockCmd.SetContext(context.Background())

	itCmdAgentGUID = agentGUID
	if err := runITCommandList(itCommandListCmd, nil); err != nil {
		t.Fatalf("runITCommandList: %v", err)
	}

	itCmdCommandGUID = cmdGUID
	itCmdRevisionGUID = revGUID
	itCmdSHA256 = sha
	if err := runITCommandApprove(itCommandApproveCmd, nil); err != nil {
		t.Fatalf("runITCommandApprove: %v", err)
	}
	if !approvedCalled {
		t.Fatal("expected approve endpoint to be called")
	}

	if err := runITCommandBlock(itCommandBlockCmd, nil); err != nil {
		t.Fatalf("runITCommandBlock (single): %v", err)
	}
	if !blockCmdCalled {
		t.Fatal("expected single command block endpoint to be called")
	}

	itCmdCommandGUID = ""
	if err := runITCommandBlock(itCommandBlockCmd, nil); err != nil {
		t.Fatalf("runITCommandBlock (host): %v", err)
	}
	if !blockHostCalled {
		t.Fatal("expected host-wide block endpoint to be called")
	}
}

func TestITCommandWriteRejectsAPIKey(t *testing.T) {
	setupITTestEnv(t, "https://example.invalid", "apikey")

	itCmdAgentGUID = "22222222-2222-2222-2222-222222222222"
	itCmdCommandGUID = "33333333-3333-3333-3333-333333333333"
	itCmdRevisionGUID = "44444444-4444-4444-4444-444444444444"
	itCmdSHA256 = strings.Repeat("b", 64)

	err := runITCommandApprove(itCommandApproveCmd, nil)
	if err == nil || !strings.Contains(err.Error(), "human session required") {
		t.Fatalf("expected human session error for approve, got: %v", err)
	}

	err = runITCommandBlock(itCommandBlockCmd, nil)
	if err == nil || !strings.Contains(err.Error(), "human session required") {
		t.Fatalf("expected human session error for block, got: %v", err)
	}
}

func TestITAgentAllowAddLocalOnly(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "allowlist.json")
	itAllowStorePath = storePath
	itAllowName = "check_disk"
	itAllowRuntime = "bash"
	itAllowSHA256 = strings.Repeat("c", 64)
	itAllowPolicySHA256 = strings.Repeat("d", 64)
	itAllowTimeoutSeconds = 30
	itAllowMaxOutputBytes = 4096
	itAllowRegisteredBy = "55555555-5555-5555-5555-555555555555"
	outputFormat = "json"

	if err := runITAgentAllowAdd(itAgentAllowAddCmd, nil); err != nil {
		t.Fatalf("first runITAgentAllowAdd: %v", err)
	}

	// Update same command (case-insensitive) -> version grows to 2, sequence grows to 2.
	itAllowName = "Check_Disk"
	if err := runITAgentAllowAdd(itAgentAllowAddCmd, nil); err != nil {
		t.Fatalf("second runITAgentAllowAdd: %v", err)
	}

	data, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatalf("read allowlist: %v", err)
	}
	var store LocalAllowlistStore
	if err := json.Unmarshal(data, &store); err != nil {
		t.Fatalf("unmarshal allowlist: %v", err)
	}
	if store.Sequence != 2 || len(store.Commands) != 1 || store.Commands[0].Version != 2 {
		t.Fatalf("unexpected store state: %+v", store)
	}

	// Invalid runtime fails closed.
	itAllowRuntime = "ruby"
	if err := runITAgentAllowAdd(itAgentAllowAddCmd, nil); err == nil {
		t.Fatal("expected error for invalid runtime")
	}
}
