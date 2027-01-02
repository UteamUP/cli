package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

func signInToSensorExportServer(t *testing.T, origin string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: origin, AccessToken: "test-token", ExpiresAt: time.Now().Add(time.Hour),
		TenantGUID: "44444444-4444-4444-8444-444444444444"}); err != nil {
		t.Fatal(err)
	}
}

func TestSensorExportCreateAndRedeem(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&gotBody)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	signInToSensorExportServer(t, server.URL)

	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{}, logging.New(logging.LevelError)), nil
	}

	cmd := newSensorExportCmd(factory)
	cmd.SetArgs([]string{
		"create",
		"--asset-guid", "11111111-1111-1111-1111-111111111111",
		"--attribute-guid", "22222222-2222-2222-2222-222222222222",
		"--recipient-guid", "33333333-3333-3333-3333-333333333333",
		"--from", "2026-12-01T00:00:00Z",
		"--to", "2026-12-02T00:00:00Z",
	})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("sensor-export create failed: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/sensor-exports" {
		t.Fatalf("create = %s %s, want POST /api/sensor-exports", gotMethod, gotPath)
	}
	if gotBody["assetGuid"] != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("unexpected body: %v", gotBody)
	}

	cmd = newSensorExportCmd(factory)
	cmd.SetArgs([]string{"redeem", "/api/sensor-exports/tok_abc123"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("sensor-export redeem failed: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/api/sensor-exports/tok_abc123" {
		t.Fatalf("redeem = %s %s, want GET /api/sensor-exports/tok_abc123", gotMethod, gotPath)
	}
}

func TestSensorExportValidationAndNoTokenLeak(t *testing.T) {
	t.Setenv("UTEAMUP_API_KEY", "test-api-key")
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"forbidden"}`))
	}))
	defer server.Close()

	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{}, logging.New(logging.LevelError)), nil
	}

	for _, bad := range []string{"", "../secret", "tok?a=1", "tok/sub"} {
		if _, err := sanitizeSensorExportToken(bad); err == nil {
			t.Fatalf("expected error for invalid token %q", bad)
		}
	}

	cmd := newSensorExportCmd(factory)
	cmd.SetArgs([]string{"redeem", "secret_token_value"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error on 403")
	}
	if strings.Contains(err.Error(), "secret_token_value") {
		t.Fatalf("error leaked export token: %v", err)
	}
}

func TestSensorExportCreateRejectsInvalidInputBeforeAnyRequest(t *testing.T) {
	factory := func() (*client.APIClient, error) {
		t.Error("client created for invalid input")
		return nil, nil
	}
	valid := map[string]string{
		"asset-guid":     "11111111-1111-1111-1111-111111111111",
		"attribute-guid": "22222222-2222-2222-2222-222222222222",
		"recipient-guid": "33333333-3333-3333-3333-333333333333",
		"from":           "2026-12-01T00:00:00Z",
		"to":             "2026-12-02T00:00:00Z",
	}
	for flag, bad := range map[string]string{
		"asset-guid":     "42",
		"recipient-guid": "00000000-0000-0000-0000-000000000000",
		"from":           "2026-12-01T00:00:00+02:00",
		"to":             "2026-12-01T00:00:00Z",
	} {
		args := []string{"create"}
		for name, value := range valid {
			if name == flag {
				value = bad
			}
			args = append(args, "--"+name, value)
		}
		cmd := newSensorExportCmd(factory)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err == nil {
			t.Errorf("--%s %s: expected an error", flag, bad)
		}
	}
}

func TestSensorExportRedeemReadsTheLinkFromStdin(t *testing.T) {
	var gotPath string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		_, _ = w.Write([]byte(`[]`))
	}))
	defer server.Close()
	signInToSensorExportServer(t, server.URL)

	cmd := newSensorExportCmd(func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{}, logging.New(logging.LevelError)), nil
	})
	cmd.SetIn(strings.NewReader("/api/sensor-exports/tok_stdin\n"))
	cmd.SetArgs([]string{"redeem", "-"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("redeem from stdin failed: %v", err)
	}
	if gotPath != "/api/sensor-exports/tok_stdin" {
		t.Fatalf("path = %s", gotPath)
	}
}
