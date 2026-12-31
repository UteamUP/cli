package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

// RefreshSession renews a password, SAML or browser session with its refresh token, so a signed-in
// user is not sent back to "uteamup login" each time the access token expires.
//
// The server rotates refresh tokens: the old one stops working once it is used, so both
// values are replaced. On any failure the token is left untouched.
func (a *Client) RefreshSession(token *TokenData) error {
	return a.refreshSession(context.Background(), token)
}

func (a *Client) refreshSession(ctx context.Context, token *TokenData) error {
	if token == nil || !token.IsUserSession() || token.RefreshToken == "" {
		return clierrors.NewAuthError("this session cannot be renewed; sign in again", nil)
	}

	body, err := json.Marshal(map[string]string{"refreshToken": token.RefreshToken})
	if err != nil {
		return clierrors.NewAuthError("creating session renewal request", err)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", a.baseURL+"/api/auth/refresh-token", bytes.NewReader(body))
	if err != nil {
		return clierrors.NewAuthError("creating session renewal request", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient().Do(req)
	if err != nil {
		return clierrors.NewAuthError("session renewal request failed", err)
	}
	defer resp.Body.Close()

	respBody, _ := security.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return clierrors.NewAuthError(fmt.Sprintf("session renewal failed with status %d", resp.StatusCode), nil)
	}

	var renewed struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	if err := json.Unmarshal(respBody, &renewed); err != nil || renewed.AccessToken == "" {
		return clierrors.NewAuthError("parsing session renewal response", err)
	}
	expiresAt, err := accessTokenExpiry(renewed.AccessToken)
	if err != nil {
		return clierrors.NewAuthError("reading the renewed session's expiry", err)
	}

	token.AccessToken = renewed.AccessToken
	if renewed.RefreshToken != "" {
		token.RefreshToken = renewed.RefreshToken
	}
	token.ExpiresAt = expiresAt
	return nil
}

type jwtAudience []string

func (a *jwtAudience) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*a = nil
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		if single != "" {
			*a = []string{single}
		}
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err == nil {
		*a = list
		return nil
	}
	return fmt.Errorf("invalid jwt aud claim")
}

type accessTokenMetadata struct {
	Exp        int64       `json:"exp"`
	Sub        string      `json:"sub"`
	TenantGUID string      `json:"TenantGuid"`
	APIKeyGUID string      `json:"ApiKeyGuid"`
	Aud        jwtAudience `json:"aud"`
	TokenUse   string      `json:"TokenUse"`
	AuthType   string      `json:"AuthType"`
	// Portal claims, present only on a customer's session.
	PrincipalType    string `json:"principal_type"`
	PortalTenantGUID string `json:"tenant_guid"`
}

// MCPResource represents the exact per-origin MCP endpoint ("/mcp" or "/mcp/read-only")
// carried by a resource-bound MCP JWT.
type MCPResource struct {
	Origin string
	Path   string
}

// URL returns the canonical resource URL (<origin><path>).
func (r MCPResource) URL() string {
	return r.Origin + r.Path
}

// Token metadata supplies expiry and routing hints, never authority. The backend validates
// the token signature, tenant binding, audience and permissions independently on every request.
func readAccessTokenMetadata(jwt string) (accessTokenMetadata, error) {
	var claims accessTokenMetadata
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return claims, fmt.Errorf("access token is not a JWT")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return claims, fmt.Errorf("decoding access token payload: %w", err)
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return claims, fmt.Errorf("parsing access token payload: %w", err)
	}
	return claims, nil
}

func looksLikeMCPAudience(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if u, err := url.Parse(trimmed); err == nil && u.Scheme != "" && u.Host != "" {
		cleanPath := strings.ToLower(strings.TrimRight(u.Path, "/"))
		return cleanPath == "/mcp" || cleanPath == "/mcp/read-only"
	}
	lower := strings.ToLower(strings.TrimRight(trimmed, "/"))
	return strings.HasSuffix(lower, "/mcp") || strings.HasSuffix(lower, "/mcp/read-only")
}

