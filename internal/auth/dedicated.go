package auth

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/uteamup/cli/internal/security"
)

const mcpTenantAPIDirectoryTool = "uteamup_tenant_api_directory_get"

// TenantAPIDirectory models the minimal self-only directory contract returned by
// GET /api/tenant/api-directory and MCP tool uteamup_tenant_api_directory_get.
type TenantAPIDirectory struct {
	TenantGUID            string  `json:"tenantGuid"`
	IsDedicatedAPIEnabled bool    `json:"isDedicatedApiEnabled"`
	DedicatedAPIURL       *string `json:"dedicatedApiUrl"`
}

// DedicatedRoute represents the authoritative dedicated-API routing state resolved
// for one tenant from the shared API directory.
type DedicatedRoute struct {
	TenantGUID string
	Enabled    bool
	BaseURL    string // Canonical HTTPS base URL (may include a validated path prefix)
	Origin     string // Canonical HTTPS origin (scheme + host[:port]) for transport binding
}

// DedicatedAPIURLError indicates that the directory declared dedicated API routing
// enabled for a tenant, but the configured URL is missing or invalid. Callers must
// fail closed and never silently send tenant data to the shared API.
type DedicatedAPIURLError struct {
	TenantGUID string
	Err        error
}

func (e *DedicatedAPIURLError) Error() string {
	if e.TenantGUID != "" {
		return fmt.Sprintf("dedicated API is enabled for tenant %s but its URL is invalid (%v); refusing to fall back to the shared API", e.TenantGUID, e.Err)
	}
	return fmt.Sprintf("dedicated API is enabled but its URL is invalid (%v); refusing to fall back to the shared API", e.Err)
}

func (e *DedicatedAPIURLError) Unwrap() error { return e.Err }

// ProfileDirectory models the directory fields returned by GET /api/auth/profile
// for the signed-in account's default (or SAML-asserted) tenant.
type ProfileDirectory struct {
	DefaultTenantID   int    `json:"defaultTenantId,omitempty"`
	DefaultTenantGUID string `json:"defaultTenantGuid,omitempty"`
	DedicatedAPIURL   string `json:"dedicatedApiUrl,omitempty"`
}

// NewDedicatedRoute validates a directory entry and builds a canonical DedicatedRoute.
// When enabled is false, any rawURL is ignored and the route points to the shared API.
// When enabled is true, rawURL must pass strict HTTPS validation or a fail-closed
// DedicatedAPIURLError is returned alongside an Enabled=true, empty-URL route.
func NewDedicatedRoute(tenantGUID string, enabled bool, rawURL string) (*DedicatedRoute, error) {
	route := &DedicatedRoute{
		TenantGUID: strings.TrimSpace(tenantGUID),
		Enabled:    enabled,
	}
	if !enabled {
		return route, nil
	}
	normalized, origin, err := security.ValidateDedicatedAPIURL(rawURL)
	if err != nil {
		return route, &DedicatedAPIURLError{TenantGUID: route.TenantGUID, Err: err}
	}
	route.BaseURL = normalized
	route.Origin = origin
	return route, nil
}

// FetchAllTenantsContext calls GET /api/tenant/my-tenants on the shared API.
func FetchAllTenantsContext(ctx context.Context, accessToken, baseURL string, insecure bool) ([]TenantInfo, error) {
	origin, err := security.Origin(baseURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/api/tenant/my-tenants", nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := tenantHTTPClient(origin, insecure).Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching tenants: %w", err)
	}
	defer resp.Body.Close()

	body, readErr := security.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("reading tenants: %w", readErr)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("my-tenants returned %d: %s", resp.StatusCode, string(body))
	}

	var tenants []TenantInfo
	if err := json.Unmarshal(body, &tenants); err != nil {
		return nil, fmt.Errorf("parsing tenants: %w", err)
	}
	return tenants, nil
}

