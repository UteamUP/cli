package autobug

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/uteamup/cli/internal/logging"
)

const (
	defaultSharedOrigin = "https://api.uteamup.com"
	reportTimeout       = 3 * time.Second
	anonTokenCacheTTL   = 4 * time.Minute
	anonTokenMargin     = 15 * time.Second
	maxTitleRunes       = 200
	maxDescriptionRunes = 8000
	maxSnippetRunes     = 2000
	maxRoutePathRunes   = 500
	maxExceptionRunes   = 120
	maxVersionRunes     = 50
	maxSeenEntries      = 100
	maxAnonResponseSize = 16 * 1024
)

var (
	guidPattern         = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	jwtPattern          = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{3,}\.[A-Za-z0-9_-]{3,}\.[A-Za-z0-9_-]{3,}\b`)
	extraHeaderCredRe   = regexp.MustCompile(`(?i)(\b(?:x-anon-capture-token|authorization|client_secret|code_verifier|refresh_token|access_token|id_token|cookie|set-cookie)\s*[:=]\s*)(?:"[^"\r\n]*"|'[^'\r\n]*'|[^\s,;&#]+)`)
	defaultReporterMu   sync.RWMutex
	defaultReporterInst *Reporter
)

// Options configures automatic CLI bug reporting.
type Options struct {
	BaseURL            string
	Version            string
	TokenProvider      func() string
	TenantGUIDProvider func() string
	Insecure           bool
	HTTPClient         *http.Client
}

