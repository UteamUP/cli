package auth

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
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
	Aud        jwtAudience `json:"aud"`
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

// MCPResourcePath reports whether jwt is strictly resource-bound to an MCP endpoint
// ("/mcp" or "/mcp/read-only") via its aud claim, and returns that MCP path.
// Resource-bound MCP tokens must never be replayed into REST endpoints.
func MCPResourcePath(jwt string) (string, bool) {
	claims, err := readAccessTokenMetadata(jwt)
	if err != nil || len(claims.Aud) == 0 {
		return "", false
	}
	var mcpPath string
	for _, rawAud := range claims.Aud {
		aud := strings.TrimRight(strings.TrimSpace(rawAud), "/")
		if aud == "" {
			continue
		}
		lower := strings.ToLower(aud)
		switch {
		case strings.HasSuffix(lower, "/mcp/read-only"):
			if mcpPath == "" {
				mcpPath = "/mcp/read-only"
			}
		case strings.HasSuffix(lower, "/mcp"):
			mcpPath = "/mcp"
		default:
			// Includes a non-MCP (e.g. REST /api or general local) audience.
			return "", false
		}
	}
	if mcpPath == "" {
		return "", false
	}
	return mcpPath, true
}

// IsAPIKeyPrincipal reports whether token represents a tenant API-key session
// (either by authMethod, apikey-* JWT subject, or MCP resource-bound audience).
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
	_, isMCPOnly := MCPResourcePath(token.AccessToken)
	return isMCPOnly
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
