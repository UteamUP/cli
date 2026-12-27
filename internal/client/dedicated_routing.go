package client

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/uteamup/cli/internal/auth"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

type requestTarget struct {
	baseURL    string
	origin     string
	dedicated  bool
	tenantGUID string
}

type cachedDedicatedRoute struct {
	apiOrigin   string
	profile     string
	accessToken string
	tenantGUID  string
	route       *auth.DedicatedRoute
}

// WithDirectoryDiscovery opts the client into resolving the selected tenant's
// dedicated API route from the shared directory when the cached token has not yet
// recorded a routing decision.
func (c *APIClient) WithDirectoryDiscovery(enabled bool) *APIClient {
	c.autoDiscover = enabled
	return c
}

// ClearDedicatedRouteCache discards any in-memory dedicated API routing state held
// by this client.
func (c *APIClient) ClearDedicatedRouteCache() {
	c.mu.Lock()
	c.resolvedRoute = nil
	c.mu.Unlock()
}

func (c *APIClient) httpClientForOrigin(targetOrigin string) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// --insecure is honoured for loopback only. Against a remote host the request is
	// ignored rather than refused, so an existing habit does not break the command — it
	// just stops disabling verification where an interceptor could read the bearer token.
	if auth.SkipTLSVerifyFor(targetOrigin, c.insecure) {
		transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true} //nolint:gosec // loopback-only, see auth.SkipTLSVerifyFor
	}
	return &http.Client{
		Transport:     security.Transport{Base: transport, Origin: targetOrigin},
		Timeout:       c.timeout,
		CheckRedirect: security.Redirect,
	}
}

func (c *APIClient) nextRequestID() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requestID++
	return c.requestID
}

func isSharedAuthorityPath(endpointPath string) bool {
	p := strings.ToLower(strings.TrimSpace(endpointPath))
	if idx := strings.IndexByte(p, '?'); idx >= 0 {
		p = p[:idx]
	}
	p = strings.TrimRight(p, "/")
	if p == "/api/auth" || strings.HasPrefix(p, "/api/auth/") {
		return true
	}
	if p == "/api/tenant/my-tenants" || p == "/api/tenant/api-directory" {
		return true
	}
	// The platform Bugs & Features queue owns every report, including its status,
	// comments and attachments, even when a dedicated tenant is selected. Tenant
	// and auth headers still apply.
	if p == "/api/bugsandfeatures" || strings.HasPrefix(p, "/api/bugsandfeatures/") {
		return true
	}
	if p == "/oauth" || strings.HasPrefix(p, "/oauth/") {
		return true
	}
	return false
}

// ensureRESTTokenAllowed refuses to replay an MCP-resource-bound JWT (/mcp or
// /mcp/read-only), TokenUse-marked token, or linked McpUser token into REST endpoints.
func ensureRESTTokenAllowed(token *auth.TokenData, endpointPath string) error {
	if token == nil {
		return nil
	}
	if res, isMCPOnly, _ := auth.ParseMCPResourceBinding(token.AccessToken); isMCPOnly {
		if res != nil {
			return clierrors.NewAuthError(
				fmt.Sprintf("refusing to replay resource-bound MCP token (%s) into REST %s; authenticate with a REST API-key or user session", res.URL(), endpointPath),
				nil,
			)
		}
		return clierrors.NewAuthError(
			fmt.Sprintf("refusing to replay MCP-scoped token into REST %s; authenticate with a REST API-key or user session", endpointPath),
			nil,
		)
	}
	return nil
}

func (c *APIClient) cachedRouteFor(apiOrigin, accessToken, tenantGUID string) (*auth.DedicatedRoute, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.resolvedRoute == nil {
		return nil, false
	}
	if c.resolvedRoute.apiOrigin != apiOrigin ||
		c.resolvedRoute.profile != c.profile ||
		c.resolvedRoute.accessToken != accessToken ||
		!strings.EqualFold(c.resolvedRoute.tenantGUID, tenantGUID) {
		// Identity, profile, shared origin, or tenant changed — clear stale cache immediately.
		c.resolvedRoute = nil
		return nil, false
	}
	cp := *c.resolvedRoute.route
	return &cp, true
}

