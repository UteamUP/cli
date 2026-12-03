package cmd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/config"
	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/registry"
)

func makeCmdTestJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal jwt claims: %v", err)
	}
	payload := base64.RawURLEncoding.EncodeToString(payloadBytes)
	return header + "." + payload + ".signature"
}

const (
	cmdVesturbergGUID = "9b9f653b-3529-4b64-9d3d-6ea4960edf2d"
	cmdSharedGUID     = "11111111-1111-4111-8111-111111111111"
)

func TestTenantSelectUpdatesAndClearsDedicatedOrigin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("UTEAMUP_API_BASE_URL", "")
	t.Setenv("UTEAMUP_TENANT_GUID", "")

	prevInsecure, prevProfile := insecure, profileName
	insecure, profileName = true, ""
	t.Cleanup(func() { insecure, profileName = prevInsecure, prevProfile })

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tenant/my-tenants" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]auth.TenantInfo{
			{ID: 10, GUID: cmdVesturbergGUID, Name: "Vesturberg 111", IsActive: true, IsDedicatedAPIEnabled: true, DedicatedAPIURL: "https://vesturberg.api.uteamup.com"},
			{ID: 11, GUID: cmdSharedGUID, Name: "Shared Co", IsActive: true, IsDedicatedAPIEnabled: false},
		})
	}))
	defer server.Close()

	cfg := config.DefaultConfig()
	p := cfg.Profiles[cfg.ActiveProfile]
	p.BaseURL = server.URL
	cfg.Profiles[cfg.ActiveProfile] = p
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:   server.URL,
		Profile:     cfg.ActiveProfile,
		AccessToken: "user-token",
		AuthMethod:  "login",
		Email:       "user@uteamup.com",
		ExpiresAt:   time.Now().Add(time.Hour),
		TenantGUID:  cmdSharedGUID,
	}); err != nil {
		t.Fatal(err)
	}

	runSelect := func(input string) {
		t.Helper()
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.WriteString(input)
		_ = w.Close()
		oldStdin := os.Stdin
		os.Stdin = r
		defer func() {
			os.Stdin = oldStdin
			_ = r.Close()
		}()
		if err := tenantSelectCmd.RunE(tenantSelectCmd, nil); err != nil {
			t.Fatalf("tenantSelectCmd(%q): %v", strings.TrimSpace(input), err)
		}
	}

	// Select dedicated tenant #1 (Vesturberg 111).
	runSelect("1\n")
	tok, err := auth.LoadToken()
	if err != nil {
		t.Fatal(err)
	}
	if !tok.DedicatedAPIEnabled || tok.DedicatedAPIURL != "https://vesturberg.api.uteamup.com" || tok.DedicatedTenantGUID != cmdVesturbergGUID || !tok.DedicatedResolved {
		t.Fatalf("token after selecting dedicated tenant = %+v", tok)
	}

	// Switch to shared tenant #2 (Shared Co) -> dedicated origin must be cleared.
	runSelect("2\n")
	tok, err = auth.LoadToken()
	if err != nil {
		t.Fatal(err)
	}
	if tok.DedicatedAPIEnabled || tok.DedicatedAPIURL != "" || tok.DedicatedTenantGUID != cmdSharedGUID || !tok.DedicatedResolved {
		t.Fatalf("token after switching to shared tenant = %+v", tok)
	}
}

func TestLogoutRevokesAtSharedOriginAndClearsDedicatedState(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	prevInsecure := insecure
	insecure = true
	t.Cleanup(func() { insecure = prevInsecure })

	dedicatedHits := 0
	dedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dedicatedHits++
		t.Errorf("logout must not hit dedicated origin (%s)", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer dedicated.Close()

	sharedLogoutHits := 0
	shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/api/auth/logout" {
			sharedLogoutHits++
			w.WriteHeader(http.StatusNoContent)
			return
		}
		t.Errorf("unexpected shared request %s %s", r.Method, r.URL.Path)
	}))
	defer shared.Close()

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:           shared.URL,
		Profile:             "production",
		AccessToken:         "user-token",
		AuthMethod:          "login",
		ExpiresAt:           time.Now().Add(time.Hour),
		TenantGUID:          cmdVesturbergGUID,
		DedicatedAPIEnabled: true,
		DedicatedAPIURL:     dedicated.URL,
		DedicatedTenantGUID: cmdVesturbergGUID,
		DedicatedResolved:   true,
	}); err != nil {
		t.Fatal(err)
	}

	logoutCmd.SetContext(context.Background())
	if err := logoutCmd.RunE(logoutCmd, nil); err != nil {
		t.Fatalf("logoutCmd: %v", err)
	}
	if sharedLogoutHits != 1 || dedicatedHits != 0 {
		t.Fatalf("sharedLogoutHits=%d dedicatedHits=%d, want 1 and 0", sharedLogoutHits, dedicatedHits)
	}
	tok, err := auth.LoadToken()
	if err != nil || tok != nil {
		t.Fatalf("token after logout = (%+v, %v), want (nil, nil)", tok, err)
	}
}

