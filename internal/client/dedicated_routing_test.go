package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/logging"
)

func makeClientTestJWT(t *testing.T, claims map[string]any) string {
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
	testVesturbergGUID = "9b9f653b-3529-4b64-9d3d-6ea4960edf2d"
	testSharedGUID     = "11111111-1111-4111-8111-111111111111"
	testSecondDedGUID  = "22222222-2222-4222-8222-222222222222"
)

func setupIsolatedHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func TestDedicatedRouting_NoDedicatedURLUsesSharedOrigin(t *testing.T) {
	setupIsolatedHome(t)

	var sharedPaths []string
	shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sharedPaths = append(sharedPaths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/tenant/api-directory":
			if r.Header.Get("X-Tenant-Guid") != "" || r.Header.Get("X-Tenant-ID") != "" {
				t.Errorf("unexpected tenant headers on /api/tenant/api-directory: guid=%q id=%q", r.Header.Get("X-Tenant-Guid"), r.Header.Get("X-Tenant-ID"))
			}
			fmt.Fprintf(w, `{"tenantGuid":%q,"isDedicatedApiEnabled":false,"dedicatedApiUrl":null}`, testSharedGUID)
		case "/mcp":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"ok":true}}`))
		default:
			_, _ = w.Write([]byte(`{"items":["shared-asset"]}`))
		}
	}))
	defer shared.Close()

	apiKeyJWT := makeClientTestJWT(t, map[string]any{
		"sub":        "apikey-shared-1",
		"TenantGuid": testSharedGUID,
		"aud":        shared.URL + "/api",
		"exp":        time.Now().Add(time.Hour).Unix(),
	})

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:   shared.URL,
		Profile:     "production",
		AccessToken: apiKeyJWT,
		AuthMethod:  "apikey",
		ExpiresAt:   time.Now().Add(time.Hour),
		TenantGUID:  testSharedGUID,
	}); err != nil {
		t.Fatal(err)
	}

	c := NewAPIClient(shared.URL, 2*time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
		WithProfile("production").
		WithDirectoryDiscovery(true)

	if _, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list"); err != nil {
		t.Fatalf("CallREST: %v", err)
	}
	if _, err := c.CallTool(context.Background(), "UteamupAssetList", map[string]any{}); err != nil {
		t.Fatalf("CallTool: %v", err)
	}

	if len(sharedPaths) != 3 || sharedPaths[0] != "/api/tenant/api-directory" || sharedPaths[1] != "/api/asset" || sharedPaths[2] != "/mcp" {
		t.Fatalf("shared paths = %v, want /api/tenant/api-directory + /api/asset + /mcp", sharedPaths)
	}
}

func TestDedicatedRouting_ValidDedicatedOriginRoutesRESTAndMCPDirectly(t *testing.T) {
	setupIsolatedHome(t)

	var (
		mu             sync.Mutex
		dedicatedReqs  []string
		sharedDataHits int
		apiKeyJWT      string
	)

	dedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		dedicatedReqs = append(dedicatedReqs, r.Method+" "+r.URL.Path)
		mu.Unlock()

		if r.Header.Get("Authorization") != "Bearer "+apiKeyJWT {
			t.Errorf("dedicated Authorization = %q, want Bearer %s", r.Header.Get("Authorization"), apiKeyJWT)
		}
		if r.Header.Get("X-Tenant-Guid") != testVesturbergGUID {
			t.Errorf("dedicated X-Tenant-Guid = %q, want %q", r.Header.Get("X-Tenant-Guid"), testVesturbergGUID)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/asset":
			if r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
				t.Errorf("missing CSRF header on dedicated REST request")
			}
			_, _ = w.Write([]byte(`{"items":["vesturberg-boiler"]}`))
		case "/api/reports/export":
			_, _ = w.Write([]byte("csv-body"))
		case "/mcp":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"source":"dedicated"}}`))
		default:
			t.Errorf("unexpected dedicated path %q (check /api deduplication)", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer dedicated.Close()

	// Minimal UTE-2973 API-key directory returns dedicatedApiUrl with trailing "/api/"
	// to prove API path is appended once and no rich tenant DTO is required.
	shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/tenant/api-directory":
			if r.Header.Get("X-Tenant-Guid") != "" || r.Header.Get("X-Tenant-ID") != "" {
				t.Errorf("unexpected tenant headers on /api/tenant/api-directory: guid=%q id=%q", r.Header.Get("X-Tenant-Guid"), r.Header.Get("X-Tenant-ID"))
			}
			fmt.Fprintf(w, `{"tenantGuid":%q,"isDedicatedApiEnabled":true,"dedicatedApiUrl":%q}`, testVesturbergGUID, dedicated.URL+"/api/")
		default:
			mu.Lock()
			sharedDataHits++
			mu.Unlock()
			t.Errorf("data call %s %s leaked to shared API", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer shared.Close()

	apiKeyJWT = makeClientTestJWT(t, map[string]any{
		"sub":        "apikey-vesturberg-1",
		"TenantGuid": testVesturbergGUID,
		"aud":        shared.URL + "/api",
		"exp":        time.Now().Add(time.Hour).Unix(),
	})

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:   shared.URL,
		Profile:     "production",
		AccessToken: apiKeyJWT,
		AuthMethod:  "apikey",
		ExpiresAt:   time.Now().Add(time.Hour),
		TenantGUID:  testVesturbergGUID,
	}); err != nil {
		t.Fatal(err)
	}

	c := NewAPIClient(shared.URL, 2*time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
		WithProfile("production").
		WithDirectoryDiscovery(true)

	raw, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list")
	if err != nil {
		t.Fatalf("CallREST: %v", err)
	}
	if !strings.Contains(string(raw), "vesturberg-boiler") {
		t.Fatalf("unexpected REST body: %s", string(raw))
	}

	mcpRaw, err := c.CallTool(context.Background(), "UteamupAssetList", map[string]any{})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !strings.Contains(string(mcpRaw), "dedicated") {
		t.Fatalf("unexpected MCP body: %s", string(mcpRaw))
	}

	downloadOut := filepath.Join(t.TempDir(), "export.csv")
	if _, err := c.CallRESTDownload(context.Background(), http.MethodGet, "/api/reports/export", downloadOut, nil, nil, "export"); err != nil {
		t.Fatalf("CallRESTDownload: %v", err)
	}
	data, err := os.ReadFile(downloadOut)
	if err != nil || string(data) != "csv-body" {
		t.Fatalf("downloaded file = %q, err=%v", string(data), err)
	}

	// Shared authority path (/api/tenant/api-directory) must remain on shared origin.
	if _, err := c.CallREST(context.Background(), http.MethodGet, "/api/tenant/api-directory", nil, nil, "get"); err != nil {
		t.Fatalf("shared authority CallREST(/api/tenant/api-directory): %v", err)
	}

	if sharedDataHits != 0 {
		t.Fatalf("shared API received %d data requests, want 0", sharedDataHits)
	}
	wantDedicated := []string{"GET /api/asset", "POST /mcp", "GET /api/reports/export"}
	if len(dedicatedReqs) != len(wantDedicated) {
		t.Fatalf("dedicated requests = %v, want %v", dedicatedReqs, wantDedicated)
	}
	for i := range wantDedicated {
		if dedicatedReqs[i] != wantDedicated[i] {
			t.Errorf("dedicated req[%d] = %q, want %q", i, dedicatedReqs[i], wantDedicated[i])
		}
	}
}