type bugReportPayload struct {
	Type           string `json:"type"`
	Severity       string `json:"severity"`
	Source         string `json:"source"`
	Platform       string `json:"platform"`
	Environment    string `json:"environment"`
	AppVersion     string `json:"appVersion,omitempty"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	ExceptionType  string `json:"exceptionType,omitempty"`
	RoutePath      string `json:"routePath,omitempty"`
	TenantGuidHint string `json:"tenantGuidHint,omitempty"`
}

type anonTokenResponse struct {
	Token        string    `json:"token"`
	ExpiresAtUtc time.Time `json:"expiresAtUtc"`
}

// Reporter sends redacted, deduplicated automatic bug reports to the shared
// UteamUP Bugs & Features authority endpoint.
type Reporter struct {
	opts         Options
	allowInTests bool

	mu              sync.Mutex
	seen            map[string]struct{}
	cachedAnonToken string
	cachedAnonExp   time.Time
	cachedAnonOrig  string
}

func newReporter(opts Options, allowInTests bool) *Reporter {
	return &Reporter{
		opts:         opts,
		allowInTests: allowInTests,
		seen:         make(map[string]struct{}),
	}
}

func getDefaultReporter() *Reporter {
	defaultReporterMu.RLock()
	r := defaultReporterInst
	defaultReporterMu.RUnlock()
	if r != nil {
		return r
	}
	defaultReporterMu.Lock()
	defer defaultReporterMu.Unlock()
	if defaultReporterInst == nil {
		defaultReporterInst = newReporter(Options{
			BaseURL: defaultSharedOrigin,
			Version: "dev",
		}, false)
	}
	return defaultReporterInst
}

// Configure initializes the package-level automatic bug reporter.
func Configure(opts Options) {
	defaultReporterMu.Lock()
	defaultReporterInst = newReporter(opts, false)
	defaultReporterMu.Unlock()
}

// ReportPanic submits an automatic critical bug report for an unrecovered panic.
func ReportPanic(recovered any, stack []byte) {
	getDefaultReporter().ReportPanic(recovered, stack)
}

// ReportHTTPServerError reports unexpected 500, 502, or 504 server responses.
// Maintenance/freeze 503 responses, 4xx responses, and /api/bugsandfeatures
// endpoints are skipped.
func ReportHTTPServerError(method, path string, statusCode int, bodySnippet string) {
	getDefaultReporter().ReportHTTPServerError(method, path, statusCode, bodySnippet)
}

// ReportMCPError reports unexpected MCP JSON-RPC internal (-32603) and parse (-32700) errors.
func ReportMCPError(toolName string, jsonRpcCode int, message string) {
	getDefaultReporter().ReportMCPError(toolName, jsonRpcCode, message)
}

// ReportUnmarshalError reports unexpected JSON decoding failures on successful responses.
func ReportUnmarshalError(operation string, err error) {
	getDefaultReporter().ReportUnmarshalError(operation, err)
}

// ReportPanic submits an automatic critical bug report for an unrecovered panic.
func (r *Reporter) ReportPanic(recovered any, stack []byte) {
	defer func() { _ = recover() }()
	if recovered == nil {
		return
	}
	msg := sanitizeSingleLine(fmt.Sprint(recovered), 160)
	if msg == "" {
		msg = "unknown panic"
	}
	title := formatTitle("panic: " + msg)
	var desc strings.Builder
	desc.WriteString("Recovered CLI panic: ")
	desc.WriteString(msg)
	if len(stack) > 0 {
		desc.WriteString("\n\nStack trace:\n")
		desc.WriteString(sanitizeMultiline(string(stack), maxDescriptionRunes-256))
	}
	r.submit("Critical", title, desc.String(), "Panic", "cli/panic")
}

// ReportHTTPServerError reports unexpected 500, 502, or 504 server responses.
func (r *Reporter) ReportHTTPServerError(method, path string, statusCode int, bodySnippet string) {
	defer func() { _ = recover() }()
	if statusCode != http.StatusInternalServerError &&
		statusCode != http.StatusBadGateway &&
		statusCode != http.StatusGatewayTimeout {
		return
	}
	if isBugReportingPath(path) {
		return
	}
	cleanMethod := strings.ToUpper(strings.TrimSpace(method))
	if cleanMethod == "" {
		cleanMethod = "HTTP"
	}
	cleanMethod = sanitizeSingleLine(cleanMethod, 16)
	routePath := sanitizeRoutePath(path)
	if isBugReportingPath(routePath) {
		return
	}

	title := formatTitle(fmt.Sprintf("%s %s returned HTTP %d", cleanMethod, routePath, statusCode))
	var desc strings.Builder
	fmt.Fprintf(&desc, "CLI request %s %s failed with HTTP %d.", cleanMethod, routePath, statusCode)
	if snippet := sanitizeMultiline(bodySnippet, maxSnippetRunes); snippet != "" {
		desc.WriteString("\n\nResponse snippet:\n")
		desc.WriteString(snippet)
	}
	r.submit("High", title, desc.String(), fmt.Sprintf("HTTP%d", statusCode), routePath)
}

// ReportMCPError reports unexpected MCP JSON-RPC internal (-32603) and parse (-32700) errors.
func (r *Reporter) ReportMCPError(toolName string, jsonRpcCode int, message string) {
	defer func() { _ = recover() }()
	var exceptionType string
	switch jsonRpcCode {
	case -32603:
		exceptionType = "MCPInternalError"
	case -32700:
		exceptionType = "MCPParseError"
	default:
		return
	}

	safeTool := sanitizeSingleLine(strings.TrimSpace(toolName), 120)
	if safeTool == "" {
		safeTool = "unknown"
	}
	routePath := sanitizeRoutePath("/mcp/" + safeTool)
	title := formatTitle(fmt.Sprintf("MCP tool %s failed (%d)", safeTool, jsonRpcCode))
	var desc strings.Builder
	fmt.Fprintf(&desc, "MCP tool %s returned JSON-RPC error %d.", safeTool, jsonRpcCode)
	if safeMsg := sanitizeMultiline(message, maxSnippetRunes); safeMsg != "" {
		desc.WriteString("\n\nMessage:\n")
		desc.WriteString(safeMsg)
	}
	r.submit("High", title, desc.String(), exceptionType, routePath)
}

// ReportUnmarshalError reports unexpected JSON decoding failures on successful responses.
func (r *Reporter) ReportUnmarshalError(operation string, err error) {
	defer func() { _ = recover() }()
	if err == nil {
		return
	}
	safeOp := sanitizeSingleLine(strings.TrimSpace(operation), 120)
	if safeOp == "" {
		safeOp = "response"
	}
	routePath := sanitizeRoutePath("cli/" + strings.TrimPrefix(safeOp, "/"))
	if isBugReportingPath(routePath) {
		return
	}
	title := formatTitle(fmt.Sprintf("JSON unmarshal error in %s", safeOp))
	desc := fmt.Sprintf("CLI failed to decode a successful JSON response during %s:\n%s",
		safeOp, sanitizeMultiline(err.Error(), maxSnippetRunes))
	r.submit("High", title, desc, "UnmarshalError", routePath)
}

func (r *Reporter) submit(severity, title, description, exceptionType, routePath string) {
	origin, isLoopback, ok := r.targetOrigin()
	if !ok {
		return
	}
	if isBugReportingPath(routePath) {
		return
	}

	safeTitle := truncateRunes(sanitizeSingleLine(title, maxTitleRunes), maxTitleRunes)
	safeDesc := truncateRunes(sanitizeMultiline(description, maxDescriptionRunes), maxDescriptionRunes)
	if safeDesc == "" {
		safeDesc = safeTitle
	}
	safeException := truncateRunes(sanitizeSingleLine(exceptionType, maxExceptionRunes), maxExceptionRunes)
	safeRoute := truncateRunes(sanitizeSingleLine(routePath, maxRoutePathRunes), maxRoutePathRunes)

	dedupKey := safeException + "|" + safeRoute + "|" + safeTitle
	if !r.claimDedupKey(dedupKey) {
		return
	}

	payload := bugReportPayload{
		Type:          "Bug",
		Severity:      severity,
		Source:        "CliAuto",
		Platform:      "Cli",
		Environment:   resolveEnvironment(origin),
		AppVersion:    truncateRunes(sanitizeSingleLine(strings.TrimSpace(r.opts.Version), maxVersionRunes), maxVersionRunes),
		Title:         safeTitle,
		Description:   safeDesc,
		ExceptionType: safeException,
		RoutePath:     safeRoute,
	}

	if r.opts.TenantGUIDProvider != nil {
		tenantHint := strings.TrimSpace(r.opts.TenantGUIDProvider())
		if guidPattern.MatchString(tenantHint) {
			payload.TenantGuidHint = tenantHint
		}
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), reportTimeout)
	defer cancel()

	httpClient := r.httpClient(isLoopback)
	idempotencyKey := newUUIDv4()

	var bearer string
	if r.opts.TokenProvider != nil {
		bearer = strings.TrimSpace(r.opts.TokenProvider())
	}

	if bearer != "" {
		status, err := r.postReport(ctx, httpClient, origin, body, idempotencyKey, bearer, "")
		if err != nil {
			return
		}
		if status != http.StatusUnauthorized {
			return
		}
		// 401 with bearer token: fall back to signed anonymous capture token.
	}

	anonToken, fromCache, err := r.getAnonToken(ctx, httpClient, origin, false)
	if err != nil || anonToken == "" {
		return
	}
	status, err := r.postReport(ctx, httpClient, origin, body, idempotencyKey, "", anonToken)
	if err == nil && status == http.StatusUnauthorized && fromCache {
		refreshed, _, refreshErr := r.getAnonToken(ctx, httpClient, origin, true)
		if refreshErr != nil || refreshed == "" {
			return
		}
		_, _ = r.postReport(ctx, httpClient, origin, body, newUUIDv4(), "", refreshed)
	}
}

func (r *Reporter) targetOrigin() (string, bool, bool) {
	if !r.allowInTests && testing.Testing() {
		return "", false, false
	}
	if isEnvDisabled(os.Getenv("UTEAMUP_AUTO_BUG_ENABLED")) {
		return "", false, false
	}
	origin, isLoopback, ok := normalizeTargetOrigin(r.opts.BaseURL)
	if !ok {
		return "", false, false
	}
	if isLoopback && !isEnvTruthy(os.Getenv("UTEAMUP_AUTO_BUG_ALLOW_LOCALHOST")) {
		return "", true, false
	}
	return origin, isLoopback, true
}

func (r *Reporter) claimDedupKey(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen == nil {
		r.seen = make(map[string]struct{})
	}
	if _, exists := r.seen[key]; exists {
		return false
	}
	if len(r.seen) >= maxSeenEntries {
		return false
	}
	r.seen[key] = struct{}{}
	return true
}

func (r *Reporter) userAgent() string {
	ver := sanitizeSingleLine(strings.TrimSpace(r.opts.Version), maxVersionRunes)
	if ver == "" {
		ver = "dev"
	}
	return "uteamup-cli/" + ver
}

func (r *Reporter) httpClient(isLoopback bool) *http.Client {
	if r.opts.HTTPClient != nil {
		return r.opts.HTTPClient
	}
	var transport *http.Transport
	if dt, ok := http.DefaultTransport.(*http.Transport); ok {
		transport = dt.Clone()
	} else {
		transport = &http.Transport{}
	}
	if r.opts.Insecure && isLoopback {
		transport.TLSClientConfig = &tls.Config{
			MinVersion:         tls.VersionTLS12,
			InsecureSkipVerify: true, //nolint:gosec // loopback-only opt-in
		}
	}
	return &http.Client{
		Transport: transport,
		Timeout:   reportTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (r *Reporter) getAnonToken(ctx context.Context, httpClient *http.Client, origin string, forceRefresh bool) (string, bool, error) {
	if !forceRefresh {
		r.mu.Lock()
		if r.cachedAnonToken != "" && r.cachedAnonOrig == origin && time.Now().UTC().Before(r.cachedAnonExp) {
			token := r.cachedAnonToken
			r.mu.Unlock()
			return token, true, nil
		}
		r.mu.Unlock()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/api/bugsandfeatures/anon-token", nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", r.userAgent())

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnonResponseSize))
	if err != nil {
		return "", false, err
	}
	if resp.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("anon-token status %d", resp.StatusCode)
	}

	var parsed anonTokenResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", false, err
	}
	token := strings.TrimSpace(parsed.Token)
	if token == "" {
		return "", false, fmt.Errorf("empty anon-token")
	}

	exp := time.Now().UTC().Add(anonTokenCacheTTL)
	if !parsed.ExpiresAtUtc.IsZero() {
		serverExp := parsed.ExpiresAtUtc.UTC().Add(-anonTokenMargin)
		if serverExp.Before(exp) {
			exp = serverExp
		}
	}

	r.mu.Lock()
	r.cachedAnonToken = token
	r.cachedAnonExp = exp
	r.cachedAnonOrig = origin
	r.mu.Unlock()

	return token, false, nil
}

func (r *Reporter) postReport(ctx context.Context, httpClient *http.Client, origin string, payload []byte, idempotencyKey, bearer, anonToken string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+"/api/bugsandfeatures", bytes.NewReader(payload))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", r.userAgent())
	req.Header.Set("X-Requested-With", "XMLHttpRequest")
	req.Header.Set("Idempotency-Key", idempotencyKey)
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	} else if anonToken != "" {
		req.Header.Set("X-Anon-Capture-Token", anonToken)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, nil
}

func normalizeTargetOrigin(raw string) (string, bool, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		trimmed = defaultSharedOrigin
	}
	parsed, err := url.ParseRequestURI(trimmed)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.Opaque != "" {
		return "", false, false
	}
	scheme := strings.ToLower(parsed.Scheme)
	host := strings.ToLower(parsed.Hostname())
	isLoopback := isLoopbackHost(host)
	if scheme != "https" && !(scheme == "http" && isLoopback) {
		return "", isLoopback, false
	}

	port := parsed.Port()
	hostPort := host
	if strings.Contains(host, ":") {
		hostPort = "[" + host + "]"
	}
	if port != "" && !((scheme == "https" && port == "443") || (scheme == "http" && port == "80")) {
		hostPort = net.JoinHostPort(host, port)
	}
	return scheme + "://" + hostPort, isLoopback, true
}

func isLoopbackHost(hostname string) bool {
	if hostname == "localhost" {
		return true
	}
	ip := net.ParseIP(hostname)
	return ip != nil && ip.IsLoopback()
}

func resolveEnvironment(baseURL string) string {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || parsed.Hostname() == "" {
		return "Unknown"
	}
	host := strings.ToLower(parsed.Hostname())
	if isLoopbackHost(host) {
		return "Localhost"
	}
	if strings.Contains(host, "staging") || strings.Contains(host, "stage") {
		return "Staging"
	}
	if strings.Contains(host, "dev") {
		return "Development"
	}
	if host == "api.uteamup.com" || strings.HasSuffix(host, ".uteamup.com") {
		return "Production"
	}
	return "Unknown"
}

func isBugReportingPath(raw string) bool {
	p := strings.TrimSpace(raw)
	if p == "" {
		return false
	}
	if strings.Contains(p, "://") {
		if parsed, err := url.Parse(p); err == nil {
			p = parsed.Path
		}
	}
	if idx := strings.IndexAny(p, "?#"); idx >= 0 {
		p = p[:idx]
	}
	p = strings.TrimRight(strings.ToLower(strings.TrimSpace(p)), "/")
	return p == "/api/bugsandfeatures" || strings.HasPrefix(p, "/api/bugsandfeatures/")
}

func sanitizeRoutePath(raw string) string {
	p := strings.TrimSpace(raw)
	if idx := strings.IndexAny(p, "?#"); idx >= 0 {
		p = p[:idx]
	}
	safe := sanitizeSingleLine(p, maxRoutePathRunes)
	if safe == "" {
		return "/cli"
	}
	return safe
}

func formatTitle(summary string) string {
	safe := sanitizeSingleLine(summary, maxTitleRunes)
	if !strings.HasPrefix(safe, "[auto] CLI ") {
		safe = "[auto] CLI " + strings.TrimPrefix(safe, "[auto] ")
	}
	return truncateRunes(safe, maxTitleRunes)
}

func redactExtra(s string) string {
	s = jwtPattern.ReplaceAllString(s, "[REDACTED]")
	s = extraHeaderCredRe.ReplaceAllString(s, "${1}[REDACTED]")
	return s
}

func sanitizeSingleLine(s string, maxRunes int) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.TrimSpace(logging.SafeDiagnostic(redactExtra(s)))
	return truncateRunes(s, maxRunes)
}

func sanitizeMultiline(s string, maxRunes int) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		lines[i] = logging.SafeDiagnostic(redactExtra(line))
	}
	joined := strings.TrimSpace(strings.Join(lines, "\n"))
	return truncateRunes(joined, maxRunes)
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}

func isEnvDisabled(val string) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "false", "0", "no":
		return true
	default:
		return false
	}
}

func isEnvTruthy(val string) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "true", "1", "yes":
		return true
	default:
		return false
	}
}

func newUUIDv4() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("00000000-0000-4000-8000-%012x", time.Now().UnixNano()&0xffffffffffff)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(b[:])
	return fmt.Sprintf("%s-%s-%s-%s-%s", encoded[0:8], encoded[8:12], encoded[12:16], encoded[16:20], encoded[20:32])
}
