package auth

import (
	"bufio"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/uteamup/cli/internal/security"
)

const samlCallbackPath = "/auth/saml/callback"

type samlStartResponse struct {
	AuthenticationURL string    `json:"authenticationUrl"`
	ExpiresAt         time.Time `json:"expiresAt"`
}

type samlExchangeRequest struct {
	Code              string `json:"code,omitempty"`
	ContinuationToken string `json:"continuationToken,omitempty"`
	CodeVerifier      string `json:"codeVerifier"`
	ClientID          string `json:"clientId"`
	VerificationCode  string `json:"verificationCode,omitempty"`
	MfaCode           string `json:"mfaCode,omitempty"`
}

type samlExchangeResponse struct {
	Status            string         `json:"status"`
	Profile           *LoginResponse `json:"profile"`
	TenantGUID        string         `json:"tenantGuid"`
	ContinuationToken string         `json:"continuationToken"`
	Email             string         `json:"email"`
	ExpiresAt         time.Time      `json:"expiresAt"`
}

type samlInteraction struct {
	launch func(context.Context, string) error
	prompt func(context.Context, string, string) (string, error)
}

type samlStartTarget struct {
	company, tenantGUID, ownerToken string
}

var samlTenantGUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// TestSAML validates a disabled connection without replacing the owner's session.
func (a *Client) TestSAML(ctx context.Context, tenantGUID, ownerToken string) error {
	return a.testSaml(ctx, tenantGUID, ownerToken, launchSystemBrowser)
}