func parseMCPResourceURL(raw string) (MCPResource, error) {
	trimmed := strings.TrimSpace(raw)
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return MCPResource{}, fmt.Errorf("invalid MCP resource audience %q", raw)
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return MCPResource{}, fmt.Errorf("MCP resource audience %q must not contain credentials, query, or fragment", raw)
	}
	origin, err := security.Origin(u.Scheme + "://" + u.Host)
	if err != nil {
		return MCPResource{}, fmt.Errorf("MCP resource audience %q has invalid origin: %w", raw, err)
	}
	cleanPath := strings.ToLower(strings.TrimRight(u.Path, "/"))
	switch cleanPath {
	case "/mcp":
		return MCPResource{Origin: origin, Path: "/mcp"}, nil
	case "/mcp/read-only":
		return MCPResource{Origin: origin, Path: "/mcp/read-only"}, nil
	default:
		return MCPResource{}, fmt.Errorf("audience %q is not a supported MCP resource endpoint", raw)
	}
}

// ParseMCPResourceBinding inspects jwt for MCP-scoped markers (TokenUse, AuthType == "McpUser",
// or /mcp / /mcp/read-only aud claims).
//
// Return values:
//   - isMCPOnly == false: normal REST/user JWT (not restricted to an MCP resource).
//   - isMCPOnly == true, err == nil: strictly resource-bound to the single returned *MCPResource.
//   - isMCPOnly == true, err != nil: MCP-scoped or ambiguous/malformed MCP audience; callers must fail closed.
func ParseMCPResourceBinding(jwt string) (*MCPResource, bool, error) {
	claims, err := readAccessTokenMetadata(jwt)
	if err != nil {
		return nil, false, nil
	}

	explicitNonREST := strings.TrimSpace(claims.TokenUse) != "" ||
		strings.EqualFold(strings.TrimSpace(claims.AuthType), "McpUser")

	hasMCPAud := false
	for _, rawAud := range claims.Aud {
		if looksLikeMCPAudience(rawAud) {
			hasMCPAud = true
			break
		}
	}
	if !explicitNonREST && !hasMCPAud {
		return nil, false, nil
	}

	var bound *MCPResource
	for _, rawAud := range claims.Aud {
		if strings.TrimSpace(rawAud) == "" {
			continue
		}
		res, parseErr := parseMCPResourceURL(rawAud)
		if parseErr != nil {
			return nil, true, parseErr
		}
		if bound == nil {
			cp := res
			bound = &cp
			continue
		}
		if !strings.EqualFold(bound.Origin, res.Origin) || bound.Path != res.Path {
			return nil, true, fmt.Errorf("MCP token carries ambiguous multi-resource audiences (%s and %s)", bound.URL(), res.URL())
		}
	}
	if bound == nil {
		return nil, true, fmt.Errorf("MCP-scoped token is missing a valid per-origin /mcp or /mcp/read-only resource audience")
	}
	return bound, true, nil
}

// IsMCPOnlyToken reports whether jwt is restricted to MCP (via TokenUse, AuthType == "McpUser",
// or an MCP resource aud claim) and must never be replayed into REST endpoints.
func IsMCPOnlyToken(jwt string) bool {
	_, isMCPOnly, _ := ParseMCPResourceBinding(jwt)
	return isMCPOnly
}

// MCPResourcePath reports whether jwt is strictly resource-bound to a single MCP endpoint
// ("/mcp" or "/mcp/read-only") via its aud claim, and returns that MCP path.
// Resource-bound MCP tokens must never be replayed into REST endpoints.
func MCPResourcePath(jwt string) (string, bool) {
	res, isMCPOnly, err := ParseMCPResourceBinding(jwt)
	if !isMCPOnly || err != nil || res == nil {
		return "", false
	}
	return res.Path, true
}

