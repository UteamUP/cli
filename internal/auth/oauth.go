package auth

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/security"
)

// OAuthTokenResponse represents the backend token endpoint response.
type OAuthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
}

// LoginResponse represents the backend login endpoint response.
// Maps to ProfileModel in C# backend.
type LoginResponse struct {
	Email             string `json:"email"`
	AccessToken       string `json:"accessToken"`
	RefreshToken      string `json:"refreshToken,omitempty"`
	TokenExpiry       string `json:"tokenExpiry,omitempty"`
	DefaultTenantID   int    `json:"defaultTenantId,omitempty"`
	DefaultTenantGUID string `json:"defaultTenantGuid,omitempty"`
	DedicatedAPIURL   string `json:"dedicatedApiUrl,omitempty"`
	HasTenants        bool   `json:"hasTenants"`
	TenantCount       int    `json:"tenantCount"`
}

// TenantInfo represents a tenant from the my-tenants endpoint.
// Maps to TenantResponseModel in C# backend.
type TenantInfo struct {
	ID                    int    `json:"id"`
	GUID                  string `json:"guid"`
	Name                  string `json:"name"`
	IsActive              bool   `json:"isActive"`
	PlanID                int    `json:"planId"`
	PlanName              string `json:"planName"`
	IsDedicatedAPIEnabled bool   `json:"isDedicatedApiEnabled"`
	DedicatedAPIURL       string `json:"dedicatedApiUrl,omitempty"`
}

// HasPlan returns true if the tenant has an active subscription plan.
func (t *TenantInfo) HasPlan() bool {
	return t.PlanID > 0 && t.PlanName != ""
}

// skipTLSVerifyFor reports whether certificate verification may be skipped.
//
// Skipping verification makes the connection trivially interceptable: an attacker on the
// path can present any certificate and read the bearer token in the Authorization header.
// It is therefore honoured only when the user explicitly asked for it AND the target is
// loopback, where a self-signed development certificate is the normal case and there is no
// network path to intercept.
//
// A request to skip verification against a remote host is ignored rather than refused, so
// an existing --insecure habit does not break the command; it simply stops disabling the
// protection where it matters.
func SkipTLSVerifyFor(baseURL string, insecure bool) bool {
	return skipTLSVerifyFor(baseURL, insecure)
}

func skipTLSVerifyFor(baseURL string, insecure bool) bool {
	if !insecure {
		return false
	}

	parsed, err := url.Parse(strings.TrimRight(baseURL, "/"))
	if err != nil {
		return false
	}

	host := parsed.Hostname()
	if host == "localhost" {
		return true
	}

	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func tenantHTTPClient(baseURL string, insecure bool) *http.Client {
	return &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: security.Redirect,
		Transport: security.Transport{Origin: baseURL, Base: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion:         tls.VersionTLS12,
				InsecureSkipVerify: skipTLSVerifyFor(baseURL, insecure), //nolint:gosec // loopback-only, see skipTLSVerifyFor
			},
		}},
	}
}

// FetchTenantInfo calls the my-tenants endpoint and returns tenant info for the
// given tenant GUID. If tenantGUID is empty, returns the default/first tenant.
// Requires a valid access token and the backend base URL.
func FetchTenantInfo(accessToken, baseURL, tenantGUID string, insecure bool) (*TenantInfo, error) {
	return FetchTenantInfoContext(context.Background(), accessToken, baseURL, tenantGUID, insecure)
}

// FetchTenantInfoContext confirms membership using the operation's cancellation context.
func FetchTenantInfoContext(ctx context.Context, accessToken, baseURL, tenantGUID string, insecure bool) (*TenantInfo, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(baseURL, "/")+"/api/tenant/my-tenants", nil)
	if err != nil {
		return nil, fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	client := tenantHTTPClient(baseURL, insecure)
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching tenants: %w", err)
	}
	defer resp.Body.Close()

	body, _ := security.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("my-tenants returned %d: %s", resp.StatusCode, string(body))
	}

	var tenants []TenantInfo
	if err := json.Unmarshal(body, &tenants); err != nil {
		return nil, fmt.Errorf("parsing tenants: %w", err)
	}

	if len(tenants) == 0 {
		return nil, fmt.Errorf("no tenants found for this user")
	}

	// If a specific tenant GUID is requested, find it.
	if tenantGUID != "" {
		for _, t := range tenants {
			if strings.EqualFold(t.GUID, tenantGUID) {
				return &t, nil
			}
		}
		return nil, fmt.Errorf("tenant with GUID %q not found — you may not have access to this tenant", tenantGUID)
	}

	// Default: return first tenant.
	return &tenants[0], nil
}