// FetchTenantAPIDirectoryContext calls GET /api/tenant/api-directory on the shared API.
// This minimal self-only contract accepts a Local tenant API-key JWT and requires no
// tenant path parameter or tenant header; the tenant comes from the server's persisted
// credential binding. Resource-bound MCP tokens (and any TokenUse / McpUser JWT) are
// refused fail-closed and never replayed into REST.
func FetchTenantAPIDirectoryContext(ctx context.Context, accessToken, baseURL string, insecure bool) (*TenantAPIDirectory, error) {
	origin, err := security.Origin(baseURL)
	if err != nil {
		return nil, err
	}
	if res, isMCPOnly, _ := ParseMCPResourceBinding(accessToken); isMCPOnly {
		if res != nil {
			return nil, fmt.Errorf("refusing to replay resource-bound MCP token (%s) into REST /api/tenant/api-directory", res.URL())
		}
		return nil, fmt.Errorf("refusing to replay MCP-scoped token into REST /api/tenant/api-directory")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/api/tenant/api-directory", nil)
	if err != nil {
		return nil, fmt.Errorf("creating tenant API directory request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := tenantHTTPClient(origin, insecure).Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching tenant API directory: %w", err)
	}
	defer resp.Body.Close()

	body, readErr := security.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("reading tenant API directory: %w", readErr)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tenant API directory returned %d: %s", resp.StatusCode, string(body))
	}

	var dir TenantAPIDirectory
	if err := json.Unmarshal(body, &dir); err != nil {
		return nil, fmt.Errorf("parsing tenant API directory: %w", err)
	}
	return &dir, nil
}

// FetchTenantAPIDirectoryViaMCPContext calls MCP tool uteamup_tenant_api_directory_get
// with empty arguments ({}) on /mcp or /mcp/read-only at the shared origin.
// No tenant header is sent; the server derives the tenant from the persisted credential binding.
// Resource-bound MCP tokens are verified against the target origin and path before sending.
func FetchTenantAPIDirectoryViaMCPContext(ctx context.Context, accessToken, baseURL, mcpPath string, insecure bool) (*TenantAPIDirectory, error) {
	origin, err := security.Origin(baseURL)
	if err != nil {
		return nil, err
	}
	normalizedPath := strings.TrimRight(strings.TrimSpace(mcpPath), "/")
	if normalizedPath != "/mcp" && normalizedPath != "/mcp/read-only" {
		return nil, fmt.Errorf("unsupported MCP directory path %q", mcpPath)
	}
	if err := ValidateMCPTokenForTarget(accessToken, origin, normalizedPath); err != nil {
		return nil, err
	}

	reqBody, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      mcpTenantAPIDirectoryTool,
			"arguments": map[string]any{},
		},
	})
	if err != nil {
		return nil, fmt.Errorf("marshaling MCP directory request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+normalizedPath, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("creating MCP directory request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := tenantHTTPClient(origin, insecure).Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling MCP %s on %s: %w", mcpTenantAPIDirectoryTool, normalizedPath, err)
	}
	defer resp.Body.Close()

	body, readErr := security.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("reading MCP directory response: %w", readErr)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("MCP directory (%s) returned %d: %s", normalizedPath, resp.StatusCode, string(body))
	}

	rawPayload, err := extractMCPDirectoryPayload(resp.Header.Get("Content-Type"), body)
	if err != nil {
		return nil, err
	}
	var dir TenantAPIDirectory
	if err := json.Unmarshal(rawPayload, &dir); err != nil {
		return nil, fmt.Errorf("parsing MCP tenant API directory: %w", err)
	}
	return &dir, nil
}

