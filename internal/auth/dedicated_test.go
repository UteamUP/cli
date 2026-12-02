package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/logging"
)

const (
	vesturbergTenantGUID = "9b9f653b-3529-4b64-9d3d-6ea4960edf2d"
	sharedTenantGUID     = "11111111-1111-4111-8111-111111111111"
	secondDedicatedGUID  = "22222222-2222-4222-8222-222222222222"
)

func TestResolveTenantDedicatedRoute_NoDedicatedURLAndDisabledIgnoresURL(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tenant/my-tenants" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id":1,"guid":"` + sharedTenantGUID + `","name":"Shared Co","isActive":true,"isDedicatedApiEnabled":false,"dedicatedApiUrl":null},
			{"id":2,"guid":"` + secondDedicatedGUID + `","name":"Disabled With Stale URL","isActive":true,"isDedicatedApiEnabled":false,"dedicatedApiUrl":"https://stale.api.uteamup.com"}
		]`))
	}))
	defer server.Close()

	token := &TokenData{APIOrigin: server.URL, AccessToken: "user-token", AuthMethod: "login", ExpiresAt: time.Now().Add(time.Hour)}

	for _, tenantGUID := range []string{sharedTenantGUID, secondDedicatedGUID} {
		route, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, tenantGUID, true)
		if err != nil {
			t.Fatalf("tenant %s unexpected error: %v", tenantGUID, err)
		}
		if route.Enabled || route.BaseURL != "" || route.Origin != "" {
			t.Fatalf("tenant %s resolved to dedicated route %+v, want disabled/shared", tenantGUID, route)
		}
	}
}

func TestResolveTenantDedicatedRoute_ValidReusableForAnyDedicatedTenant(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tenant/my-tenants" {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id":10,"guid":"` + vesturbergTenantGUID + `","name":"Vesturberg 111","isActive":true,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"https://vesturberg.api.uteamup.com/"},
			{"id":11,"guid":"` + secondDedicatedGUID + `","name":"Another Dedicated","isActive":true,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"https://other.api.uteamup.com/api/"}
		]`))
	}))
	defer server.Close()

	token := &TokenData{APIOrigin: server.URL, AccessToken: "user-token", AuthMethod: "login", ExpiresAt: time.Now().Add(time.Hour)}

	route, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, vesturbergTenantGUID, true)
	if err != nil {
		t.Fatalf("vesturberg route error: %v", err)
	}
	if !route.Enabled || route.BaseURL != "https://vesturberg.api.uteamup.com" || route.Origin != "https://vesturberg.api.uteamup.com" {
		t.Fatalf("unexpected vesturberg route: %+v", route)
	}

	route2, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, secondDedicatedGUID, true)
	if err != nil {
		t.Fatalf("second dedicated route error: %v", err)
	}
	if !route2.Enabled || route2.BaseURL != "https://other.api.uteamup.com/api" || route2.Origin != "https://other.api.uteamup.com" {
		t.Fatalf("unexpected second dedicated route: %+v", route2)
	}
}

func TestResolveTenantDedicatedRoute_MalformedURLFailsClosed(t *testing.T) {
	badURLs := []string{
		`""`,
		`null`,
		`"http://vesturberg.api.uteamup.com"`,
		`"https://user:pass@vesturberg.api.uteamup.com"`,
		`"https://vesturberg.api.uteamup.com?foo=bar"`,
		`"https://vesturberg.api.uteamup.com#frag"`,
		`"not-a-url"`,
	}

	for _, rawJSON := range badURLs {
		t.Run(rawJSON, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `[{"id":10,"guid":%q,"name":"Vesturberg 111","isActive":true,"isDedicatedApiEnabled":true,"dedicatedApiUrl":%s}]`, vesturbergTenantGUID, rawJSON)
			}))
			defer server.Close()

			token := &TokenData{APIOrigin: server.URL, AccessToken: "user-token", AuthMethod: "login", ExpiresAt: time.Now().Add(time.Hour)}
			route, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, vesturbergTenantGUID, true)
			var urlErr *DedicatedAPIURLError
			if !errors.As(err, &urlErr) {
				t.Fatalf("raw=%s error = %v, want *DedicatedAPIURLError", rawJSON, err)
			}
			if route == nil || !route.Enabled || route.BaseURL != "" {
				t.Fatalf("raw=%s route = %+v, want Enabled=true with empty BaseURL (fail closed)", rawJSON, route)
			}
		})
	}
}

