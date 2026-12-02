package client

import (
	"context"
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
		case "/api/tenant/" + testSharedGUID:
			fmt.Fprintf(w, `{"id":1,"guid":%q,"name":"Shared Tenant","isActive":true,"isDedicatedApiEnabled":false}`, testSharedGUID)
		case "/mcp":
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"ok":true}}`))
		default:
			_, _ = w.Write([]byte(`{"items":["shared-asset"]}`))
		}
	}))
	defer shared.Close()

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:   shared.URL,
		Profile:     "production",
		AccessToken: "apikey-token",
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

	if len(sharedPaths) != 3 || sharedPaths[0] != "/api/tenant/"+testSharedGUID || sharedPaths[1] != "/api/asset" || sharedPaths[2] != "/mcp" {
		t.Fatalf("shared paths = %v, want directory + /api/asset + /mcp", sharedPaths)
	}
}

func TestDedicatedRouting_ValidDedicatedOriginRoutesRESTAndMCPDirectly(t *testing.T) {
	setupIsolatedHome(t)

	var (
		mu             sync.Mutex
		dedicatedReqs  []string
		sharedDataHits int
	)

	dedicated := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		dedicatedReqs = append(dedicatedReqs, r.Method+" "+r.URL.Path)
		mu.Unlock()

		if r.Header.Get("Authorization") != "Bearer dedicated-jwt" {
			t.Errorf("dedicated Authorization = %q, want Bearer dedicated-jwt", r.Header.Get("Authorization"))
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

	// Directory returns dedicatedApiUrl with trailing "/api/" to prove API path is appended once.
	shared := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/tenant/" + testVesturbergGUID:
			fmt.Fprintf(w, `{"id":42,"guid":%q,"name":"Vesturberg 111","isActive":true,"isDedicatedApiEnabled":true,"dedicatedApiUrl":%q}`, testVesturbergGUID, dedicated.URL+"/api/")
		case "/api/auth/profile":
			// Shared authority endpoint must still hit shared API.
			_, _ = w.Write([]byte(`{"defaultTenantGuid":"` + testVesturbergGUID + `"}`))
		default:
			mu.Lock()
			sharedDataHits++
			mu.Unlock()
			t.Errorf("data call %s %s leaked to shared API", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer shared.Close()

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:   shared.URL,
		Profile:     "production",
		AccessToken: "dedicated-jwt",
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

	// Shared authority path must remain on shared origin.
	if _, err := c.CallREST(context.Background(), http.MethodGet, "/api/auth/profile", nil, nil, "get"); err != nil {
		t.Fatalf("shared authority CallREST(/api/auth/profile): %v", err)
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
		case "/api/tenant/" + testVesturbergGUID:
			fmt.Fprintf(w, `{"id":10,"guid":%q,"name":"Vesturberg 111","isActive":true,"isDedicatedApiEnabled":false}`, testVesturbergGUID)
		case "/mcp":
			sharedMCPHits++
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":2,"result":{"source":"shared"}}`))
		default:
			t.Errorf("unexpected shared path %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer shared.Close()

	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:           shared.URL,
		Profile:             "production",
		AccessToken:         "apikey-jwt",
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