// ValidateMCPTokenForTarget enforces per-origin and per-path MCP resource audience binding
// before sending jwt to targetBaseURL + mcpPath.
//
// Normal Local REST API-key JWTs (without TokenUse, AuthType=="McpUser", or MCP aud) are allowed.
// Resource-bound MCP tokens are allowed ONLY when their aud origin and path exactly match
// targetBaseURL and mcpPath; cross-origin or cross-resource replay fails closed.
func ValidateMCPTokenForTarget(jwt, targetBaseURL, mcpPath string) error {
	res, isMCPOnly, err := ParseMCPResourceBinding(jwt)
	if !isMCPOnly {
		return nil
	}
	if err != nil {
		return clierrors.NewAuthError(err.Error(), nil)
	}
	targetOrigin, originErr := security.Origin(targetBaseURL)
	if originErr != nil {
		return originErr
	}
	normalizedPath := strings.TrimRight(strings.TrimSpace(mcpPath), "/")
	if !strings.EqualFold(res.Origin, targetOrigin) || res.Path != normalizedPath {
		return clierrors.NewAuthError(
			fmt.Sprintf(
				"refusing to replay resource-bound MCP token (%s) to %s%s; authenticate with a token issued for %s%s or use \"ut login --api-key-auth\"",
				res.URL(), targetOrigin, normalizedPath, targetOrigin, normalizedPath,
			),
			nil,
		)
	}
	return nil
}

// BoundTenantGUID resolves and validates the persisted tenant GUID bound to an API-key or
// MCP-scoped session across token.TenantGUID and the JWT's TenantGuid claim.
func BoundTenantGUID(token *TokenData) (string, error) {
	if token == nil {
		return "", nil
	}
	boundGUID := strings.TrimSpace(token.TenantGUID)
	if claims, claimsErr := readAccessTokenMetadata(token.AccessToken); claimsErr == nil {
		claimGUID := strings.TrimSpace(claims.TenantGUID)
		if claimGUID != "" {
			if !isValidTenantGUID(claimGUID) {
				return "", fmt.Errorf("API-key token carries an invalid TenantGuid claim")
			}
			if boundGUID != "" && !strings.EqualFold(boundGUID, claimGUID) {
				return "", fmt.Errorf("cached tenant %s conflicts with API-key token binding %s", boundGUID, claimGUID)
			}
			boundGUID = claimGUID
		}
	}
	return boundGUID, nil
}

// ValidateCredentialTenantHint verifies that an optional caller-supplied tenant hint does not
// conflict with the authenticated API-key or MCP credential's tenant binding.
func ValidateCredentialTenantHint(token *TokenData, requestedTenantGUID string) (string, error) {
	boundGUID, err := BoundTenantGUID(token)
	if err != nil {
		return "", err
	}
	requestedGUID := strings.TrimSpace(requestedTenantGUID)
	if requestedGUID != "" && boundGUID != "" && !strings.EqualFold(requestedGUID, boundGUID) {
		return "", fmt.Errorf("requested tenant %s conflicts with authenticated API-key tenant binding %s", requestedGUID, boundGUID)
	}
	return boundGUID, nil
}

// IsAPIKeyPrincipal reports whether token represents a credential-scoped API-key or MCP-bound
// session (by authMethod, apikey-* JWT subject, TokenUse, AuthType == "McpUser", or MCP aud).
func IsAPIKeyPrincipal(token *TokenData) bool {
	if token == nil {
		return false
	}
	if token.AuthMethod == "apikey" {
		return true
	}
	claims, err := readAccessTokenMetadata(token.AccessToken)
	if err != nil {
		return false
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(claims.Sub)), "apikey-") {
		return true
	}
	return IsMCPOnlyToken(token.AccessToken)
}

func accessTokenExpiry(jwt string) (time.Time, error) {
	claims, err := readAccessTokenMetadata(jwt)
	if err != nil {
		return time.Time{}, err
	}
	if claims.Exp == 0 {
		return time.Time{}, fmt.Errorf("access token has no expiry")
	}
	return time.Unix(claims.Exp, 0), nil
}