func TestResolveTenantDedicatedRoute_ProfileFallbackAndIsolation(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tenant/my-tenants":
			w.WriteHeader(http.StatusNotFound)
		case "/api/auth/profile":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"defaultTenantGuid":%q,"dedicatedApiUrl":"https://vesturberg.api.uteamup.com"}`, vesturbergTenantGUID)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	token := &TokenData{
		APIOrigin:   server.URL,
		AccessToken: "user-token",
		AuthMethod:  "saml",
		TenantGUID:  vesturbergTenantGUID,
		ExpiresAt:   time.Now().Add(time.Hour),
	}

	route, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, vesturbergTenantGUID, true)
	if err != nil {
		t.Fatalf("profile fallback failed: %v", err)
	}
	if !route.Enabled || route.BaseURL != "https://vesturberg.api.uteamup.com" {
		t.Fatalf("unexpected profile fallback route: %+v", route)
	}

	// Must NOT apply defaultTenantGuid's dedicated URL to a different requested tenant.
	if _, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, sharedTenantGUID, true); err == nil {
		t.Fatal("profile fallback applied default tenant dedicated URL to a different tenant")
	}
}

func TestResolveTenantDedicatedRoute_APIKeyUsesTenantByGUIDNotMyTenants(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tenant/my-tenants" {
			t.Fatal("API-key session must not query /api/tenant/my-tenants")
		}
		if r.URL.Path != "/api/tenant/"+vesturbergTenantGUID {
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		if r.Header.Get("X-Tenant-Guid") != vesturbergTenantGUID {
			t.Errorf("X-Tenant-Guid = %q, want %q", r.Header.Get("X-Tenant-Guid"), vesturbergTenantGUID)
		}
		if r.Header.Get("Authorization") != "Bearer api-key-jwt" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":10,"guid":%q,"name":"Vesturberg 111","isActive":true,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"https://vesturberg.api.uteamup.com"}`, vesturbergTenantGUID)
	}))
	defer server.Close()

	token := &TokenData{
		APIOrigin:   server.URL,
		AccessToken: "api-key-jwt",
		AuthMethod:  "apikey",
		TenantGUID:  vesturbergTenantGUID,
		ExpiresAt:   time.Now().Add(time.Hour),
	}

	route, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, vesturbergTenantGUID, true)
	if err != nil {
		t.Fatalf("API-key directory lookup failed: %v", err)
	}
	if !route.Enabled || route.BaseURL != "https://vesturberg.api.uteamup.com" {
		t.Fatalf("unexpected route: %+v", route)
	}
}

func TestLoginWithCredentialsCapturesDedicatedRouteFromMyTenants(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/auth/login":
			fmt.Fprintf(w, `{"email":"user@vesturberg.is","accessToken":"jwt-1","refreshToken":"ref-1","tokenExpiry":%q,"defaultTenantId":10}`, time.Now().Add(time.Hour).Format(time.RFC3339))
		case "/api/tenant/my-tenants":
			fmt.Fprintf(w, `[{"id":10,"guid":%q,"name":"Vesturberg 111","isActive":true,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"https://vesturberg.api.uteamup.com"}]`, vesturbergTenantGUID)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	token, err := NewClient(server.URL, true, logging.New(logging.LevelError)).LoginWithCredentials("user@vesturberg.is", "secret")
	if err != nil {
		t.Fatalf("LoginWithCredentials: %v", err)
	}
	if !token.DedicatedResolved || !token.DedicatedAPIEnabled || token.DedicatedAPIURL != "https://vesturberg.api.uteamup.com" || !strings.EqualFold(token.DedicatedTenantGUID, vesturbergTenantGUID) {
		t.Fatalf("login token missing dedicated route: %+v", token)
	}
}

func TestClearCachedDedicatedRouteAndMismatchCleanup(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	if err := SaveToken(&TokenData{
		APIOrigin:           "https://api.uteamup.com",
		Profile:             "production",
		AccessToken:         "token-1",
		AuthMethod:          "login",
		ExpiresAt:           time.Now().Add(time.Hour),
		TenantGUID:          vesturbergTenantGUID,
		DedicatedAPIEnabled: true,
		DedicatedAPIURL:     "https://vesturberg.api.uteamup.com",
		DedicatedTenantGUID: vesturbergTenantGUID,
		DedicatedResolved:   true,
	}); err != nil {
		t.Fatal(err)
	}

	// Matching profile and origin keeps the cached route.
	if err := ClearCachedDedicatedRouteIfMismatched("https://api.uteamup.com", "production"); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadToken()
	if err != nil || !loaded.DedicatedAPIEnabled || loaded.DedicatedAPIURL == "" {
		t.Fatalf("matching binding cleared route unexpectedly: %+v, %v", loaded, err)
	}

	// Switching profile clears cached dedicated route.
	if err := ClearCachedDedicatedRouteIfMismatched("https://api.uteamup.com", "other-profile"); err != nil {
		t.Fatal(err)
	}
	loaded, err = LoadToken()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.DedicatedAPIEnabled || loaded.DedicatedAPIURL != "" || loaded.DedicatedTenantGUID != "" || loaded.DedicatedResolved {
		t.Fatalf("profile mismatch left stale dedicated route: %+v", loaded)
	}
}