func TestDedicatedRouting_MalformedURLFailsClosedWithoutSharedFallback(t *testing.T) {
	setupIsolatedHome(t)

	sharedDataHits := 0
	shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tenant/my-tenants" {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `[{"id":10,"guid":%q,"name":"Vesturberg 111","isActive":true,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"https://user:secret@vesturberg.api.uteamup.com"}]`, testVesturbergGUID)
			return
		}
		sharedDataHits++
		t.Errorf("data call %s leaked to shared API when dedicated URL was malformed", r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	defer shared.Close()

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:   shared.URL,
		Profile:     "production",
		AccessToken: "user-jwt",
		AuthMethod:  "login",
		ExpiresAt:   time.Now().Add(time.Hour),
		TenantGUID:  testVesturbergGUID,
	}); err != nil {
		t.Fatal(err)
	}

	c := NewAPIClient(shared.URL, 2*time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
		WithProfile("production").
		WithDirectoryDiscovery(true)

	_, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list")
	var urlErr *auth.DedicatedAPIURLError
	if !errors.As(err, &urlErr) {
		t.Fatalf("error = %v, want *auth.DedicatedAPIURLError", err)
	}
	if sharedDataHits != 0 {
		t.Fatalf("shared API received %d data requests, want 0", sharedDataHits)
	}
}