func extractMCPDirectoryPayload(contentType string, body []byte) ([]byte, error) {
	payload := body
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
		var lastEvent []byte
		scanner := bufio.NewScanner(bytes.NewReader(body))
		var current strings.Builder
		flush := func() {
			if current.Len() == 0 {
				return
			}
			data := strings.TrimSpace(current.String())
			current.Reset()
			if data != "" && data != "[DONE]" && json.Valid([]byte(data)) {
				lastEvent = []byte(data)
			}
		}
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case strings.HasPrefix(line, "data: "):
				current.WriteString(strings.TrimPrefix(line, "data: "))
			case strings.HasPrefix(line, "data:"):
				current.WriteString(strings.TrimPrefix(line, "data:"))
			case line == "":
				flush()
			}
		}
		flush()
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("reading MCP directory SSE stream: %w", err)
		}
		if len(lastEvent) == 0 {
			return nil, fmt.Errorf("MCP directory SSE stream contained no JSON payload")
		}
		payload = lastEvent
	}

	var rpcResp struct {
		JSONRPC string          `json:"jsonrpc"`
		Result  json.RawMessage `json:"result,omitempty"`
		Error   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error,omitempty"`
	}
	if err := json.Unmarshal(payload, &rpcResp); err == nil && (rpcResp.JSONRPC == "2.0" || rpcResp.Error != nil || len(rpcResp.Result) > 0) {
		if rpcResp.Error != nil {
			return nil, fmt.Errorf("MCP directory JSON-RPC error (%d): %s", rpcResp.Error.Code, rpcResp.Error.Message)
		}
		payload = rpcResp.Result
	}

	var toolResult struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text,omitempty"`
		} `json:"content"`
		StructuredContent json.RawMessage `json:"structuredContent,omitempty"`
		IsError           bool            `json:"isError,omitempty"`
	}
	if err := json.Unmarshal(payload, &toolResult); err == nil && (len(toolResult.Content) > 0 || len(toolResult.StructuredContent) > 0 || toolResult.IsError) {
		if toolResult.IsError {
			for _, item := range toolResult.Content {
				if item.Type == "text" && strings.TrimSpace(item.Text) != "" {
					return nil, fmt.Errorf("MCP %s returned error: %s", mcpTenantAPIDirectoryTool, strings.TrimSpace(item.Text))
				}
			}
			return nil, fmt.Errorf("MCP %s returned an error", mcpTenantAPIDirectoryTool)
		}
		for _, item := range toolResult.Content {
			if item.Type == "text" && json.Valid([]byte(item.Text)) {
				return []byte(item.Text), nil
			}
		}
		if len(toolResult.StructuredContent) > 0 && json.Valid(toolResult.StructuredContent) {
			return toolResult.StructuredContent, nil
		}
		return nil, fmt.Errorf("MCP %s returned no JSON directory payload", mcpTenantAPIDirectoryTool)
	}

	if !json.Valid(payload) {
		return nil, fmt.Errorf("MCP %s returned invalid JSON", mcpTenantAPIDirectoryTool)
	}
	return payload, nil
}

func isValidTenantGUID(guid string) bool {
	trimmed := strings.TrimSpace(guid)
	return samlTenantGUID.MatchString(trimmed) && trimmed != "00000000-0000-0000-0000-000000000000"
}

func routeFromAPIDirectory(dir *TenantAPIDirectory, boundTenantGUID, requestedTenantGUID string) (*DedicatedRoute, error) {
	if dir == nil {
		return nil, fmt.Errorf("tenant API directory returned an empty response")
	}
	resolvedGUID := strings.TrimSpace(dir.TenantGUID)
	if !isValidTenantGUID(resolvedGUID) {
		return nil, fmt.Errorf("tenant API directory returned an invalid tenantGuid")
	}
	if boundTenantGUID != "" && !strings.EqualFold(boundTenantGUID, resolvedGUID) {
		return nil, fmt.Errorf("tenant API directory tenantGuid %s does not match authenticated API-key tenant binding %s", resolvedGUID, boundTenantGUID)
	}
	if requestedTenantGUID != "" && !strings.EqualFold(requestedTenantGUID, resolvedGUID) {
		return nil, fmt.Errorf("requested tenant %s conflicts with authenticated API-key tenant binding %s", requestedTenantGUID, resolvedGUID)
	}
	rawURL := ""
	if dir.DedicatedAPIURL != nil {
		rawURL = *dir.DedicatedAPIURL
	}
	return NewDedicatedRoute(resolvedGUID, dir.IsDedicatedAPIEnabled, rawURL)
}