func (c *APIClient) setCachedRoute(apiOrigin, accessToken, tenantGUID string, route *auth.DedicatedRoute) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if route == nil {
		c.resolvedRoute = nil
		return
	}
	cp := *route
	c.resolvedRoute = &cachedDedicatedRoute{
		apiOrigin:   apiOrigin,
		profile:     c.profile,
		accessToken: accessToken,
		tenantGUID:  tenantGUID,
		route:       &cp,
	}
}

func (c *APIClient) sharedTarget(sharedOrigin, tenantGUID string) requestTarget {
	return requestTarget{
		baseURL:    c.baseURL,
		origin:     sharedOrigin,
		dedicated:  false,
		tenantGUID: tenantGUID,
	}
}

func (c *APIClient) resolveRequestTarget(ctx context.Context, token *auth.TokenData, endpointPath string) (requestTarget, error) {
	sharedOrigin, err := security.Origin(c.baseURL)
	if err != nil {
		return requestTarget{}, err
	}
	trimmedPath := strings.TrimRight(strings.TrimSpace(endpointPath), "/")
	if auth.IsMCPOnlyToken(token.AccessToken) ||
		(auth.IsAPIKeyPrincipal(token) && strings.EqualFold(trimmedPath, "/api/tenant/api-directory")) {
		if _, hintErr := auth.ValidateCredentialTenantHint(token, c.tenant); hintErr != nil {
			return requestTarget{}, hintErr
		}
	}
	effectiveTenant := strings.TrimSpace(c.tenantGUID(token))
	// Platform keys stay on their bound shared origin even if a saved route
	// points to a dedicated API. The server validates any tenant override.
	if route, err := auth.PlatformAPIKeyRoute(token); route != nil || err != nil {
		if err != nil {
			return requestTarget{}, err
		}
		if effectiveTenant == "" {
			effectiveTenant = route.TenantGUID
		}
		return c.sharedTarget(sharedOrigin, effectiveTenant), nil
	}
	if isSharedAuthorityPath(endpointPath) {
		return c.sharedTarget(sharedOrigin, effectiveTenant), nil
	}

	if cached, ok := c.cachedRouteFor(sharedOrigin, token.AccessToken, effectiveTenant); ok {
		return c.targetFromResolvedRoute(ctx, token, sharedOrigin, effectiveTenant, cached)
	}

	// If the token carries a dedicated decision for a DIFFERENT tenant, never reuse it.
	// Clear any stale state and query the authoritative shared directory for the active tenant.
	cachedTenant := strings.TrimSpace(token.DedicatedTenantGUID)
	if cachedTenant == "" {
		cachedTenant = strings.TrimSpace(token.TenantGUID)
	}
	if (token.DedicatedResolved || token.DedicatedAPIEnabled) && cachedTenant != "" && effectiveTenant != "" && !strings.EqualFold(cachedTenant, effectiveTenant) {
		c.ClearDedicatedRouteCache()
		route, err := c.refreshDirectory(ctx, token, sharedOrigin, effectiveTenant)
		if err != nil {
			return requestTarget{}, err
		}
		return c.targetFromDirectoryRoute(sharedOrigin, effectiveTenant, route)
	}

	// If dedicated routing is marked enabled on the token, validate it strictly; never fall back
	// to the shared API on an invalid URL without an authoritative directory check saying disabled.
	if token.DedicatedAPIEnabled {
		normalized, origin, urlErr := security.ValidateDedicatedAPIURL(token.DedicatedAPIURL)
		if urlErr == nil {
			route := &auth.DedicatedRoute{
				TenantGUID: effectiveTenant,
				Enabled:    true,
				BaseURL:    normalized,
				Origin:     origin,
			}
			c.setCachedRoute(sharedOrigin, token.AccessToken, effectiveTenant, route)
			return requestTarget{
				baseURL:    normalized,
				origin:     origin,
				dedicated:  true,
				tenantGUID: effectiveTenant,
			}, nil
		}
		// Stored dedicated URL is missing or malformed — refresh authoritative directory at shared API.
		route, refreshErr := c.refreshDirectory(ctx, token, sharedOrigin, effectiveTenant)
		if refreshErr != nil {
			return requestTarget{}, refreshErr
		}
		return c.targetFromDirectoryRoute(sharedOrigin, effectiveTenant, route)
	}

	if c.autoDiscover && !token.DedicatedResolved && (effectiveTenant != "" || auth.IsAPIKeyPrincipal(token)) {
		route, refreshErr := c.refreshDirectory(ctx, token, sharedOrigin, effectiveTenant)
		if refreshErr != nil {
			return requestTarget{}, refreshErr
		}
		resolvedTenant := effectiveTenant
		if resolvedTenant == "" && route != nil {
			resolvedTenant = route.TenantGUID
		}
		return c.targetFromDirectoryRoute(sharedOrigin, resolvedTenant, route)
	}

	return c.sharedTarget(sharedOrigin, effectiveTenant), nil
}