func (a *Client) testSaml(ctx context.Context, tenantGUID, ownerToken string, launch func(context.Context, string) error) error {
	if !samlTenantGUID.MatchString(tenantGUID) || tenantGUID == "00000000-0000-0000-0000-000000000000" || ownerToken == "" {
		return fmt.Errorf("SAML setup test requires a tenant GUID and an authenticated owner session")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	code, verifier, err := a.runSamlBrowser(ctx, samlStartTarget{tenantGUID: tenantGUID, ownerToken: ownerToken}, launch)
	if err != nil {
		return err
	}
	var response samlExchangeResponse
	err = a.samlPost(ctx, "/api/auth/saml/exchange", samlExchangeRequest{Code: code, CodeVerifier: verifier, ClientID: "cli"}, &response, "")
	if err != nil {
		return err
	}
	if response.Status != "setup_validated" || !strings.EqualFold(response.TenantGUID, tenantGUID) || response.Profile != nil || response.ContinuationToken != "" {
		return fmt.Errorf("SAML setup test did not validate the selected tenant; owner session was retained")
	}
	return nil
}

// LoginWithSAML opens the company identity provider in the system browser.
func (a *Client) LoginWithSAML(ctx context.Context, company string) (*TokenData, error) {
	reader := bufio.NewReader(os.Stdin)
	interaction := samlInteraction{
		launch: launchSystemBrowser,
		prompt: func(ctx context.Context, status, email string) (string, error) {
			if status == "link_required" {
				fmt.Fprintf(os.Stderr, "Verify ownership of %s using the code sent by UteamUP.\n", security.SafeText(email))
				return promptSamlSecret(ctx, reader, "Email verification code: ")
			}
			fmt.Fprintln(os.Stderr, "This account requires a second factor.")
			return promptSamlSecret(ctx, reader, "Authenticator or recovery code: ")
		},
	}
	return a.loginWithSaml(ctx, company, interaction)
}

func (a *Client) loginWithSaml(ctx context.Context, company string, interaction samlInteraction) (*TokenData, error) {
	company = strings.TrimSpace(company)
	if company == "" {
		return nil, fmt.Errorf("SAML login requires --company with your company code")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	code, verifier, err := a.runSamlBrowser(ctx, samlStartTarget{company: company}, interaction.launch)
	if err != nil {
		return nil, err
	}
	return a.completeSamlLogin(ctx, code, verifier, interaction.prompt)
}

func (a *Client) runSamlBrowser(ctx context.Context, target samlStartTarget, launch func(context.Context, string) error) (string, string, error) {
	verifier, err := GenerateCodeVerifier()
	if err != nil {
		return "", "", fmt.Errorf("creating SAML proof: %w", err)
	}
	state, err := GenerateCodeVerifier()
	if err != nil {
		return "", "", fmt.Errorf("creating SAML state: %w", err)
	}
	loopback, err := listenLoopback(samlCallbackPath, state, fmt.Errorf("SAML sign-in was cancelled or refused; retry using your company code"))
	if err != nil {
		return "", "", err
	}
	defer loopback.Close()
	var start samlStartResponse
	startPath := "/api/auth/saml/start"
	request := map[string]string{
		"clientId":    "cli",
		"redirectUri": loopback.RedirectURI,
		"state":       state, "codeChallenge": CodeChallenge(verifier), "codeChallengeMethod": "S256",
	}
	if target.tenantGUID != "" {
		startPath = "/api/tenant/saml/test?" + url.Values{"tenantGuid": {target.tenantGUID}}.Encode()
	} else {
		request["companyCode"] = target.company
	}
	err = a.samlPost(ctx, startPath, request, &start, target.ownerToken)
	if err != nil {
		return "", "", err
	}
	authorize, err := url.Parse(start.AuthenticationURL)
	if err != nil || authorize.Scheme != "https" || authorize.Hostname() == "" || authorize.User != nil || authorize.Fragment != "" || !start.ExpiresAt.After(time.Now()) {
		return "", "", fmt.Errorf("server returned an invalid or expired SAML sign-in link")
	}
	if err := launch(ctx, authorize.String()); err != nil {
		return "", "", fmt.Errorf("opening SAML sign-in: %w", err)
	}
	code, err := loopback.wait(ctx)
	if ctx.Err() != nil {
		if target.tenantGUID != "" {
			return "", "", fmt.Errorf("SAML setup test cancelled or timed out; retry tenant test-saml")
		}
		return "", "", fmt.Errorf("SAML sign-in cancelled or timed out; retry with --saml --company %s", security.SafeText(target.company))
	}
	if err != nil {
		return "", "", err
	}
	return code, verifier, nil
}

type loopbackCallback struct {
	code string
	err  error
}

// loopbackListener receives the one sign-in callback a browser flow sends to 127.0.0.1.
type loopbackListener struct {
	RedirectURI string
	server      *http.Server
	callback    chan loopbackCallback
}

// listenLoopback starts a listener on a random 127.0.0.1 port that accepts exactly one
// callback on path carrying state. declined is the error for a callback that reports one.
func listenLoopback(path, state string, declined error) (*loopbackListener, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("opening sign-in callback listener: %w", err)
	}
	callback := make(chan loopbackCallback, 1)
	server := &http.Server{
		Handler:           loopbackCallbackHandler(path, state, listener.Addr().String(), callback, declined),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       5 * time.Second,
		MaxHeaderBytes:    8192,
	}
	go func() { _ = server.Serve(listener) }()
	return &loopbackListener{RedirectURI: "http://" + listener.Addr().String() + path, server: server, callback: callback}, nil
}

func (l *loopbackListener) Close() { _ = l.server.Close() }

func (l *loopbackListener) wait(ctx context.Context) (string, error) {
	select {
	case result := <-l.callback:
		l.Close()
		return result.code, result.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func loopbackCallbackHandler(path, state, host string, callback chan<- loopbackCallback, declined error) http.Handler {
	var completed atomic.Bool
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil || r.Method != http.MethodGet || r.Host != host || r.URL.Path != path || len(r.URL.RawQuery) > 8192 || !validLoopbackCallback(query, state) {
			http.Error(w, "Invalid sign-in callback. Return to UteamUP CLI.", http.StatusBadRequest)
			return
		}
		if !completed.CompareAndSwap(false, true) {
			http.Error(w, "This sign-in callback was already received.", http.StatusGone)
			return
		}
		result := loopbackCallback{code: query.Get("code")}
		if query.Get("error") != "" {
			result.err = declined
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("Return to UteamUP CLI to finish sign-in. You can close this window."))
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		callback <- result
	})
}

func validLoopbackCallback(query url.Values, state string) bool {
	if len(query) != 2 || len(query["state"]) != 1 || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(state)) != 1 {
		return false
	}
	return (len(query["code"]) == 1 && query.Get("code") != "" && len(query["error"]) == 0) ||
		(len(query["error"]) == 1 && query.Get("error") != "" && len(query["code"]) == 0)
}

