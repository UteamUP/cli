package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/uteamup/cli/internal/security"
)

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

// FetchTenantByGUIDContext calls GET /api/tenant/{guid} on the shared API.
// Unlike /api/tenant/my-tenants, this endpoint accepts both user sessions and API-key
// operational identities bound to the requested tenant.
func FetchTenantByGUIDContext(ctx context.Context, accessToken, baseURL, tenantGUID string, insecure bool) (*TenantInfo, error) {
	origin, err := security.Origin(baseURL)
	if err != nil {
		return nil, err
	}
	tenantGUID = strings.TrimSpace(tenantGUID)
	if !samlTenantGUID.MatchString(tenantGUID) || tenantGUID == "00000000-0000-0000-0000-000000000000" {
		return nil, fmt.Errorf("valid tenant GUID is required to resolve tenant directory")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/api/tenant/"+url.PathEscape(tenantGUID), nil)
	if err != nil {
		return nil, fmt.Errorf("creating tenant request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Tenant-Guid", tenantGUID)

	resp, err := tenantHTTPClient(origin, insecure).Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching tenant %s: %w", tenantGUID, err)
	}
	defer resp.Body.Close()

	body, readErr := security.ReadAll(resp.Body)
	if readErr != nil {
		return nil, fmt.Errorf("reading tenant %s: %w", tenantGUID, readErr)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tenant directory returned %d: %s", resp.StatusCode, string(body))
	}

	var tenant TenantInfo
	if err := json.Unmarshal(body, &tenant); err != nil {
		return nil, fmt.Errorf("parsing tenant %s: %w", tenantGUID, err)
	}
	if tenant.GUID == "" {
		tenant.GUID = tenantGUID
	}
	return &tenant, nil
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

// ResolveTenantDedicatedRoute queries the authoritative shared API directory for
// tenantGUID and returns its validated DedicatedRoute.
//
// Authority rules:
//   - API-key sessions query GET /api/tenant/{guid} on the shared API (never /my-tenants).
//   - User sessions query GET /api/tenant/my-tenants on the shared API, and fall back to
//     GET /api/auth/profile only when the profile's defaultTenantGuid matches tenantGUID.
//   - Only an explicitly enabled tenant with a validated HTTPS URL resolves to a
//     dedicated target. An enabled tenant with a missing or malformed URL fails closed.
func ResolveTenantDedicatedRoute(ctx context.Context, token *TokenData, sharedBaseURL, tenantGUID string, insecure bool) (*DedicatedRoute, error) {
	if token == nil || token.AccessToken == "" {
		return nil, fmt.Errorf("authenticated session is required to resolve tenant directory")
	}
	origin, err := security.Origin(sharedBaseURL)
	if err != nil {
		return nil, err
	}

	targetGUID := strings.TrimSpace(tenantGUID)
	if targetGUID == "" {
		targetGUID = strings.TrimSpace(token.TenantGUID)
	}

	if token.AuthMethod == "apikey" {
		tenant, err := FetchTenantByGUIDContext(ctx, token.AccessToken, origin, targetGUID, insecure)
		if err != nil {
			return nil, err
		}
		return NewDedicatedRoute(tenant.GUID, tenant.IsDedicatedAPIEnabled, tenant.DedicatedAPIURL)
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