func TestDedicatedRouting_UnavailableEndpointWhileEnabledRefreshesDirectoryAndNeverFallsBack(t *testing.T) {
	setupIsolatedHome(t)

	// Start a dedicated server and close it immediately so dialing fails.
	deadDedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := deadDedicated.URL
	deadDedicated.Close()

	directoryRefreshes := 0
	sharedDataHits := 0
	shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tenant/my-tenants" {
			directoryRefreshes++
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `[{"id":10,"guid":%q,"name":"Vesturberg 111","isActive":true,"isDedicatedApiEnabled":true,"dedicatedApiUrl":%q}]`, testVesturbergGUID, deadURL)
			return
		}
		sharedDataHits++
		t.Errorf("data call %s fell back to shared API while directory still declared dedicated enabled", r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	defer shared.Close()

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:           shared.URL,
		Profile:             "production",
		AccessToken:         "user-jwt",
		AuthMethod:          "login",
		ExpiresAt:           time.Now().Add(time.Hour),
		TenantGUID:          testVesturbergGUID,
		DedicatedAPIEnabled: true,
		DedicatedAPIURL:     deadURL,
		DedicatedTenantGUID: testVesturbergGUID,
		DedicatedResolved:   true,
	}); err != nil {
		t.Fatal(err)
	}

	c := NewAPIClient(shared.URL, time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
		WithProfile("production")

	_, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list")
	if err == nil {
		t.Fatal("expected recoverable error when dedicated API is unavailable")
	}
	if !strings.Contains(err.Error(), "retry") || !strings.Contains(err.Error(), "dedicated API") {
		t.Fatalf("error = %q, want clear recoverable retry guidance", err.Error())
	}
	if directoryRefreshes != 1 {
		t.Fatalf("directory refreshes = %d, want 1", directoryRefreshes)
	}
	if sharedDataHits != 0 {
		t.Fatalf("shared API received %d data requests, want 0", sharedDataHits)
	}

	// Persisted token must still declare dedicated enabled.
	saved, loadErr := auth.LoadToken()
	if loadErr != nil || !saved.DedicatedAPIEnabled || saved.DedicatedAPIURL != deadURL {
		t.Fatalf("saved token = %+v, err=%v; must retain dedicated enabled", saved, loadErr)
	}
}