// FetchProfileDirectoryContext calls GET /api/auth/profile on the shared API to read
// the default tenant's GUID and dedicatedApiUrl.
func FetchProfileDirectoryContext(ctx context.Context, accessToken, baseURL string, insecure bool) (*ProfileDirectory, error) {
	origin, err := security.Origin(baseURL)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/api/auth/profile", nil)
	if err != nil {
		return nil, fmt.Errorf("creating profile request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")

	resp, err := tenantHTTPClient(origin, insecure).Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching profile directory: %w", err)
	}
	defer resp.Body.Close()

	body, readErr := security.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("reading profile directory: %w", readErr)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("auth profile returned %d: %s", resp.StatusCode, string(body))
	}

	var profile ProfileDirectory
	if err := json.Unmarshal(body, &profile); err != nil {
		return nil, fmt.Errorf("parsing profile directory: %w", err)
	}
	return &profile, nil
}

// PlatformAPIKeyRoute returns the shared route for a platform API-key token, or
// nil for other sessions. The issuer uses the credential GUID as the subject
// suffix for platform keys and the bound tenant GUID for tenant keys.
// These claims only select a route. The backend authenticates and authorizes
// each request.
func PlatformAPIKeyRoute(token *TokenData) (*DedicatedRoute, error) {
	if token == nil {
		return nil, nil
	}
	claims, err := readAccessTokenMetadata(token.AccessToken)
	if err != nil || claims.AuthType != "ApiKey" || !isValidTenantGUID(claims.APIKeyGUID) ||
		!strings.EqualFold(claims.Sub, "apikey-"+claims.APIKeyGUID) ||
		strings.EqualFold(claims.APIKeyGUID, claims.TenantGUID) {
		return nil, nil
	}
	if !isValidTenantGUID(claims.TenantGUID) {
		return nil, fmt.Errorf("platform API-key token has no valid default TenantGuid claim")
	}
	tenantGUID, err := BoundTenantGUID(token)
	if err != nil {
		return nil, err
	}
	return NewDedicatedRoute(tenantGUID, false, "")
}