func (c *APIClient) targetFromResolvedRoute(ctx context.Context, token *auth.TokenData, sharedOrigin, tenantGUID string, route *auth.DedicatedRoute) (requestTarget, error) {
	if !route.Enabled {
		return c.sharedTarget(sharedOrigin, tenantGUID), nil
	}
	normalized, origin, err := security.ValidateDedicatedAPIURL(route.BaseURL)
	if err != nil {
		refreshed, refreshErr := c.refreshDirectory(ctx, token, sharedOrigin, tenantGUID)
		if refreshErr != nil {
			return requestTarget{}, refreshErr
		}
		return c.targetFromDirectoryRoute(sharedOrigin, tenantGUID, refreshed)
	}
	return requestTarget{
		baseURL:    normalized,
		origin:     origin,
		dedicated:  true,
		tenantGUID: tenantGUID,
	}, nil
}

func (c *APIClient) targetFromDirectoryRoute(sharedOrigin, tenantGUID string, route *auth.DedicatedRoute) (requestTarget, error) {
	if route == nil || !route.Enabled {
		return c.sharedTarget(sharedOrigin, tenantGUID), nil
	}
	normalized, origin, err := security.ValidateDedicatedAPIURL(route.BaseURL)
	if err != nil {
		return requestTarget{}, &auth.DedicatedAPIURLError{TenantGUID: tenantGUID, Err: err}
	}
	return requestTarget{
		baseURL:    normalized,
		origin:     origin,
		dedicated:  true,
		tenantGUID: tenantGUID,
	}, nil
}

func (c *APIClient) refreshDirectory(ctx context.Context, token *auth.TokenData, sharedOrigin, tenantGUID string) (*auth.DedicatedRoute, error) {
	route, err := auth.ResolveTenantDedicatedRoute(ctx, token, sharedOrigin, tenantGUID, c.insecure)
	cacheTenant := tenantGUID
	if cacheTenant == "" && route != nil {
		cacheTenant = route.TenantGUID
	}
	if err != nil {
		var urlErr *auth.DedicatedAPIURLError
		if errors.As(err, &urlErr) && route != nil {
			c.setCachedRoute(sharedOrigin, token.AccessToken, cacheTenant, route)
			c.persistDedicatedRouteIfSessionTenant(token, cacheTenant, route)
		}
		return nil, err
	}
	c.setCachedRoute(sharedOrigin, token.AccessToken, cacheTenant, route)
	c.persistDedicatedRouteIfSessionTenant(token, cacheTenant, route)
	return route, nil
}

// persistDedicatedRouteIfSessionTenant updates token.json only when the resolved tenant
// is the token's own active tenant (not a one-off UTEAMUP_TENANT_GUID / WithTenant override).
func (c *APIClient) persistDedicatedRouteIfSessionTenant(token *auth.TokenData, tenantGUID string, route *auth.DedicatedRoute) {
	if token == nil || route == nil {
		return
	}
	if c.tenant != "" && token.TenantGUID != "" && !strings.EqualFold(c.tenant, token.TenantGUID) {
		return
	}
	if token.TenantGUID != "" && tenantGUID != "" && !strings.EqualFold(token.TenantGUID, tenantGUID) {
		return
	}
	stored, err := auth.LoadToken()
	if err != nil || stored == nil {
		return
	}
	if stored.AccessToken != token.AccessToken || stored.APIOrigin != token.APIOrigin || stored.Profile != token.Profile {
		return
	}
	if stored.TenantGUID == "" && route.TenantGUID != "" {
		stored.TenantGUID = route.TenantGUID
	}
	stored.DedicatedTenantGUID = route.TenantGUID
	stored.DedicatedResolved = true
	stored.DedicatedAPIEnabled = route.Enabled
	stored.DedicatedAPIURL = route.BaseURL
	if err := auth.SaveToken(stored); err != nil && c.logger != nil {
		c.logger.Warn("could not persist updated dedicated API route: %v", err)
	}
}