func TestEnsureDedicatedRouteResolvedBootstrapsLegacyTokenAndFailsClosedOnMalformedURL(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("UTEAMUP_API_BASE_URL", "")
	t.Setenv("UTEAMUP_TENANT_GUID", "")

	prevInsecure, prevProfile := insecure, profileName
	insecure, profileName = true, ""
	t.Cleanup(func() { insecure, profileName = prevInsecure, prevProfile })

	dedicatedURL := "https://vesturberg.api.uteamup.com"
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tenant/my-tenants" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]auth.TenantInfo{
			{ID: 10, GUID: cmdVesturbergGUID, Name: "Vesturberg 111", IsActive: true, IsDedicatedAPIEnabled: true, DedicatedAPIURL: dedicatedURL},
		})
	}))
	defer server.Close()

	cfg := config.DefaultConfig()
	p := cfg.Profiles[cfg.ActiveProfile]
	p.BaseURL = server.URL
	cfg.Profiles[cfg.ActiveProfile] = p
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}

	// Legacy token (DedicatedResolved == false) resolves valid dedicated route and persists it.
	legacy := &auth.TokenData{
		APIOrigin:   server.URL,
		Profile:     cfg.ActiveProfile,
		AccessToken: "legacy-jwt",
		AuthMethod:  "login",
		ExpiresAt:   time.Now().Add(time.Hour),
		TenantGUID:  cmdVesturbergGUID,
	}
	if err := auth.SaveToken(legacy); err != nil {
		t.Fatal(err)
	}
	if err := ensureDedicatedRouteResolved(context.Background(), legacy); err != nil {
		t.Fatalf("ensureDedicatedRouteResolved valid: %v", err)
	}
	saved, err := auth.LoadToken()
	if err != nil || !saved.DedicatedResolved || !saved.DedicatedAPIEnabled || saved.DedicatedAPIURL != "https://vesturberg.api.uteamup.com" {
		t.Fatalf("saved legacy token = %+v, err=%v", saved, err)
	}

	// Malformed URL in directory fails closed and records enabled+empty URL.
	dedicatedURL = "http://insecure.vesturberg.api.uteamup.com"
	malformed := &auth.TokenData{
		APIOrigin:   server.URL,
		Profile:     cfg.ActiveProfile,
		AccessToken: "legacy-jwt",
		AuthMethod:  "login",
		ExpiresAt:   time.Now().Add(time.Hour),
		TenantGUID:  cmdVesturbergGUID,
	}
	if err := auth.SaveToken(malformed); err != nil {
		t.Fatal(err)
	}
	err = ensureDedicatedRouteResolved(context.Background(), malformed)
	var urlErr *auth.DedicatedAPIURLError
	if !errors.As(err, &urlErr) {
		t.Fatalf("malformed error = %v, want *auth.DedicatedAPIURLError", err)
	}
	saved, loadErr := auth.LoadToken()
	if loadErr != nil || !saved.DedicatedAPIEnabled || saved.DedicatedAPIURL != "" {
		t.Fatalf("malformed saved token = %+v, err=%v; want fail-closed state", saved, loadErr)
	}
}