func TestDedicatedRouting_UnavailableEndpointReturnsToSharedOnlyWhenDirectoryDisables(t *testing.T) {
	setupIsolatedHome(t)

	deadDedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := deadDedicated.URL
	deadDedicated.Close()

	directoryRefreshes := 0
	sharedDataHits := 0
	shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/tenant/my-tenants" {
			directoryRefreshes++
			// Authoritative directory now declares dedicated disabled.
			fmt.Fprintf(w, `[{"id":10,"guid":%q,"name":"Vesturberg 111","isActive":true,"isDedicatedApiEnabled":false,"dedicatedApiUrl":null}]`, testVesturbergGUID)
			return
		}
		if r.URL.Path == "/api/asset" {
			sharedDataHits++
			_, _ = w.Write([]byte(`{"items":["from-shared-after-disable"]}`))
			return
		}
		t.Errorf("unexpected shared path %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer shared.Close()

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:           shared.URL,
		Profile:             "production",
		AccessToken:         "user-jwt",
		AuthMethod:          "login",
		ExpiresAt:           time.Now().Add(time.Hour),
		TenantGUID:          testVesturbergGUID,
		DedicatedAPIEnabled: true,
		DedicatedAPIURL:     deadURL,
		DedicatedTenantGUID: testVesturbergGUID,
		DedicatedResolved:   true,
	}); err != nil {
		t.Fatal(err)
	}

	c := NewAPIClient(shared.URL, time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
		WithProfile("production")

	raw, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list")
	if err != nil {
		t.Fatalf("expected GET to recover to shared API after directory disabled dedicated: %v", err)
	}
	if !strings.Contains(string(raw), "from-shared-after-disable") {
		t.Fatalf("unexpected response: %s", string(raw))
	}
	if directoryRefreshes != 1 || sharedDataHits != 1 {
		t.Fatalf("directoryRefreshes=%d sharedDataHits=%d, want 1 and 1", directoryRefreshes, sharedDataHits)
	}

	// Persisted token must now have dedicated cleared.
	saved, loadErr := auth.LoadToken()
	if loadErr != nil || saved.DedicatedAPIEnabled || saved.DedicatedAPIURL != "" || !saved.DedicatedResolved {
		t.Fatalf("saved token = %+v, err=%v; want cleared dedicated route", saved, loadErr)
	}
}