func isDedicatedEndpointFailure(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	var authErr *clierrors.AuthError
	if errors.As(err, &authErr) {
		return false
	}
	var apiErr *clierrors.APIError
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode >= http.StatusInternalServerError
	}
	var urlErr *auth.DedicatedAPIURLError
	return !errors.As(err, &urlErr)
}

func canRetryAfterRouteRefresh(method, endpointPath string, extraHeaders map[string]string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	case http.MethodPost:
		return (endpointPath == "/api/inventoryai/analyze-photo" || endpointPath == "/api/inventoryai/analyze-video") &&
			idempotencyGUID.MatchString(extraHeaders["Idempotency-Key"])
	default:
		return false
	}
}

// handleDedicatedFailure runs when a request sent to a dedicated API fails with a
// connectivity or 5xx availability error. It refreshes the authoritative directory at
// the shared API:
//   - If the directory still declares dedicated enabled on the same origin, it returns
//     a recoverable error and NEVER falls back to the shared API.
//   - If the directory points to a new valid dedicated origin, it updates the cache and
//     allows one retry for safe/deduplicated requests (or asks the user to retry).
//   - Only when the authoritative directory declares dedicated disabled/absent does it
//     clear the cached dedicated origin and allow returning data calls to the shared origin.
func (c *APIClient) handleDedicatedFailure(
	ctx context.Context,
	token *auth.TokenData,
	failedTarget requestTarget,
	method string,
	endpointPath string,
	extraHeaders map[string]string,
	reqErr error,
) (*requestTarget, error) {
	if !failedTarget.dedicated || !isDedicatedEndpointFailure(reqErr) {
		return nil, reqErr
	}
	sharedOrigin, originErr := security.Origin(c.baseURL)
	if originErr != nil {
		return nil, reqErr
	}

	c.ClearDedicatedRouteCache()
	refreshed, refreshErr := c.refreshDirectory(ctx, token, sharedOrigin, failedTarget.tenantGUID)
	if refreshErr != nil {
		var urlErr *auth.DedicatedAPIURLError
		if errors.As(refreshErr, &urlErr) {
			return nil, refreshErr
		}
		return nil, fmt.Errorf(
			"dedicated API (%s) is unavailable (%v), and refreshing the tenant directory at %s failed (%w); retry once connectivity is restored (refusing to fall back to the shared API)",
			failedTarget.origin, reqErr, sharedOrigin, refreshErr,
		)
	}

	if refreshed.Enabled {
		newTarget, targetErr := c.targetFromDirectoryRoute(sharedOrigin, failedTarget.tenantGUID, refreshed)
		if targetErr != nil {
			return nil, targetErr
		}
		if newTarget.baseURL != failedTarget.baseURL {
			if canRetryAfterRouteRefresh(method, endpointPath, extraHeaders) {
				if c.logger != nil {
					c.logger.Warn("dedicated API origin updated from %s to %s; retrying request", failedTarget.origin, newTarget.origin)
				}
				return &newTarget, nil
			}
			return nil, fmt.Errorf(
				"dedicated API (%s) failed (%w); tenant directory updated the dedicated endpoint to %s — retry your command",
				failedTarget.origin, reqErr, newTarget.origin,
			)
		}
		return nil, fmt.Errorf(
			"dedicated API (%s) is unavailable (%w); tenant directory confirms dedicated routing is still enabled for tenant %s — retry when the dedicated API is reachable (refusing to fall back to the shared API)",
			failedTarget.origin, reqErr, failedTarget.tenantGUID,
		)
	}

	// Authoritative directory confirms dedicated routing is now disabled/absent.
	sharedTarget := c.sharedTarget(sharedOrigin, failedTarget.tenantGUID)
	if canRetryAfterRouteRefresh(method, endpointPath, extraHeaders) {
		if c.logger != nil {
			c.logger.Warn("dedicated API (%s) disabled in directory; retrying request against shared API %s", failedTarget.origin, sharedOrigin)
		}
		return &sharedTarget, nil
	}
	return nil, fmt.Errorf(
		"dedicated API (%s) is unavailable (%w); tenant directory now routes tenant %s to the shared API — retry your command",
		failedTarget.origin, reqErr, failedTarget.tenantGUID,
	)
}