// ResolveTenantDedicatedRoute returns the validated route for a session.
//
// Authority rules:
//   - Platform API keys use the shared origin with their token's default tenant.
//   - Tenant API-key sessions use the minimal self-only UTE-2973 contract:
//     REST GET /api/tenant/api-directory for Local API-key JWTs (no tenant param/header),
//     or MCP tool uteamup_tenant_api_directory_get ({}) on /mcp or /mcp/read-only for
//     resource-bound MCP JWTs (never replaying an MCP JWT into REST). Conflicting tenant
//     hints are denied fail-closed.
//   - User sessions query GET /api/tenant/my-tenants on the shared API, and fall back to
//     GET /api/auth/profile only when the profile's defaultTenantGuid matches tenantGUID.
//   - Only an explicitly enabled tenant with a validated HTTPS URL resolves to a
//     dedicated target. An enabled tenant with a null, empty, or malformed URL fails closed.
func ResolveTenantDedicatedRoute(ctx context.Context, token *TokenData, sharedBaseURL, tenantGUID string, insecure bool) (*DedicatedRoute, error) {
	if token == nil || token.AccessToken == "" {
		return nil, fmt.Errorf("authenticated session is required to resolve tenant directory")
	}
	origin, err := security.Origin(sharedBaseURL)
	if err != nil {
		return nil, err
	}

	if route, err := PlatformAPIKeyRoute(token); route != nil || err != nil {
		return route, err
	}

	// Neither directory endpoint tells a portal customer about dedicated routing, so their
	// requests use the shared origin they signed in at.
	if portal := ReadPortalIdentity(token); portal.IsCustomer {
		return NewDedicatedRoute(portal.TenantGUID, false, "")
	}

	requestedGUID := strings.TrimSpace(tenantGUID)

	if IsAPIKeyPrincipal(token) {
		boundGUID, hintErr := ValidateCredentialTenantHint(token, requestedGUID)
		if hintErr != nil {
			return nil, hintErr
		}

		var dir *TenantAPIDirectory
		if mcpRes, isMCPOnly, bindErr := ParseMCPResourceBinding(token.AccessToken); isMCPOnly {
			if bindErr != nil {
				return nil, bindErr
			}
			dir, err = FetchTenantAPIDirectoryViaMCPContext(ctx, token.AccessToken, origin, mcpRes.Path, insecure)
		} else {
			dir, err = FetchTenantAPIDirectoryContext(ctx, token.AccessToken, origin, insecure)
		}
		if err != nil {
			return nil, err
		}
		return routeFromAPIDirectory(dir, boundGUID, requestedGUID)
	}

	targetGUID := requestedGUID
	if targetGUID == "" {
		targetGUID = strings.TrimSpace(token.TenantGUID)
	}

	tenants, myTenantsErr := FetchAllTenantsContext(ctx, token.AccessToken, origin, insecure)
	if myTenantsErr == nil {
		if targetGUID != "" {
			for _, t := range tenants {
				if strings.EqualFold(t.GUID, targetGUID) {
					return NewDedicatedRoute(t.GUID, t.IsDedicatedAPIEnabled, t.DedicatedAPIURL)
				}
			}
			return nil, fmt.Errorf("tenant %s was not found in your tenant directory", targetGUID)
		}
		if len(tenants) == 0 {
			return &DedicatedRoute{}, nil
		}
		selected := tenants[0]
		return NewDedicatedRoute(selected.GUID, selected.IsDedicatedAPIEnabled, selected.DedicatedAPIURL)
	}

	// Fallback to GET /api/auth/profile for default-tenant bootstrap (e.g. when only
	// the profile directory endpoint is available). Never apply defaultTenantGuid's URL
	// to a different requested tenant.
	profile, profileErr := FetchProfileDirectoryContext(ctx, token.AccessToken, origin, insecure)
	if profileErr != nil {
		return nil, fmt.Errorf("refreshing tenant directory failed (%v; profile fallback: %v)", myTenantsErr, profileErr)
	}
	if targetGUID != "" {
		profileGUID := strings.TrimSpace(profile.DefaultTenantGUID)
		matchesProfile := profileGUID != "" && strings.EqualFold(profileGUID, targetGUID)
		matchesDefaultWithoutGUID := profileGUID == "" && strings.EqualFold(targetGUID, strings.TrimSpace(token.TenantGUID))
		if !matchesProfile && !matchesDefaultWithoutGUID {
			return nil, fmt.Errorf("tenant directory unavailable for tenant %s: %w", targetGUID, myTenantsErr)
		}
	}
	resolvedGUID := targetGUID
	if resolvedGUID == "" {
		resolvedGUID = strings.TrimSpace(profile.DefaultTenantGUID)
	}
	rawURL := strings.TrimSpace(profile.DedicatedAPIURL)
	if rawURL == "" {
		return &DedicatedRoute{TenantGUID: resolvedGUID, Enabled: false}, nil
	}
	return NewDedicatedRoute(resolvedGUID, true, rawURL)
}

// ClearCachedDedicatedRoute removes any cached dedicated API route from token.json
// without discarding credentials. Used before account/profile changes so stale
// dedicated origins are never reused.
func ClearCachedDedicatedRoute() error {
	token, err := LoadToken()
	if err != nil || token == nil {
		return err
	}
	if !token.DedicatedAPIEnabled && token.DedicatedAPIURL == "" && token.DedicatedTenantGUID == "" && !token.DedicatedResolved {
		return nil
	}
	token.ClearDedicatedRoute()
	return SaveToken(token)
}

// ClearCachedDedicatedRouteIfMismatched clears cached dedicated routing in token.json
// whenever the saved token no longer matches the newly selected profile or shared origin.
func ClearCachedDedicatedRouteIfMismatched(baseURL, profile string) error {
	token, err := LoadToken()
	if err != nil || token == nil {
		return err
	}
	if token.ValidateBinding(baseURL, profile) == nil {
		return nil
	}
	if !token.DedicatedAPIEnabled && token.DedicatedAPIURL == "" && token.DedicatedTenantGUID == "" && !token.DedicatedResolved {
		return nil
	}
	token.ClearDedicatedRoute()
	return SaveToken(token)
}