func TestDedicatedRouting_UnavailableMutationClearsCacheWhenDisabledWithoutBlindRetry(t *testing.T) {
	setupIsolatedHome(t)

	deadDedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := deadDedicated.URL
	deadDedicated.Close()

	sharedMCPHits := 0
	shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/tenant/api-directory":
			fmt.Fprintf(w, `{"tenantGuid":%q,"isDedicatedApiEnabled":false,"dedicatedApiUrl":null}`, testVesturbergGUID)
		case "/mcp":
			sharedMCPHits++
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"source":"shared"}}`))
		default:
			t.Errorf("unexpected shared path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer shared.Close()

	apiKeyJWT := makeClientTestJWT(t, map[string]any{
		"sub":        "apikey-vesturberg-mut",
		"TenantGuid": testVesturbergGUID,
		"aud":        shared.URL + "/api",
		"exp":        time.Now().Add(time.Hour).Unix(),
	})

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:           shared.URL,
		Profile:             "production",
		AccessToken:         apiKeyJWT,
		AuthMethod:          "apikey",
		ExpiresAt:           time.Now().Add(time.Hour),
		TenantGUID:          testVesturbergGUID,
		DedicatedAPIEnabled: true,
		DedicatedAPIURL:     deadURL,
		DedicatedTenantGUID: testVesturbergGUID,
		DedicatedResolved:   true,
	}); err != nil {
		t.Fatal(err)
	}

	c := NewAPIClient(shared.URL, time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
		WithProfile("production")

	// First CallTool (POST /mcp) must NOT blindly replay; it refreshes directory, clears cache, and asks caller to retry.
	if _, err := c.CallTool(context.Background(), "UteamupWorkorderCreate", map[string]any{"title": "Test"}); err == nil || !strings.Contains(err.Error(), "retry") {
		t.Fatalf("first CallTool err = %v, want recoverable retry error", err)
	}
	if sharedMCPHits != 0 {
		t.Fatalf("shared /mcp hit %d times on non-idempotent failure, want 0", sharedMCPHits)
	}

	// Explicit retry now routes directly to shared API because directory confirmed disabled.
	res, err := c.CallTool(context.Background(), "UteamupWorkorderCreate", map[string]any{"title": "Test"})
	if err != nil {
		t.Fatalf("retry CallTool failed: %v", err)
	}
	if !strings.Contains(string(res), "shared") || sharedMCPHits != 1 {
		t.Fatalf("retry result=%s sharedMCPHits=%d, want shared and 1", string(res), sharedMCPHits)
	}
}

func TestDedicatedRouting_TenantSwitchAccountSwitchAndProfileIsolation(t *testing.T) {
	setupIsolatedHome(t)

	vesturbergHits := 0
	vesturbergServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		vesturbergHits++
		if r.Header.Get("X-Tenant-Guid") != testVesturbergGUID {
			t.Errorf("cross-tenant leak to Vesturberg server: X-Tenant-Guid=%q", r.Header.Get("X-Tenant-Guid"))
		}
		if r.Header.Get("Authorization") != "Bearer account-1-token" {
			t.Errorf("cross-account credential leak to Vesturberg server: Authorization=%q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tenant":"vesturberg"}`))
	}))
	defer vesturbergServer.Close()

	secondDedHits := 0
	secondDedServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secondDedHits++
		if r.Header.Get("X-Tenant-Guid") != testSecondDedGUID {
			t.Errorf("wrong tenant on second dedicated server: %q", r.Header.Get("X-Tenant-Guid"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tenant":"second-dedicated"}`))
	}))
	defer secondDedServer.Close()

	sharedAssetHits := 0
	shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/tenant/my-tenants":
			_ = json.NewEncoder(w).Encode([]auth.TenantInfo{
				{ID: 10, GUID: testVesturbergGUID, Name: "Vesturberg 111", IsActive: true, IsDedicatedAPIEnabled: true, DedicatedAPIURL: vesturbergServer.URL},
				{ID: 11, GUID: testSharedGUID, Name: "Shared Co", IsActive: true, IsDedicatedAPIEnabled: false},
				{ID: 12, GUID: testSecondDedGUID, Name: "Second Dedicated", IsActive: true, IsDedicatedAPIEnabled: true, DedicatedAPIURL: secondDedServer.URL},
			})
		case "/api/asset":
			sharedAssetHits++
			_, _ = w.Write([]byte(`{"tenant":"shared"}`))
		default:
			t.Errorf("unexpected shared path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer shared.Close()

	// Account 1 starts on Vesturberg (dedicated).
	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:           shared.URL,
		Profile:             "production",
		AccessToken:         "account-1-token",
		AuthMethod:          "login",
		Email:               "alice@vesturberg.is",
		ExpiresAt:           time.Now().Add(time.Hour),
		TenantGUID:          testVesturbergGUID,
		DedicatedAPIEnabled: true,
		DedicatedAPIURL:     vesturbergServer.URL,
		DedicatedTenantGUID: testVesturbergGUID,
		DedicatedResolved:   true,
	}); err != nil {
		t.Fatal(err)
	}

	c := NewAPIClient(shared.URL, 2*time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
		WithProfile("production")

	// 1. Call on Vesturberg goes to Vesturberg dedicated server.
	if _, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list"); err != nil {
		t.Fatalf("vesturberg call: %v", err)
	}
	if vesturbergHits != 1 {
		t.Fatalf("vesturbergHits = %d, want 1", vesturbergHits)
	}

	// 2. Tenant switch to Shared Co clears cached dedicated origin and routes to shared API.
	c.WithTenant(testSharedGUID)
	raw, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list")
	if err != nil {
		t.Fatalf("shared tenant switch call: %v", err)
	}
	if !strings.Contains(string(raw), `"shared"`) || sharedAssetHits != 1 || vesturbergHits != 1 {
		t.Fatalf("after tenant switch to shared: body=%s sharedAssetHits=%d vesturbergHits=%d", string(raw), sharedAssetHits, vesturbergHits)
	}

	// 3. Tenant switch to Second Dedicated routes to second dedicated server (never Vesturberg).
	c.WithTenant(testSecondDedGUID)
	raw, err = c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list")
	if err != nil {
		t.Fatalf("second dedicated tenant switch call: %v", err)
	}
	if !strings.Contains(string(raw), `"second-dedicated"`) || secondDedHits != 1 || vesturbergHits != 1 {
		t.Fatalf("after tenant switch to second dedicated: body=%s secondDedHits=%d vesturbergHits=%d", string(raw), secondDedHits, vesturbergHits)
	}

	// 4. Account switch (Account 2 logs in on Shared Co): reusing client instance must NOT leak Account 2 token to any dedicated server.
	c.WithTenant("")
	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:           shared.URL,
		Profile:             "production",
		AccessToken:         "account-2-token",
		AuthMethod:          "login",
		Email:               "bob@shared.is",
		ExpiresAt:           time.Now().Add(time.Hour),
		TenantGUID:          testSharedGUID,
		DedicatedAPIEnabled: false,
		DedicatedTenantGUID: testSharedGUID,
		DedicatedResolved:   true,
	}); err != nil {
		t.Fatal(err)
	}
	raw, err = c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list")
	if err != nil {
		t.Fatalf("account 2 call: %v", err)
	}
	if !strings.Contains(string(raw), `"shared"`) || sharedAssetHits != 2 || vesturbergHits != 1 || secondDedHits != 1 {
		t.Fatalf("account switch leaked: body=%s shared=%d vesturberg=%d second=%d", string(raw), sharedAssetHits, vesturbergHits, secondDedHits)
	}

	// 5. Profile isolation: switching profile fails closed without sending any request.
	c.WithProfile("other-profile")
	if _, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list"); err == nil {
		t.Fatal("profile mismatch must fail closed")
	}
}

