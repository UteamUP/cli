package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/config"
)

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