func (a *Client) completeSamlLogin(ctx context.Context, code, verifier string, prompt func(context.Context, string, string) (string, error)) (*TokenData, error) {
	request := samlExchangeRequest{Code: code, CodeVerifier: verifier, ClientID: "cli"}
	var challenge *samlExchangeResponse
	for attempts := 0; attempts < 6; attempts++ {
		var response samlExchangeResponse
		if err := a.samlPost(ctx, "/api/auth/saml/exchange", request, &response, ""); err != nil {
			if challenge == nil || ctx.Err() != nil {
				return nil, err
			}
			fmt.Fprintln(os.Stderr, "Verification failed. Check the code and try again.")
			response = *challenge
		}
		if response.Status == "authenticated" {
			return a.acceptSamlSession(ctx, &response)
		}
		if (response.Status != "link_required" && response.Status != "mfa_required") || response.ContinuationToken == "" || !response.ExpiresAt.After(time.Now()) {
			return nil, fmt.Errorf("SAML sign-in could not complete; start again using your company code")
		}
		challenge = &response
		proof, err := prompt(ctx, response.Status, response.Email)
		if err != nil || strings.TrimSpace(proof) == "" {
			return nil, fmt.Errorf("SAML verification cancelled")
		}
		request = samlExchangeRequest{ContinuationToken: response.ContinuationToken, CodeVerifier: verifier, ClientID: "cli"}
		if response.Status == "link_required" {
			request.VerificationCode = strings.TrimSpace(proof)
		} else {
			request.MfaCode = strings.TrimSpace(proof)
		}
	}
	return nil, fmt.Errorf("SAML verification attempt limit reached; start again using your company code")
}

func (a *Client) acceptSamlSession(ctx context.Context, response *samlExchangeResponse) (*TokenData, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("SAML sign-in cancelled: %w", err)
	}
	if response.Profile == nil || response.Profile.AccessToken == "" || response.Profile.RefreshToken == "" || !samlTenantGUID.MatchString(response.TenantGUID) || response.TenantGUID == "00000000-0000-0000-0000-000000000000" {
		return nil, fmt.Errorf("SAML sign-in returned an incomplete session")
	}
	expiry, err := time.Parse(time.RFC3339, response.Profile.TokenExpiry)
	if err != nil || !expiry.After(time.Now()) {
		return nil, fmt.Errorf("SAML sign-in returned an expired session")
	}
	tenant, err := FetchTenantInfoContext(ctx, response.Profile.AccessToken, a.baseURL, response.TenantGUID, a.insecure)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, fmt.Errorf("SAML sign-in cancelled: %w", ctxErr)
	}
	if err != nil {
		return nil, fmt.Errorf("confirming SAML company membership failed; retry sign-in")
	}
	token := a.sessionFromLoginResponse(response.Profile, response.Profile.Email)
	token.AuthMethod = "saml"
	token.APIOrigin = a.baseURL
	token.TenantID, token.TenantGUID, token.TenantName = tenant.ID, tenant.GUID, tenant.Name
	_ = token.ApplyDedicatedRoute(tenant.GUID, tenant.IsDedicatedAPIEnabled, tenant.DedicatedAPIURL)
	return token, nil
}

func (a *Client) samlPost(ctx context.Context, path string, data, result any, ownerToken string) error {
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.baseURL+path, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Cache-Control", "no-store")
	request.Header.Set("X-Requested-With", "XMLHttpRequest")
	if ownerToken != "" {
		request.Header.Set("Authorization", "Bearer "+ownerToken)
	}
	response, err := a.httpClient().Do(request)
	if err != nil {
		return fmt.Errorf("SAML service unavailable; check your connection and retry")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("SAML request refused (HTTP %d); check your company code or verification code and retry", response.StatusCode)
	}
	encoded, err := security.ReadLimit(response.Body, 256*1024)
	if err != nil || json.Unmarshal(encoded, result) != nil {
		return fmt.Errorf("SAML service returned an invalid response")
	}
	return nil
}

// launchSystemBrowser opens rawURL in the default browser.
func launchSystemBrowser(ctx context.Context, rawURL string) error {
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.CommandContext(ctx, "open", rawURL)
	case "windows":
		command = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", rawURL)
	default:
		command = exec.CommandContext(ctx, "xdg-open", rawURL)
	}
	if err := command.Run(); err != nil {
		return fmt.Errorf("system browser could not open; check the default browser and retry")
	}
	return nil
}