func TestDedicatedRouting_UnavailableEndpointMovesToUpdatedDedicatedURLAndFailsOnDirectoryOutage(t *testing.T) {
	t.Run("directory updates dedicated URL on outage and GET retries new dedicated origin", func(t *testing.T) {
		setupIsolatedHome(t)

		deadDedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		deadURL := deadDedicated.URL
		deadDedicated.Close()

		newDedHits := 0
		newDedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			newDedHits++
			if r.URL.Path != "/api/asset" || r.Header.Get("X-Tenant-Guid") != testVesturbergGUID {
				t.Errorf("unexpected new dedicated request %s tenant=%q", r.URL.Path, r.Header.Get("X-Tenant-Guid"))
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"items":["from-new-dedicated"]}`))
		}))
		defer newDedicated.Close()

		sharedDataHits := 0
		shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/tenant/my-tenants" {
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `[{"id":10,"guid":%q,"name":"Vesturberg 111","isActive":true,"isDedicatedApiEnabled":true,"dedicatedApiUrl":%q}]`, testVesturbergGUID, newDedicated.URL)
				return
			}
			sharedDataHits++
			t.Errorf("data call %s leaked to shared API", r.URL.Path)
		}))
		defer shared.Close()

		if err := auth.SaveToken(&auth.TokenData{
			APIOrigin:           shared.URL,
			Profile:             "production",
			AccessToken:         "user-jwt",
			AuthMethod:          "login",
			ExpiresAt:           time.Now().Add(time.Hour),
			TenantGUID:          testVesturbergGUID,
			DedicatedAPIEnabled: true,
			DedicatedAPIURL:     deadURL,
			DedicatedTenantGUID: testVesturbergGUID,
			DedicatedResolved:   true,
		}); err != nil {
			t.Fatal(err)
		}

		c := NewAPIClient(shared.URL, time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
			WithProfile("production")

		raw, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list")
		if err != nil {
			t.Fatalf("CallREST after dedicated URL move failed: %v", err)
		}
		if !strings.Contains(string(raw), "from-new-dedicated") || newDedHits != 1 || sharedDataHits != 0 {
			t.Fatalf("raw=%s newDedHits=%d sharedDataHits=%d", string(raw), newDedHits, sharedDataHits)
		}
		saved, err := auth.LoadToken()
		if err != nil || !saved.DedicatedAPIEnabled || saved.DedicatedAPIURL != newDedicated.URL {
			t.Fatalf("saved token = %+v, err=%v; want updated dedicated URL %q", saved, err, newDedicated.URL)
		}
	})

	t.Run("directory refresh failure retains dedicated enabled and never falls back to shared", func(t *testing.T) {
		setupIsolatedHome(t)

		deadDedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		deadURL := deadDedicated.URL
		deadDedicated.Close()

		sharedDataHits := 0
		shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/tenant/my-tenants" || r.URL.Path == "/api/auth/profile" {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			sharedDataHits++
			t.Errorf("data call %s leaked to shared API when directory refresh failed", r.URL.Path)
		}))
		defer shared.Close()

		if err := auth.SaveToken(&auth.TokenData{
			APIOrigin:           shared.URL,
			Profile:             "production",
			AccessToken:         "user-jwt",
			AuthMethod:          "login",
			ExpiresAt:           time.Now().Add(time.Hour),
			TenantGUID:          testVesturbergGUID,
			DedicatedAPIEnabled: true,
			DedicatedAPIURL:     deadURL,
			DedicatedTenantGUID: testVesturbergGUID,
			DedicatedResolved:   true,
		}); err != nil {
			t.Fatal(err)
		}

		c := NewAPIClient(shared.URL, time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
			WithProfile("production")

		_, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list")
		if err == nil || !strings.Contains(err.Error(), "refusing to fall back") {
			t.Fatalf("err = %v, want recoverable fail-closed error", err)
		}
		if sharedDataHits != 0 {
			t.Fatalf("sharedDataHits = %d, want 0", sharedDataHits)
		}
	})
}

func TestDedicatedRouting_MCPResourceBoundTokensDiscoverViaMCPToolAndRefuseRESTReplay(t *testing.T) {
	for _, mcpPath := range []string{"/mcp", "/mcp/read-only"} {
		t.Run(mcpPath, func(t *testing.T) {
			setupIsolatedHome(t)

			dedicatedHits := 0
			dedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != mcpPath {
					t.Errorf("dedicated path = %s, want %s", r.URL.Path, mcpPath)
				}
				if r.Header.Get("X-Tenant-Guid") != testVesturbergGUID {
					t.Errorf("dedicated X-Tenant-Guid = %q, want %q", r.Header.Get("X-Tenant-Guid"), testVesturbergGUID)
				}
				dedicatedHits++
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"{\"source\":\"dedicated-mcp\"}"}],"isError":false}}`))
			}))
			defer dedicated.Close()

			sharedRESTHits := 0
			sharedDirCalls := 0
			shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, "/api/") {
					sharedRESTHits++
					t.Errorf("MCP resource-bound token leaked into REST %s", r.URL.Path)
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				if r.URL.Path != mcpPath {
					t.Fatalf("shared path = %s, want %s", r.URL.Path, mcpPath)
				}
				if r.Header.Get("X-Tenant-Guid") != "" {
					t.Errorf("directory MCP call unexpectedly sent X-Tenant-Guid=%q", r.Header.Get("X-Tenant-Guid"))
				}
				var rpcReq struct {
					Params struct {
						Name      string         `json:"name"`
						Arguments map[string]any `json:"arguments"`
					} `json:"params"`
				}
				if err := json.NewDecoder(r.Body).Decode(&rpcReq); err != nil {
					t.Fatalf("decode MCP request: %v", err)
				}
				if rpcReq.Params.Name != "uteamup_tenant_api_directory_get" || len(rpcReq.Params.Arguments) != 0 {
					t.Fatalf("unexpected shared MCP call %+v", rpcReq.Params)
				}
				sharedDirCalls++
				dirJSON := fmt.Sprintf(`{"tenantGuid":%q,"isDedicatedApiEnabled":true,"dedicatedApiUrl":%q}`, testVesturbergGUID, dedicated.URL)
				respBytes, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"result": map[string]any{
						"content": []map[string]any{{"type": "text", "text": dirJSON}},
						"isError": false,
					},
				})
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(respBytes)
			}))
			defer shared.Close()

			mcpJWT := makeClientTestJWT(t, map[string]any{
				"sub":        "apikey-mcp-client",
				"TenantGuid": testVesturbergGUID,
				"aud":        shared.URL + mcpPath,
				"exp":        time.Now().Add(time.Hour).Unix(),
			})

			if err := auth.SaveToken(&auth.TokenData{
				APIOrigin:   shared.URL,
				Profile:     "production",
				AccessToken: mcpJWT,
				AuthMethod:  "apikey",
				ExpiresAt:   time.Now().Add(time.Hour),
				TenantGUID:  testVesturbergGUID,
			}); err != nil {
				t.Fatal(err)
			}

			c := NewAPIClient(shared.URL, 2*time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
				WithProfile("production").
				WithDirectoryDiscovery(true)

			// Replaying resource-bound MCP JWT into REST must fail closed before any network call.
			if _, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list"); err == nil || !strings.Contains(err.Error(), "refusing to replay") {
				t.Fatalf("CallREST with MCP JWT err = %v, want replay refusal", err)
			}
			if _, err := c.CallRESTDownload(context.Background(), http.MethodGet, "/api/reports/export", filepath.Join(t.TempDir(), "out.csv"), nil, nil, "export"); err == nil || !strings.Contains(err.Error(), "refusing to replay") {
				t.Fatalf("CallRESTDownload with MCP JWT err = %v, want replay refusal", err)
			}

			// CallTool discovers dedicated URL via uteamup_tenant_api_directory_get on shared mcpPath
			// and sends the data tool directly to dedicated mcpPath.
			res, err := c.CallTool(context.Background(), "UteamupAssetList", map[string]any{})
			if err != nil {
				t.Fatalf("CallTool(%s): %v", mcpPath, err)
			}
			if !strings.Contains(string(res), "dedicated-mcp") {
				t.Fatalf("CallTool response = %s", string(res))
			}

			// Explicit directory tool call stays on shared origin (not dedicated) with no tenant header.
			dirRes, err := c.CallTool(context.Background(), "uteamup_tenant_api_directory_get", map[string]any{})
			if err != nil {
				t.Fatalf("explicit CallTool(uteamup_tenant_api_directory_get): %v", err)
			}
			if !strings.Contains(string(dirRes), testVesturbergGUID) {
				t.Fatalf("directory tool response = %s", string(dirRes))
			}

			if sharedRESTHits != 0 || sharedDirCalls != 2 || dedicatedHits != 1 {
				t.Fatalf("sharedRESTHits=%d sharedDirCalls=%d dedicatedHits=%d, want 0, 2, 1", sharedRESTHits, sharedDirCalls, dedicatedHits)
			}
		})
	}
}