// FetchAllTenants calls the my-tenants endpoint and returns all tenants
// the user has access to. Used for interactive tenant selection.
func FetchAllTenants(accessToken, baseURL string, insecure bool) ([]TenantInfo, error) {
	return FetchAllTenantsContext(context.Background(), accessToken, baseURL, insecure)
}

// Client handles authentication flows.
type Client struct {
	baseURL  string
	insecure bool
	logger   *logging.Logger
}

// NewClient creates an authentication client.
func NewClient(baseURL string, insecure bool, logger *logging.Logger) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), insecure: insecure, logger: logger}
}

// completeMfaLogin prompts for a code and exchanges the challenge token for a session.
//
// Interactive only, and deliberately so. The non-interactive --api-key/--api-secret path
// never reaches here: an API key is already a separate credential class with its own
// lifecycle, and demanding a phone for it would break every script that uses one.
func (a *Client) completeMfaLogin(mfaToken, email string) (*TokenData, error) {
	if mfaToken == "" {
		return nil, clierrors.NewAuthError("server demanded a second factor but sent no challenge token", nil)
	}

	code, err := PromptMfaCode()
	if err != nil {
		return nil, clierrors.NewAuthError("reading verification code", err)
	}

	body := fmt.Sprintf(`{"mfaToken":%q,"code":%q}`, mfaToken, code)
	req, err := http.NewRequest("POST", a.baseURL+"/api/auth/mfa/verify", strings.NewReader(body))
	if err != nil {
		return nil, clierrors.NewAuthError("creating verification request", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient().Do(req)
	if err != nil {
		return nil, clierrors.NewAuthError("verification request failed", err)
	}
	defer resp.Body.Close()

	respBody, _ := security.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		// The server answers every failure identically on purpose — an expired, spent or
		// unknown token is indistinguishable from a wrong code — so do not invent a more
		// specific message here than the server was willing to give.
		return nil, clierrors.NewAuthError("verification failed: check the code and try again", nil)
	}

	var loginResp LoginResponse
	if err := json.Unmarshal(respBody, &loginResp); err != nil {
		return nil, clierrors.NewAuthError("parsing verification response", err)
	}

	// Same tail as an ordinary login, deliberately shared rather than repeated: a session
	// obtained through MFA must be indistinguishable from one obtained without it, down to
	// the cached auth method and the selected tenant.
	token := a.sessionFromLoginResponse(&loginResp, email)
	a.selectTenantForSession(token, loginResp.DefaultTenantID)
	a.logger.Info("login successful for %s (second factor verified)", email)
	return token, nil
}

// selectTenantForSession attaches the caller's default tenant to a freshly issued token.
//
// Failure to fetch tenants is a warning, not an error: a user with no tenants yet still has a
// valid session, and refusing to log them in would strand exactly the people who need to
// create their first tenant.
func (a *Client) selectTenantForSession(token *TokenData, defaultTenantID int) {
	token.ClearDedicatedRoute()
	// A portal customer belongs to no company workspace, so my-tenants refuses them. Their
	// signed token names the one company whose portal they may use.
	if portal := ReadPortalIdentity(token); portal.IsCustomer {
		token.TenantGUID = portal.TenantGUID
		return
	}
	tenants, err := a.fetchMyTenants(token.AccessToken)
	if err != nil {
		a.logger.Warn("could not fetch tenants: %v", err)
		return
	}
	if len(tenants) == 0 {
		return
	}

	selected := tenants[0]
	for _, t := range tenants {
		if t.ID == defaultTenantID {
			selected = t
			break
		}
	}
	token.TenantID = selected.ID
	token.TenantGUID = selected.GUID
	token.TenantName = selected.Name
	if err := token.ApplyDedicatedRoute(selected.GUID, selected.IsDedicatedAPIEnabled, selected.DedicatedAPIURL); err != nil {
		a.logger.Warn("dedicated API URL for tenant %s is invalid; data calls will fail closed: %v", selected.GUID, err)
	}
	a.logger.Info("selected tenant: %s (%s)", selected.Name, selected.GUID)
}

// sessionFromLoginResponse builds the cached token from a login or MFA-verify response.
// Shared so a second-factor session carries the same auth method, email and expiry handling
// as a password-only one.
func (a *Client) sessionFromLoginResponse(loginResp *LoginResponse, email string) *TokenData {
	expiresAt := time.Now().Add(7 * 24 * time.Hour)
	if loginResp.TokenExpiry != "" {
		if parsed, err := time.Parse(time.RFC3339, loginResp.TokenExpiry); err == nil {
			expiresAt = parsed
		}
	}

	return &TokenData{
		AccessToken:  loginResp.AccessToken,
		RefreshToken: loginResp.RefreshToken,
		ExpiresAt:    expiresAt,
		AuthMethod:   "login",
		Email:        email,
	}
}

func (a *Client) httpClient() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if skipTLSVerifyFor(a.baseURL, a.insecure) {
		transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12, InsecureSkipVerify: true} //nolint:gosec // loopback-only, see skipTLSVerifyFor
	}
	return &http.Client{Transport: security.Transport{Base: transport, Origin: a.baseURL}, Timeout: 30 * time.Second, CheckRedirect: security.Redirect}
}

