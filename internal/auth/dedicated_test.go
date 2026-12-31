package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/logging"
)

func makeTestJWT(t *testing.T, claims map[string]any) string {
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

func TestResolveTenantDedicatedRoute_APIKeyUsesMinimalAPIDirectoryContract(t *testing.T) {
	var apiKeyJWT string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tenant/my-tenants", "/api/auth/profile", "/api/tenant/" + vesturbergTenantGUID:
			t.Fatalf("API-key session must use GET /api/tenant/api-directory, not %s", r.URL.Path)
		case "/api/tenant/api-directory":
			if r.Method != http.MethodGet {
				t.Fatalf("method = %s, want GET", r.Method)
			}
			if r.URL.RawQuery != "" {
				t.Errorf("unexpected query params %q on /api/tenant/api-directory", r.URL.RawQuery)
			}
			if r.Header.Get("X-Tenant-Guid") != "" || r.Header.Get("X-Tenant-ID") != "" {
				t.Errorf("unexpected tenant headers on /api/tenant/api-directory: guid=%q id=%q", r.Header.Get("X-Tenant-Guid"), r.Header.Get("X-Tenant-ID"))
			}
			if r.Header.Get("Authorization") != "Bearer "+apiKeyJWT {
				t.Errorf("Authorization = %q, want Bearer %s", r.Header.Get("Authorization"), apiKeyJWT)
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"tenantGuid":%q,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"https://vesturberg.api.uteamup.com"}`, vesturbergTenantGUID)
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	apiKeyJWT = makeTestJWT(t, map[string]any{
		"sub":        "apikey-9911",
		"TenantGuid": vesturbergTenantGUID,
		"aud":        server.URL + "/api",
		"exp":        time.Now().Add(time.Hour).Unix(),
	})

	token := &TokenData{
		APIOrigin:   server.URL,
		AccessToken: apiKeyJWT,
		AuthMethod:  "apikey",
		TenantGUID:  vesturbergTenantGUID,
		ExpiresAt:   time.Now().Add(time.Hour),
	}

	route, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, vesturbergTenantGUID, true)
	if err != nil {
		t.Fatalf("API-key directory lookup failed: %v", err)
	}
	if !route.Enabled || route.TenantGUID != vesturbergTenantGUID || route.BaseURL != "https://vesturberg.api.uteamup.com" {
		t.Fatalf("unexpected route: %+v", route)
	}

	// Conflicting tenant hint must be denied fail-closed without querying the server.
	if _, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, sharedTenantGUID, true); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("conflicting tenant hint err = %v, want conflict denial", err)
	}
}

func TestResolveTenantDedicatedRoute_APIKeyDisabledNullAndEnabledInvalidFailClosed(t *testing.T) {
	cases := []struct {
		name        string
		body        string
		wantEnabled bool
		wantURLErr  bool
		wantErr     bool
	}{
		{
			name:        "disabled with null URL uses shared origin",
			body:        fmt.Sprintf(`{"tenantGuid":%q,"isDedicatedApiEnabled":false,"dedicatedApiUrl":null}`, sharedTenantGUID),
			wantEnabled: false,
		},
		{
			name:        "enabled with null URL fails closed",
			body:        fmt.Sprintf(`{"tenantGuid":%q,"isDedicatedApiEnabled":true,"dedicatedApiUrl":null}`, vesturbergTenantGUID),
			wantEnabled: true,
			wantURLErr:  true,
		},
		{
			name:        "enabled with non-HTTPS URL fails closed",
			body:        fmt.Sprintf(`{"tenantGuid":%q,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"http://vesturberg.api.uteamup.com"}`, vesturbergTenantGUID),
			wantEnabled: true,
			wantURLErr:  true,
		},
		{
			name:    "mismatched tenantGuid from server fails closed",
			body:    fmt.Sprintf(`{"tenantGuid":%q,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"https://other.api.uteamup.com"}`, secondDedicatedGUID),
			wantErr: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			boundGUID := vesturbergTenantGUID
			if !tc.wantEnabled && !tc.wantErr {
				boundGUID = sharedTenantGUID
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/tenant/api-directory" {
					t.Fatalf("unexpected path %s", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()

			jwt := makeTestJWT(t, map[string]any{
				"sub":        "apikey-42",
				"TenantGuid": boundGUID,
				"aud":        server.URL + "/api",
				"exp":        time.Now().Add(time.Hour).Unix(),
			})
			token := &TokenData{
				APIOrigin:   server.URL,
				AccessToken: jwt,
				AuthMethod:  "apikey",
				TenantGUID:  boundGUID,
				ExpiresAt:   time.Now().Add(time.Hour),
			}

			route, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, "", true)
			if tc.wantURLErr {
				var urlErr *DedicatedAPIURLError
				if !errors.As(err, &urlErr) {
					t.Fatalf("err = %v, want *DedicatedAPIURLError", err)
				}
				if route == nil || !route.Enabled || route.BaseURL != "" {
					t.Fatalf("route = %+v, want Enabled=true empty BaseURL", route)
				}
				return
			}
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if route.Enabled != tc.wantEnabled || route.BaseURL != "" {
				t.Fatalf("route = %+v, want shared route", route)
			}
		})
	}
}

func TestResolveTenantDedicatedRoute_MCPResourceBoundTokensUseMCPToolNeverREST(t *testing.T) {
	for _, tc := range []struct {
		name        string
		mcpPath     string
		contentType string
		useSSE      bool
	}{
		{name: "full /mcp JSON", mcpPath: "/mcp", contentType: "application/json"},
		{name: "read-only /mcp/read-only SSE", mcpPath: "/mcp/read-only", contentType: "text/event-stream", useSSE: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			restHits := 0
			mcpHits := 0
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.URL.Path, "/api/") {
					restHits++
					t.Errorf("resource-bound MCP JWT must NEVER be replayed into REST %s", r.URL.Path)
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				if r.URL.Path != tc.mcpPath {
					t.Fatalf("unexpected MCP path %s, want %s", r.URL.Path, tc.mcpPath)
				}
				if r.Header.Get("X-Tenant-Guid") != "" || r.Header.Get("X-Tenant-ID") != "" {
					t.Errorf("unexpected tenant headers on MCP directory tool: guid=%q id=%q", r.Header.Get("X-Tenant-Guid"), r.Header.Get("X-Tenant-ID"))
				}
				var rpcReq struct {
					Method string `json:"method"`
					Params struct {
						Name      string         `json:"name"`
						Arguments map[string]any `json:"arguments"`
					} `json:"params"`
				}
				if err := json.NewDecoder(r.Body).Decode(&rpcReq); err != nil {
					t.Fatalf("decode MCP request: %v", err)
				}
				if rpcReq.Method != "tools/call" || rpcReq.Params.Name != "uteamup_tenant_api_directory_get" || len(rpcReq.Params.Arguments) != 0 {
					t.Fatalf("unexpected MCP tools/call payload: %+v", rpcReq)
				}
				mcpHits++

				dirJSON := fmt.Sprintf(`{"tenantGuid":%q,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"https://vesturberg.api.uteamup.com"}`, vesturbergTenantGUID)
				rpcResp, _ := json.Marshal(map[string]any{
					"jsonrpc": "2.0",
					"id":      1,
					"result": map[string]any{
						"content": []map[string]any{{"type": "text", "text": dirJSON}},
						"isError": false,
					},
				})
				w.Header().Set("Content-Type", tc.contentType)
				if tc.useSSE {
					fmt.Fprintf(w, "event: message\ndata: %s\n\n", string(rpcResp))
				} else {
					_, _ = w.Write(rpcResp)
				}
			}))
			defer server.Close()

			mcpJWT := makeTestJWT(t, map[string]any{
				"sub":        "apikey-mcp-77",
				"TenantGuid": vesturbergTenantGUID,
				"aud":        server.URL + tc.mcpPath,
				"exp":        time.Now().Add(time.Hour).Unix(),
			})

			// Direct REST helper must refuse MCP-resource-bound JWT before making any network call.
			if _, err := FetchTenantAPIDirectoryContext(context.Background(), mcpJWT, server.URL, true); err == nil || !strings.Contains(err.Error(), "refusing to replay") {
				t.Fatalf("FetchTenantAPIDirectoryContext err = %v, want replay refusal", err)
			}

			token := &TokenData{
				APIOrigin:   server.URL,
				AccessToken: mcpJWT,
				AuthMethod:  "apikey",
				TenantGUID:  vesturbergTenantGUID,
				ExpiresAt:   time.Now().Add(time.Hour),
			}

			route, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, "", true)
			if err != nil {
				t.Fatalf("ResolveTenantDedicatedRoute(%s): %v", tc.mcpPath, err)
			}
			if !route.Enabled || route.TenantGUID != vesturbergTenantGUID || route.BaseURL != "https://vesturberg.api.uteamup.com" {
				t.Fatalf("unexpected route: %+v", route)
			}
			if restHits != 0 || mcpHits != 1 {
				t.Fatalf("restHits=%d mcpHits=%d, want 0 and 1", restHits, mcpHits)
			}
		})
	}
}

func TestResolveTenantDedicatedRoute_APIKeyRevokedOrMCPDeniedFailsClosed(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tenant/api-directory":
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"revoked_api_key"}`))
		case "/mcp/read-only":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"API key revoked"}],"isError":true}}`))
		default:
			t.Fatalf("unexpected fallback path %s", r.URL.Path)
		}
	}))
	defer server.Close()

	restJWT := makeTestJWT(t, map[string]any{
		"sub":        "apikey-revoked",
		"TenantGuid": vesturbergTenantGUID,
		"aud":        server.URL + "/api",
		"exp":        time.Now().Add(time.Hour).Unix(),
	})
	if _, err := ResolveTenantDedicatedRoute(context.Background(), &TokenData{
		APIOrigin:   server.URL,
		AccessToken: restJWT,
		AuthMethod:  "apikey",
		TenantGUID:  vesturbergTenantGUID,
	}, server.URL, "", true); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("revoked REST key err = %v, want 401 failure", err)
	}

	mcpJWT := makeTestJWT(t, map[string]any{
		"sub":        "apikey-mcp-revoked",
		"TenantGuid": vesturbergTenantGUID,
		"TokenUse":   "McpOAuth",
		"aud":        server.URL + "/mcp/read-only",
		"exp":        time.Now().Add(time.Hour).Unix(),
	})
	if _, err := ResolveTenantDedicatedRoute(context.Background(), &TokenData{
		APIOrigin:   server.URL,
		AccessToken: mcpJWT,
		AuthMethod:  "apikey",
		TenantGUID:  vesturbergTenantGUID,
	}, server.URL, "", true); err == nil || !strings.Contains(err.Error(), "API key revoked") {
		t.Fatalf("revoked MCP key err = %v, want tool error", err)
	}
}

func TestResolveTenantDedicatedRoute_PerOriginMCPAudienceAndTokenUseMcpUserIsolation(t *testing.T) {
	t.Run("linked McpUser resolves via MCP tool on matching origin and is refused on REST", func(t *testing.T) {
		for _, tc := range []struct {
			mcpPath string
			scope   string
		}{
			{mcpPath: "/mcp", scope: "mcp"},
			{mcpPath: "/mcp/read-only", scope: "mcp:read"},
		} {
			t.Run(tc.mcpPath, func(t *testing.T) {
				restHits := 0
				mcpHits := 0
				server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if strings.HasPrefix(r.URL.Path, "/api/") {
						restHits++
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					if r.URL.Path != tc.mcpPath {
						t.Fatalf("unexpected path %s, want %s", r.URL.Path, tc.mcpPath)
					}
					mcpHits++
					dirJSON := fmt.Sprintf(`{"tenantGuid":%q,"isDedicatedApiEnabled":true,"dedicatedApiUrl":"https://vesturberg.api.uteamup.com"}`, vesturbergTenantGUID)
					rpcResp, _ := json.Marshal(map[string]any{
						"jsonrpc": "2.0",
						"id":      1,
						"result": map[string]any{
							"content": []map[string]any{{"type": "text", "text": dirJSON}},
							"isError": false,
						},
					})
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write(rpcResp)
				}))
				defer server.Close()

				linkedJWT := makeTestJWT(t, map[string]any{
					"sub":          "user-42",
					"AuthType":     "McpUser",
					"McpGrantGuid": "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
					"scope":        tc.scope,
					"TenantGuid":   vesturbergTenantGUID,
					"aud":          server.URL + tc.mcpPath,
					"exp":          time.Now().Add(time.Hour).Unix(),
				})

				if !IsMCPOnlyToken(linkedJWT) {
					t.Fatal("linked McpUser JWT must be recognized as MCP-only")
				}
				if _, err := FetchTenantAPIDirectoryContext(context.Background(), linkedJWT, server.URL, true); err == nil || !strings.Contains(err.Error(), "refusing to replay") {
					t.Fatalf("FetchTenantAPIDirectoryContext err = %v, want REST replay refusal", err)
				}

				route, err := ResolveTenantDedicatedRoute(context.Background(), &TokenData{
					APIOrigin:   server.URL,
					AccessToken: linkedJWT,
					TenantGUID:  vesturbergTenantGUID,
				}, server.URL, "", true)
				if err != nil {
					t.Fatalf("ResolveTenantDedicatedRoute(McpUser %s): %v", tc.mcpPath, err)
				}
				if !route.Enabled || route.BaseURL != "https://vesturberg.api.uteamup.com" || restHits != 0 || mcpHits != 1 {
					t.Fatalf("route=%+v restHits=%d mcpHits=%d", route, restHits, mcpHits)
				}
			})
		}
	})

	t.Run("foreign-origin MCP token, TokenUse without MCP aud, and ambiguous multi-resource aud fail closed without network calls", func(t *testing.T) {
		hits := 0
		server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits++
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer server.Close()

		cases := []struct {
			name   string
			claims map[string]any
		}{
			{
				name: "foreign origin MCP token on shared directory",
				claims: map[string]any{
					"sub":        "apikey-foreign",
					"TenantGuid": vesturbergTenantGUID,
					"TokenUse":   "McpOAuth",
					"aud":        "https://vesturberg.api.uteamup.com/mcp/read-only",
					"exp":        time.Now().Add(time.Hour).Unix(),
				},
			},
			{
				name: "TokenUse with non-MCP REST aud never reaches REST or MCP",
				claims: map[string]any{
					"sub":        "apikey-tokenuse",
					"TenantGuid": vesturbergTenantGUID,
					"TokenUse":   "McpOAuth",
					"aud":        server.URL + "/api",
					"exp":        time.Now().Add(time.Hour).Unix(),
				},
			},
			{
				name: "ambiguous multi-resource aud fails closed",
				claims: map[string]any{
					"sub":        "apikey-multi-aud",
					"TenantGuid": vesturbergTenantGUID,
					"TokenUse":   "McpOAuth",
					"aud":        []string{server.URL + "/mcp", server.URL + "/mcp/read-only"},
					"exp":        time.Now().Add(time.Hour).Unix(),
				},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				jwt := makeTestJWT(t, tc.claims)
				if _, err := FetchTenantAPIDirectoryContext(context.Background(), jwt, server.URL, true); err == nil {
					t.Fatal("expected REST directory refusal, got nil")
				}
				if _, err := ResolveTenantDedicatedRoute(context.Background(), &TokenData{
					APIOrigin:   server.URL,
					AccessToken: jwt,
					AuthMethod:  "apikey",
					TenantGUID:  vesturbergTenantGUID,
				}, server.URL, "", true); err == nil {
					t.Fatal("expected ResolveTenantDedicatedRoute failure, got nil")
				}
			})
		}

		if hits != 0 {
			t.Fatalf("server received %d requests for invalid/foreign MCP tokens, want 0", hits)
		}
	})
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

func TestLoginWithCredentialsKeepsAPortalCustomersCompany(t *testing.T) {
	jwt := makeTestJWT(t, map[string]any{"sub": "customer-account", "principal_type": "customer", "tenant_guid": sharedTenantGUID})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Every company directory refuses a customer, so sign-in must not depend on one.
		if r.URL.Path != "/api/auth/login" {
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"email":"customer@example.com","accessToken":%q,"refreshToken":"ref-1","tokenExpiry":%q}`, jwt, time.Now().Add(time.Hour).Format(time.RFC3339))
	}))
	defer server.Close()

	token, err := NewClient(server.URL, true, logging.New(logging.LevelError)).LoginWithCredentials("customer@example.com", "secret")
	if err != nil {
		t.Fatalf("LoginWithCredentials: %v", err)
	}
	if token.TenantGUID != sharedTenantGUID || token.TenantID != 0 || token.DedicatedAPIEnabled {
		t.Fatalf("customer session = %+v", token)
	}
	route, err := ResolveTenantDedicatedRoute(context.Background(), token, server.URL, token.TenantGUID, true)
	if err != nil || route.Enabled || route.TenantGUID != sharedTenantGUID {
		t.Fatalf("customer route = %+v, %v", route, err)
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