func TestDedicatedRouting_APIKeyConflictingTenantHintDeniedFailClosed(t *testing.T) {
	setupIsolatedHome(t)

	dedicatedHits := 0
	dedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dedicatedHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer dedicated.Close()

	sharedHits := 0
	shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sharedHits++
		w.WriteHeader(http.StatusOK)
	}))
	defer shared.Close()

	apiKeyJWT := makeClientTestJWT(t, map[string]any{
		"sub":        "apikey-vesturberg-only",
		"TenantGuid": testVesturbergGUID,
		"aud":        shared.URL + "/api",
		"exp":        time.Now().Add(time.Hour).Unix(),
	})

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:           shared.URL,
		Profile:             "production",
		AccessToken:         apiKeyJWT,
		AuthMethod:          "apikey",
		ExpiresAt:           time.Now().Add(time.Hour),
		TenantGUID:          testVesturbergGUID,
		DedicatedAPIEnabled: true,
		DedicatedAPIURL:     dedicated.URL,
		DedicatedTenantGUID: testVesturbergGUID,
		DedicatedResolved:   true,
	}); err != nil {
		t.Fatal(err)
	}

	c := NewAPIClient(shared.URL, 2*time.Second, true, RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError)).
		WithProfile("production").
		WithTenant(testSecondDedGUID).
		WithDirectoryDiscovery(true)

	if _, err := c.CallREST(context.Background(), http.MethodGet, "/api/asset", nil, nil, "list"); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("conflicting tenant REST err = %v, want conflict denial", err)
	}
	if _, err := c.CallTool(context.Background(), "UteamupAssetList", map[string]any{}); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("conflicting tenant MCP err = %v, want conflict denial", err)
	}
	if dedicatedHits != 0 || sharedHits != 0 {
		t.Fatalf("conflicting tenant hint still sent requests: dedicatedHits=%d sharedHits=%d", dedicatedHits, sharedHits)
	}
}