// LoginWithCredentials authenticates with email/password and returns a token.
func (a *Client) LoginWithCredentials(email, password string) (*TokenData, error) {
	a.logger.Debug("attempting login for %s", email)

	body := fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)
	req, err := http.NewRequest("POST", a.baseURL+"/api/auth/login", strings.NewReader(body))
	if err != nil {
		return nil, clierrors.NewAuthError("creating login request", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient().Do(req)
	if err != nil {
		return nil, clierrors.NewAuthError("login request failed", err)
	}
	defer resp.Body.Close()

	respBody, _ := security.ReadAll(resp.Body)

	// The password was right and a second factor is owed. Without this the user sees
	// "login failed with status 403" and the JSON body, which reads as a broken CLI rather
	// than a prompt they are supposed to answer.
	if resp.StatusCode == http.StatusForbidden {
		var challenge struct {
			Message  string `json:"message"`
			MfaToken string `json:"mfaToken"`
		}
		if json.Unmarshal(respBody, &challenge) == nil && challenge.Message == "MFA_REQUIRED" {
			return a.completeMfaLogin(challenge.MfaToken, email)
		}
	}

	if resp.StatusCode != http.StatusOK {
		return nil, clierrors.NewAuthError(
			fmt.Sprintf("login failed with status %d: %s", resp.StatusCode, string(respBody)), nil,
		)
	}

	var loginResp LoginResponse
	if err := json.Unmarshal(respBody, &loginResp); err != nil {
		return nil, clierrors.NewAuthError("parsing login response", err)
	}

	token := a.sessionFromLoginResponse(&loginResp, email)

	a.selectTenantForSession(token, loginResp.DefaultTenantID)

	a.logger.Info("login successful for %s", email)
	return token, nil
}

// fetchMyTenants calls GET /api/tenant/my-tenants with the access token.
func (a *Client) fetchMyTenants(accessToken string) ([]TenantInfo, error) {
	req, err := http.NewRequest("GET", a.baseURL+"/api/tenant/my-tenants", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := security.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("my-tenants returned %d: %s", resp.StatusCode, string(body))
	}

	var tenants []TenantInfo
	if err := json.Unmarshal(body, &tenants); err != nil {
		return nil, fmt.Errorf("parsing tenants: %w", err)
	}

	return tenants, nil
}

// LoginWithAPIKey authenticates using OAuth 2.0 + PKCE with an API key.
func (a *Client) LoginWithAPIKey(apiKey, secret string) (*TokenData, error) {
	a.logger.Debug("attempting API key auth")

	if len(apiKey) != 32 {
		return nil, clierrors.NewValidationError("apiKey", "must be exactly 32 characters")
	}
	if len(secret) < 64 {
		return nil, clierrors.NewValidationError("secret", "must be at least 64 characters")
	}

	// Step 1: Generate PKCE pair
	verifier, err := GenerateCodeVerifier()
	if err != nil {
		return nil, clierrors.NewAuthError("generating PKCE verifier", err)
	}
	challenge := CodeChallenge(verifier)

	// Step 2: Authorization request
	authURL := fmt.Sprintf(
		"%s/oauth/authorize?response_type=code&client_id=%s&code_challenge=%s&code_challenge_method=S256&redirect_uri=urn:ietf:wg:oauth:2.0:oob",
		a.baseURL, url.QueryEscape(apiKey), url.QueryEscape(challenge),
	)

	client := a.httpClient()
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse // don't follow redirects
	}

	authResp, err := client.Get(authURL)
	if err != nil {
		return nil, clierrors.NewAuthError("authorization request failed", err)
	}
	defer authResp.Body.Close()

	// Extract authorization code from Location header or response body
	code := ""
	if loc := authResp.Header.Get("Location"); loc != "" {
		parsed, _ := url.Parse(loc)
		if parsed != nil {
			code = parsed.Query().Get("code")
		}
	}
	if code == "" {
		body, _ := security.ReadAll(authResp.Body)
		var authBody struct {
			Code string `json:"code"`
		}
		if json.Unmarshal(body, &authBody) == nil && authBody.Code != "" {
			code = authBody.Code
		}
	}
	if code == "" {
		return nil, clierrors.NewAuthError("no authorization code received", nil)
	}

	// Step 3: Token exchange. The CLI calls REST routes, so it names the REST resource (RFC 8707);
	// a token issued for the MCP resource is refused everywhere except /mcp.
	tokenData := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"client_id":     {apiKey},
		"client_secret": {secret},
		"code_verifier": {verifier},
		"redirect_uri":  {"urn:ietf:wg:oauth:2.0:oob"},
		"resource":      {a.baseURL + "/api"},
	}

	tokenReq, err := http.NewRequest("POST", a.baseURL+"/oauth/token", strings.NewReader(tokenData.Encode()))
	if err != nil {
		return nil, clierrors.NewAuthError("creating token request", err)
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	tokenResp, err := a.httpClient().Do(tokenReq)
	if err != nil {
		return nil, clierrors.NewAuthError("token exchange failed", err)
	}
	defer tokenResp.Body.Close()

	tokenBody, _ := security.ReadAll(tokenResp.Body)
	if tokenResp.StatusCode != http.StatusOK {
		return nil, clierrors.NewAuthError(
			fmt.Sprintf("token exchange failed with status %d: %s", tokenResp.StatusCode, string(tokenBody)), nil,
		)
	}

	var oauthResp OAuthTokenResponse
	if err := json.Unmarshal(tokenBody, &oauthResp); err != nil {
		return nil, clierrors.NewAuthError("parsing token response", err)
	}
	metadata, err := readAccessTokenMetadata(oauthResp.AccessToken)
	if err != nil || !samlTenantGUID.MatchString(metadata.TenantGUID) || metadata.TenantGUID == "00000000-0000-0000-0000-000000000000" {
		return nil, clierrors.NewAuthError("API-key token has no valid tenant binding; request a new token from the server", err)
	}

	expiresIn := oauthResp.ExpiresIn
	if expiresIn == 0 {
		expiresIn = 604800 // default 7 days
	}

	result := &TokenData{
		AccessToken:  oauthResp.AccessToken,
		RefreshToken: oauthResp.RefreshToken,
		ExpiresAt:    time.Now().Add(time.Duration(expiresIn) * time.Second),
		AuthMethod:   "apikey",
		TenantGUID:   metadata.TenantGUID,
	}

	a.logger.Info("API key auth successful")
	return result, nil
}