func TestConfigProfileSwitchClearsMismatchedDedicatedRoute(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("UTEAMUP_API_BASE_URL", "")
	t.Setenv("UTEAMUP_TENANT_GUID", "")

	cfg := config.DefaultConfig()
	cfg.AddProfile("other", config.Profile{
		Name:           "Other",
		BaseURL:        "https://api.uteamup.com",
		LogLevel:       "INFO",
		RequestTimeout: 30000,
		MaxRetries:     3,
	})
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:           "https://api.uteamup.com",
		Profile:             "production",
		AccessToken:         "prod-jwt",
		AuthMethod:          "login",
		ExpiresAt:           time.Now().Add(time.Hour),
		TenantGUID:          cmdVesturbergGUID,
		DedicatedAPIEnabled: true,
		DedicatedAPIURL:     "https://vesturberg.api.uteamup.com",
		DedicatedTenantGUID: cmdVesturbergGUID,
		DedicatedResolved:   true,
	}); err != nil {
		t.Fatal(err)
	}

	if err := configProfileCmd.RunE(configProfileCmd, []string{"other"}); err != nil {
		t.Fatalf("configProfileCmd: %v", err)
	}
	saved, err := auth.LoadToken()
	if err != nil {
		t.Fatal(err)
	}
	if saved.DedicatedAPIEnabled || saved.DedicatedAPIURL != "" || saved.DedicatedResolved {
		t.Fatalf("switching profile left stale dedicated route: %+v", saved)
	}
}

func TestEnsureDedicatedRouteResolvedUsesUTE2973ContractForAPIKeyPrincipals(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("UTEAMUP_API_BASE_URL", "")
	t.Setenv("UTEAMUP_TENANT_GUID", "")

	prevInsecure, prevProfile := insecure, profileName
	insecure, profileName = true, ""
	t.Cleanup(func() { insecure, profileName = prevInsecure, prevProfile })

	restDirHits := 0
	mcpReadOnlyDirHits := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/tenant/api-directory":
			if r.Header.Get("X-Tenant-Guid") != "" {
				t.Errorf("unexpected X-Tenant-Guid header on /api/tenant/api-directory: %q", r.Header.Get("X-Tenant-Guid"))
			}
			restDirHits++
			fmt.Fprintf(w, `{"tenantGuid":%q,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"https://vesturberg.api.uteamup.com"}`, cmdVesturbergGUID)
		case "/mcp/read-only":
			mcpReadOnlyDirHits++
			dirJSON := fmt.Sprintf(`{"tenantGuid":%q,"isDedicatedApiEnabled":false,"dedicatedApiUrl":null}`, cmdSharedGUID)
			respBytes, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0",
				"id":      1,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": dirJSON}},
					"isError": false,
				},
			})
			_, _ = w.Write(respBytes)
		default:
			t.Fatalf("unexpected path %s (must use UTE-2973 contract, never profile/my-tenants/rich tenant DTO)", r.URL.Path)
		}
	}))
	defer server.Close()

	cfg := config.DefaultConfig()
	p := cfg.Profiles[cfg.ActiveProfile]
	p.BaseURL = server.URL
	cfg.Profiles[cfg.ActiveProfile] = p
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}

	// 1. Local tenant API-key JWT without cached TenantGUID resolves and binds TenantGUID from /api/tenant/api-directory.
	restKeyToken := &auth.TokenData{
		APIOrigin: server.URL,
		Profile:   cfg.ActiveProfile,
		AccessToken: makeCmdTestJWT(t, map[string]any{
			"sub":        "apikey-" + cmdVesturbergGUID,
			"TenantGuid": cmdVesturbergGUID,
			"ApiKeyGuid": "33333333-3333-4333-8333-333333333333",
			"AuthType":   "ApiKey",
			"aud":        server.URL + "/api",
			"exp":        time.Now().Add(time.Hour).Unix(),
		}),
		AuthMethod: "apikey",
		ExpiresAt:  time.Now().Add(time.Hour),
	}
	if err := auth.SaveToken(restKeyToken); err != nil {
		t.Fatal(err)
	}
	if err := ensureDedicatedRouteResolved(context.Background(), restKeyToken); err != nil {
		t.Fatalf("ensureDedicatedRouteResolved REST API key: %v", err)
	}
	saved, err := auth.LoadToken()
	if err != nil || !saved.DedicatedResolved || !saved.DedicatedAPIEnabled || saved.DedicatedAPIURL != "https://vesturberg.api.uteamup.com" || saved.TenantGUID != cmdVesturbergGUID {
		t.Fatalf("saved REST API key token = %+v, err=%v", saved, err)
	}

	// 2. Resource-bound /mcp/read-only JWT resolves via MCP tool uteamup_tenant_api_directory_get (never REST).
	mcpReadOnlyToken := &auth.TokenData{
		APIOrigin: server.URL,
		Profile:   cfg.ActiveProfile,
		AccessToken: makeCmdTestJWT(t, map[string]any{
			"sub":        "apikey-mcp-ro",
			"TenantGuid": cmdSharedGUID,
			"aud":        server.URL + "/mcp/read-only",
			"exp":        time.Now().Add(time.Hour).Unix(),
		}),
		AuthMethod: "apikey",
		TenantGUID: cmdSharedGUID,
		ExpiresAt:  time.Now().Add(time.Hour),
	}
	if err := auth.SaveToken(mcpReadOnlyToken); err != nil {
		t.Fatal(err)
	}
	if err := ensureDedicatedRouteResolved(context.Background(), mcpReadOnlyToken); err != nil {
		t.Fatalf("ensureDedicatedRouteResolved MCP read-only key: %v", err)
	}
	saved, err = auth.LoadToken()
	if err != nil || !saved.DedicatedResolved || saved.DedicatedAPIEnabled || saved.DedicatedAPIURL != "" {
		t.Fatalf("saved MCP read-only token = %+v, err=%v", saved, err)
	}
	if restDirHits != 1 || mcpReadOnlyDirHits != 1 {
		t.Fatalf("restDirHits=%d mcpReadOnlyDirHits=%d, want 1 and 1", restDirHits, mcpReadOnlyDirHits)
	}
}

func TestPlatformAPIKeyRoutesDataWithoutTenantDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("UTEAMUP_API_BASE_URL", "")
	t.Setenv("UTEAMUP_TENANT_GUID", "")

	prevInsecure, prevProfile := insecure, profileName
	insecure, profileName = true, ""
	t.Cleanup(func() { insecure, profileName = prevInsecure, prevProfile })

	const credentialGUID = "33333333-3333-4333-8333-333333333333"
	jwt := makeCmdTestJWT(t, map[string]any{
		"sub":        "apikey-" + credentialGUID,
		"ApiKeyGuid": credentialGUID,
		"TenantGuid": cmdSharedGUID,
		"AuthType":   "ApiKey",
	})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/bugsandfeatures" {
			t.Errorf("unexpected bootstrap request: %s", r.URL.Path)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+jwt || r.Header.Get("X-Tenant-Guid") != cmdSharedGUID {
			t.Error("data request missing the platform token or its default tenant")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer server.Close()

	cfg := config.DefaultConfig()
	profile := cfg.Profiles[cfg.ActiveProfile]
	profile.BaseURL = server.URL
	cfg.Profiles[cfg.ActiveProfile] = profile
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	token := &auth.TokenData{
		APIOrigin:   server.URL,
		Profile:     cfg.ActiveProfile,
		AccessToken: jwt,
		AuthMethod:  "apikey",
		ExpiresAt:   time.Now().Add(time.Hour),
	}
	if err := auth.SaveToken(token); err != nil {
		t.Fatal(err)
	}
	if err := ensureDedicatedRouteResolved(context.Background(), token); err != nil {
		t.Fatalf("platform key preflight: %v", err)
	}
	saved, err := auth.LoadToken()
	if err != nil || saved == nil || !saved.DedicatedResolved || saved.DedicatedAPIEnabled || saved.TenantGUID != cmdSharedGUID {
		t.Fatal("platform session did not save a shared route for its default tenant")
	}

	// Data requests also ignore previously cached dedicated destinations.
	dedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("platform token was sent to a dedicated origin")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer dedicated.Close()
	if err := saved.ApplyDedicatedRoute(cmdSharedGUID, true, dedicated.URL); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveToken(saved); err != nil {
		t.Fatal(err)
	}
	apiClient, err := newDomainAPIClient(logging.New(logging.LevelError), &registry.ExportConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := apiClient.CallREST(context.Background(), http.MethodGet, "/api/bugsandfeatures", nil, nil, "list"); err != nil {
		t.Fatalf("calling data endpoint on the shared origin: %v", err)
	}
}
