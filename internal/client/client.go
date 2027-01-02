package client

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/autobug"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/security"
)

const (
	maxUploadResponseBytes = 4 * 1024 * 1024
	maxUploadErrorBytes    = 64 * 1024
	maxDownloadBytes       = 100 * 1024 * 1024
)

// JSONRPCRequest represents a JSON-RPC 2.0 request.
type JSONRPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

// ToolCallParams represents the params for a tools/call request.
type ToolCallParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments,omitempty"`
}

// ToolCallContent is one content item returned by an MCP tools/call result.
type ToolCallContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// ToolCallResult is the protocol result envelope returned by MCP tools/call.
type ToolCallResult struct {
	Content []ToolCallContent `json:"content"`
	IsError bool              `json:"isError,omitempty"`
}

// JSONRPCResponse represents a JSON-RPC 2.0 response.
type JSONRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *JSONRPCError   `json:"error,omitempty"`
}

// JSONRPCError represents a JSON-RPC 2.0 error.
type JSONRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// APIClient communicates with the UteamUP backend.
type APIClient struct {
	profile            string
	tenant             string
	baseURL            string
	trustedBlobOrigins []string
	timeout            time.Duration
	insecure           bool
	retryOpts          RetryOptions
	logger             *logging.Logger
	requestID          int
	autoDiscover       bool
	mu                 sync.Mutex
	resolvedRoute      *cachedDedicatedRoute
	stepUpPrompt       StepUpPrompt
}

// NewAPIClient creates a new APIClient.
func NewAPIClient(baseURL string, timeout time.Duration, insecure bool, retryOpts RetryOptions, logger *logging.Logger) *APIClient {
	return &APIClient{
		baseURL:   strings.TrimRight(baseURL, "/"),
		timeout:   timeout,
		insecure:  insecure,
		retryOpts: retryOpts,
		logger:    logger,
	}
}

func (c *APIClient) httpClient() *http.Client {
	return c.httpClientForOrigin(c.baseURL)
}

// CallTool sends a JSON-RPC 2.0 tools/call request to the /mcp endpoint. A refused approval keeps
// the link where a signed-in person finishes.
func (c *APIClient) CallTool(ctx context.Context, toolName string, args map[string]any) (json.RawMessage, error) {
	result, err := c.callTool(ctx, toolName, args)
	return result, c.withPersonLink(err)
}

func (c *APIClient) callTool(ctx context.Context, toolName string, args map[string]any) (json.RawMessage, error) {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil {
		return nil, clierrors.NewAuthError("loading token", err)
	}
	if token == nil || !token.IsValid() {
		return nil, &clierrors.NotAuthenticatedError{}
	}
	// The backend resolves the /mcp tenant only from the TenantGuid claim that API-key
	// tokens carry (McpTenantContextMiddleware); an email/password session token never
	// has it, so the call could only come back as a 401 that talks about API keys.
	if !auth.IsAPIKeyPrincipal(token) {
		return nil, clierrors.NewAuthError(fmt.Sprintf(
			"%s is only available to API-key sessions; the current session uses human sign-in. "+
				"Run \"ut login --api-key-auth\" (or --api-key-file with --api-secret-file) and retry", toolName), nil)
	}

	mcpPath := "/mcp"
	if res, isMCPOnly, bindErr := auth.ParseMCPResourceBinding(token.AccessToken); isMCPOnly {
		if bindErr != nil {
			return nil, clierrors.NewAuthError(bindErr.Error(), nil)
		}
		mcpPath = res.Path
	}

	var target requestTarget
	isDirectoryTool := strings.EqualFold(strings.TrimSpace(toolName), "uteamup_tenant_api_directory_get")
	if isDirectoryTool {
		sharedOrigin, originErr := security.Origin(c.baseURL)
		if originErr != nil {
			return nil, originErr
		}
		if _, hintErr := auth.ValidateCredentialTenantHint(token, c.tenant); hintErr != nil {
			return nil, hintErr
		}
		target = c.sharedTarget(sharedOrigin, c.tenantGUID(token))
	} else {
		target, err = c.resolveRequestTarget(ctx, token, mcpPath)
		if err != nil {
			return nil, err
		}
	}

	rpcReq := JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      c.nextRequestID(),
		Method:  "tools/call",
		Params:  ToolCallParams{Name: toolName, Arguments: args},
	}

	body, err := json.Marshal(rpcReq)
	if err != nil {
		return nil, fmt.Errorf("marshaling request: %w", err)
	}

	execute := func(t requestTarget) (json.RawMessage, error) {
		if err := auth.ValidateMCPTokenForTarget(token.AccessToken, t.origin, mcpPath); err != nil {
			return nil, err
		}
		var result json.RawMessage
		endpointURL := security.JoinAPIEndpoint(t.baseURL, mcpPath)
		httpClient := c.httpClientForOrigin(t.origin)

		err := RetryWithBackoff(ctx, c.logger, fmt.Sprintf("tool/%s", toolName), c.retryOptionsForRequest(http.MethodPost), func() error {
			req, err := http.NewRequestWithContext(ctx, "POST", endpointURL, bytes.NewReader(body))
			if err != nil {
				return fmt.Errorf("creating request: %w", err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("Authorization", "Bearer "+token.AccessToken)

			// Directory tool derives tenant solely from the persisted credential binding;
			// normal data tools send the resolved tenant context header.
			if !isDirectoryTool {
				tenantGUID := c.tenantGUID(token)
				if tenantGUID == "" {
					tenantGUID = t.tenantGUID
				}
				if tenantGUID != "" {
					req.Header.Set("X-Tenant-Guid", tenantGUID)
				}
			}

			c.logger.Debug("POST %s tool=%s tenant=%s", endpointURL, toolName, c.tenantGUID(token))

			resp, err := httpClient.Do(req)
			if err != nil {
				return fmt.Errorf("request failed: %w", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode >= 400 {
				respBody, readErr := security.ReadAll(resp.Body)
				if readErr != nil {
					return readErr
				}
				return clierrors.NewAPIError(resp.StatusCode, resp.Status, string(respBody))
			}

			// Handle SSE or plain JSON
			contentType := resp.Header.Get("Content-Type")
			if strings.Contains(contentType, "text/event-stream") {
				events, err := ParseSSE(resp.Body)
				if err != nil {
					return fmt.Errorf("parsing SSE: %w", err)
				}
				result = ExtractResult(events)
			} else {
				respBody, err := security.ReadAll(resp.Body)
				if err != nil {
					return fmt.Errorf("reading response: %w", err)
				}

				var rpcResp JSONRPCResponse
				if err := json.Unmarshal(respBody, &rpcResp); err != nil {
					autobug.ReportUnmarshalError("mcp/"+toolName, err)
					// If not valid JSON-RPC, return raw body
					result = json.RawMessage(respBody)
					return nil
				}

				if rpcResp.Error != nil {
					return clierrors.NewAPIError(rpcResp.Error.Code, "JSON-RPC Error", rpcResp.Error.Message)
				}
				result = rpcResp.Result
			}

			return nil
		})
		return result, err
	}

	result, err := execute(target)
	if err != nil {
		retryTarget, handledErr := c.handleDedicatedFailure(ctx, token, target, http.MethodPost, mcpPath, nil, err)
		if handledErr != nil {
			reportCallToolError(toolName, mcpPath, err)
			return nil, handledErr
		}
		result, err = execute(*retryTarget)
		if err != nil {
			reportCallToolError(toolName, mcpPath, err)
			return nil, err
		}
	}
	normalized, normErr := NormalizeToolResult(result)
	if normErr != nil {
		reportCallToolError(toolName, mcpPath, normErr)
		return nil, normErr
	}
	return normalized, nil
}

func reportServerAPIError(method, path string, err error) {
	var apiErr *clierrors.APIError
	if errors.As(err, &apiErr) {
		autobug.ReportHTTPServerError(method, path, apiErr.StatusCode, apiErr.Body)
	}
}

func reportCallToolError(toolName, mcpPath string, err error) {
	var apiErr *clierrors.APIError
	if !errors.As(err, &apiErr) {
		return
	}
	if apiErr.StatusCode < 0 {
		autobug.ReportMCPError(toolName, apiErr.StatusCode, apiErr.Body)
		return
	}
	autobug.ReportHTTPServerError(http.MethodPost, mcpPath, apiErr.StatusCode, apiErr.Body)
}

// NormalizeToolResult unwraps the first JSON text item from an MCP tools/call
// response so CLI output matches direct REST output. It accepts both a plain
// tool result and a full JSON-RPC envelope because backends may deliver either
// shape over SSE.
func NormalizeToolResult(payload json.RawMessage) (json.RawMessage, error) {
	if len(payload) == 0 {
		return nil, nil
	}

	var rpcResponse JSONRPCResponse
	if json.Unmarshal(payload, &rpcResponse) == nil && rpcResponse.JSONRPC == "2.0" {
		if rpcResponse.Error != nil {
			return nil, clierrors.NewAPIError(
				rpcResponse.Error.Code,
				"JSON-RPC Error",
				rpcResponse.Error.Message,
			)
		}
		payload = rpcResponse.Result
	}

	var toolResult ToolCallResult
	if json.Unmarshal(payload, &toolResult) != nil || len(toolResult.Content) == 0 {
		return payload, nil
	}

	var firstText string
	for _, item := range toolResult.Content {
		if item.Type != "text" {
			continue
		}
		if firstText == "" {
			firstText = item.Text
		}
		if json.Valid([]byte(item.Text)) {
			if toolResult.IsError {
				return nil, fmt.Errorf("tool returned an error: %s", boundedToolError(item.Text))
			}
			if clarification := operationalClarification(item.Text); clarification != "" {
				return nil, errors.New(boundedToolError(clarification))
			}
			return json.RawMessage(item.Text), nil
		}
	}

	if toolResult.IsError {
		return nil, fmt.Errorf("tool returned an error: %s", boundedToolError(firstText))
	}
	if firstText == "" {
		return payload, nil
	}
	encoded, err := json.Marshal(firstText)
	if err != nil {
		return nil, fmt.Errorf("encoding tool response: %w", err)
	}
	return encoded, nil
}

func operationalClarification(text string) string {
	var feedback struct {
		Code      string `json:"code"`
		Status    string `json:"status"`
		Saved     *bool  `json:"saved"`
		Questions []struct {
			Question string `json:"question"`
		} `json:"questions"`
	}
	if json.Unmarshal([]byte(text), &feedback) != nil || feedback.Code != "entry_validation_required" ||
		feedback.Saved == nil || *feedback.Saved {
		return ""
	}
	switch feedback.Status {
	case "needs_input", "review_input":
		var message strings.Builder
		message.WriteString("The record was not saved. Provide the requested details before retrying.")
		for _, question := range feedback.Questions {
			if question.Question != "" {
				message.WriteString("\n- ")
				message.WriteString(question.Question)
			}
		}
		return message.String()
	case "cancelled":
		return "The record was not saved. The request for more information was cancelled."
	default:
		return ""
	}
}

func boundedToolError(value string) string {
	const maxRunes = 2000
	runes := []rune(strings.TrimSpace(value))
	if len(runes) > maxRunes {
		return string(runes[:maxRunes])
	}
	return string(runes)
}

// CallREST sends a direct REST API request (used with email/password login auth).
// This mirrors how the frontend's apiCall() works.
//
// extraHeaders are applied AFTER the standard auth/tenant/CSRF headers so a
// caller can attach things like `Idempotency-Key` that the backend reads via
// `[FromHeader]`. Values must already be valid HTTP header strings; callers
// are responsible for any encoding.
func (c *APIClient) CallREST(ctx context.Context, method, path string, params map[string]any, extraHeaders map[string]string, actionName string) (json.RawMessage, error) {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil {
		return nil, clierrors.NewAuthError("loading token", err)
	}
	if token == nil || !token.IsValid() {
		return nil, &clierrors.NotAuthenticatedError{}
	}

	// For GET/DELETE, encode params as query string; for POST/PUT, send as JSON body
	var query string
	var bodyBytes []byte

	if method == "GET" || method == "DELETE" {
		query = buildQueryString(params, actionName)
	} else if bodyBytes, err = jsonBody(params); err != nil {
		return nil, err
	}

	return c.sendREST(ctx, method, path, query, bodyBytes, "application/json", token, extraHeaders)
}

// CallRESTJSON sends params as a JSON body whatever the method, for DELETE endpoints that
// bind a [FromBody] model (a query string there binds to nothing). Auth, tenant, CSRF and
// retry behaviour are the same as CallREST.
func (c *APIClient) CallRESTJSON(ctx context.Context, method, path string, params map[string]any, extraHeaders map[string]string) (json.RawMessage, error) {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil {
		return nil, clierrors.NewAuthError("loading token", err)
	}
	if token == nil || !token.IsValid() {
		return nil, &clierrors.NotAuthenticatedError{}
	}

	bodyBytes, err := jsonBody(params)
	if err != nil {
		return nil, err
	}
	return c.sendREST(ctx, method, path, "", bodyBytes, "application/json", token, extraHeaders)
}

// jsonBody marshals params without the positional id, which already sits in the URL.
// No params means no body.
func jsonBody(params map[string]any) ([]byte, error) {
	bodyParams := make(map[string]any)
	for k, v := range params {
		if k != "id" {
			bodyParams[k] = v
		}
	}
	if len(bodyParams) == 0 {
		return nil, nil
	}
	bodyBytes, err := json.Marshal(bodyParams)
	if err != nil {
		return nil, fmt.Errorf("marshaling body: %w", err)
	}
	return bodyBytes, nil
}

// CallRESTForm sends params as multipart/form-data fields for endpoints that bind a
// [FromForm] model (for example contract create and update). Keys are PascalCased and
// lists become repeated keys, matching the web app's FormData. Auth, tenant, CSRF and
// retry behaviour are the same as CallREST.
func (c *APIClient) CallRESTForm(ctx context.Context, method, path string, params map[string]any, extraHeaders map[string]string, objectFields ...string) (json.RawMessage, error) {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil {
		return nil, clierrors.NewAuthError("loading token", err)
	}
	if token == nil || !token.IsValid() {
		return nil, &clierrors.NotAuthenticatedError{}
	}

	bodyBytes, contentType, err := EncodeFormFields(params, objectFields...)
	if err != nil {
		return nil, err
	}
	return c.sendREST(ctx, method, path, "", bodyBytes, contentType, token, extraHeaders)
}

// EncodeFormFields builds a multipart/form-data body from request params. Nested objects
// are rejected unless explicitly allowed as one-level dotted binder fields.
// Silently losing a field would save the wrong record.
func EncodeFormFields(params map[string]any, objectFields ...string) ([]byte, string, error) {
	if len(objectFields) > 0 {
		var err error
		params, err = expandFormObjects(params, objectFields)
		if err != nil {
			return nil, "", err
		}
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if err := writeFormFields(writer, params); err != nil {
		return nil, "", err
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("building form body: %w", err)
	}
	return buf.Bytes(), writer.FormDataContentType(), nil
}

// writeFormFields writes params as PascalCased form fields in key order; lists become
// repeated keys, matching the web app's FormData.
func writeFormFields(writer *multipart.Writer, params map[string]any) error {
	keys := make([]string, 0, len(params))
	for key := range params {
		if key != "id" {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	for _, key := range keys {
		name := pascalCase(key)
		values, err := formValues(key, params[key])
		if err != nil {
			return err
		}
		for _, value := range values {
			if err := writer.WriteField(name, value); err != nil {
				return fmt.Errorf("building form body: %w", err)
			}
		}
	}
	return nil
}

func formValues(key string, value any) ([]string, error) {
	if list, ok := value.([]any); ok {
		values := make([]string, 0, len(list))
		for _, item := range list {
			if item == nil {
				continue
			}
			text, err := formScalar(key, item)
			if err != nil {
				return nil, err
			}
			values = append(values, text)
		}
		return values, nil
	}
	if value == nil {
		return nil, nil
	}
	text, err := formScalar(key, value)
	if err != nil {
		return nil, err
	}
	return []string{text}, nil
}

func formScalar(key string, value any) (string, error) {
	switch v := value.(type) {
	case string:
		return v, nil
	case bool:
		return strconv.FormatBool(v), nil
	case json.Number:
		return v.String(), nil
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	case int:
		return strconv.Itoa(v), nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	default:
		return "", fmt.Errorf("field %q cannot be sent as form data: only text, numbers, booleans and lists of them are supported", key)
	}
}

func pascalCase(key string) string {
	if key == "" {
		return key
	}
	return strings.ToUpper(key[:1]) + key[1:]
}

// sendRESTOnce performs one REST request with retries, auth, tenant and CSRF headers.
func (c *APIClient) sendRESTOnce(ctx context.Context, method, path, query string, bodyBytes []byte, contentType string, token *auth.TokenData, extraHeaders map[string]string) (json.RawMessage, error) {
	if err := ensureRESTTokenAllowed(token, redactSecretPath(path)); err != nil {
		return nil, err
	}
	target, err := c.resolveRequestTarget(ctx, token, path)
	if err != nil {
		return nil, err
	}

	// Sensor export paths carry a bearer-like token: keep it out of logs, errors and bug reports.
	logPath := redactSecretPath(path)

	execute := func(t requestTarget) (json.RawMessage, error) {
		var result json.RawMessage
		endpointURL := security.JoinAPIEndpoint(t.baseURL, path)
		fullURL := appendQueryString(endpointURL, query)
		httpClient := c.httpClientForOrigin(t.origin)

		err := RetryWithBackoff(ctx, c.logger, fmt.Sprintf("REST %s %s", method, logPath), c.retryOptionsForRequest(method), func() error {
			// Each attempt must start at byte zero. Reusing a consumed reader turns
			// an otherwise idempotent retry into an empty or truncated request.
			var bodyReader io.Reader
			if len(bodyBytes) > 0 {
				bodyReader = bytes.NewReader(bodyBytes)
			}
			req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
			if err != nil {
				return fmt.Errorf("creating request: %w", err)
			}
			req.Header.Set("Content-Type", contentType)
			req.Header.Set("Authorization", "Bearer "+token.AccessToken)
			// CSRF guard on mutating endpoints requires a non-simple-header marker —
			// the backend rejects any POST/PUT/PATCH/DELETE without
			// "X-Requested-With: XMLHttpRequest" with HTTP 400. The frontend
			// apiCall() sets it unconditionally; mirror that here so the CLI's
			// REST path (used by domains like bugsandfeatures update-status) isn't
			// silently blocked.
			req.Header.Set("X-Requested-With", "XMLHttpRequest")

			// Send tenant context headers (same as frontend apiCall), except /api/tenant/api-directory
			// derives the tenant from the credential binding unless an explicit override was set.
			isAPIDirectory := strings.EqualFold(strings.TrimRight(strings.TrimSpace(path), "/"), "/api/tenant/api-directory")
			if !isAPIDirectory {
				if tenantID := c.legacyTenantID(token); tenantID > 0 {
					req.Header.Set("X-Tenant-ID", fmt.Sprintf("%d", tenantID))
				}
				tenantGUID := c.tenantGUID(token)
				if tenantGUID == "" {
					tenantGUID = t.tenantGUID
				}
				if tenantGUID != "" {
					req.Header.Set("X-Tenant-Guid", tenantGUID)
				}
			} else if c.tenant != "" {
				req.Header.Set("X-Tenant-Guid", c.tenant)
			}

			// Caller-supplied headers (e.g. `Idempotency-Key` from a `HeaderName`
			// flag) win over the defaults; standard auth/tenant headers above
			// remain in place because callers don't set them.
			for k, v := range extraHeaders {
				req.Header.Set(k, v)
			}

			c.logger.Debug("%s %s tenant=%s", method, security.JoinAPIEndpoint(t.baseURL, logPath), c.tenantGUID(token))

			resp, err := httpClient.Do(req)
			if err != nil {
				return fmt.Errorf("request failed: %w", redactTransportError(path, err))
			}
			defer resp.Body.Close()

			respBody, err := security.ReadAll(resp.Body)
			if err != nil {
				return fmt.Errorf("reading response: %w", err)
			}

			if resp.StatusCode >= 400 {
				return clierrors.NewAPIError(resp.StatusCode, resp.Status, redactSecretText(path, string(respBody)))
			}

			result = json.RawMessage(respBody)
			return nil
		})
		return result, err
	}

	result, err := execute(target)
	if err != nil {
		retryTarget, handledErr := c.handleDedicatedFailure(ctx, token, target, method, path, extraHeaders, err)
		if handledErr != nil {
			reportServerAPIError(method, logPath, err)
			return nil, handledErr
		}
		result, err = execute(*retryTarget)
		if err != nil {
			reportServerAPIError(method, logPath, err)
			return nil, err
		}
	}
	return result, nil
}

// DownloadFile streams a backend-issued HTTPS download URL to a new local
// file through WriteDownloadFile.
func (c *APIClient) DownloadFile(ctx context.Context, rawURL, outputPath string) (int64, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return 0, fmt.Errorf("download URL must be an absolute HTTPS URL")
	}
	if !isAuthorizedBlobOrigin(parsed, c.trustedBlobOrigins) {
		return 0, fmt.Errorf("download URL origin is not trusted by the selected profile")
	}
	if err := EnsureDownloadOutputIsFree(outputPath); err != nil {
		return 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return 0, fmt.Errorf("creating download request: %w", err)
	}
	downloadClient := c.httpClient()
	downloadClient.Transport = security.Transport{Base: http.DefaultTransport.(*http.Transport).Clone(), Origin: parsed.Scheme + "://" + parsed.Host}
	resp, err := downloadClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("downloading attachment: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxUploadErrorBytes))
		return 0, fmt.Errorf("downloading attachment: %s", resp.Status)
	}
	if resp.ContentLength > maxDownloadBytes {
		return 0, fmt.Errorf("download exceeds the %d byte limit", maxDownloadBytes)
	}
	return WriteDownloadFile(outputPath, resp.Body)
}

func isAuthorizedBlobOrigin(parsed *url.URL, trustedOrigins []string) bool {
	origin, err := security.Origin(parsed.Scheme + "://" + parsed.Host)
	if err != nil {
		return false
	}

	host := strings.ToLower(parsed.Hostname())
	if parsed.Port() == "" || parsed.Port() == "443" {
		const suffix = ".blob.core.windows.net"
		account := strings.TrimSuffix(host, suffix)
		if account != host && len(account) >= 3 && len(account) <= 24 {
			validAccount := true
			for _, char := range account {
				if (char < 'a' || char > 'z') && (char < '0' || char > '9') {
					validAccount = false
					break
				}
			}
			if validAccount {
				return true
			}
		}
	}

	for _, trusted := range trustedOrigins {
		allowed, err := security.Origin(trusted)
		if err == nil && allowed == origin {
			return true
		}
	}
	return false
}

// WriteDownloadFile copies r to a new local file. Existing files are never
// overwritten, and the partial temporary file is removed when the copy fails
// or exceeds the download size limit.
func WriteDownloadFile(outputPath string, r io.Reader) (int64, error) {
	return writeDownloadFileWithLimit(outputPath, r, maxDownloadBytes)
}

// EnsureDownloadOutputIsFree fails when outputPath is blank or already exists,
// so callers can refuse before spending a request on a download.
func EnsureDownloadOutputIsFree(outputPath string) error {
	if strings.TrimSpace(outputPath) == "" {
		return fmt.Errorf("download output path is required")
	}
	root, err := security.OpenDirectory(filepath.Dir(outputPath))
	if err != nil {
		return fmt.Errorf("checking download output: %w", err)
	}
	defer root.Close()
	if _, err := root.Lstat(filepath.Base(outputPath)); err == nil {
		return fmt.Errorf("download output already exists: %s", outputPath)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("checking download output: %w", err)
	}
	return nil
}

func writeDownloadFileWithLimit(outputPath string, r io.Reader, limit int64) (int64, error) {
	if strings.TrimSpace(outputPath) == "" {
		return 0, fmt.Errorf("download output path is required")
	}
	root, err := security.OpenDirectory(filepath.Dir(outputPath))
	if err != nil {
		return 0, fmt.Errorf("checking download output: %w", err)
	}
	defer root.Close()
	name := filepath.Base(outputPath)
	if _, err := root.Lstat(name); err == nil {
		return 0, fmt.Errorf("download output already exists: %s", outputPath)
	} else if !os.IsNotExist(err) {
		return 0, fmt.Errorf("checking download output: %w", err)
	}

	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return 0, fmt.Errorf("creating temporary download: %w", err)
	}
	temporaryName := ".uteamup-download-" + hex.EncodeToString(nonce[:]) + ".part"
	temporary, err := root.OpenFile(temporaryName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return 0, fmt.Errorf("creating temporary download: %w", err)
	}
	keepTemporary := false
	defer func() {
		_ = temporary.Close()
		if !keepTemporary {
			_ = root.Remove(temporaryName)
		}
	}()

	written, err := io.Copy(temporary, io.LimitReader(r, limit+1))
	if err != nil {
		return 0, fmt.Errorf("writing download: %w", err)
	}
	if written > limit {
		return 0, fmt.Errorf("download exceeds the %d byte limit", limit)
	}
	if err := temporary.Close(); err != nil {
		return 0, fmt.Errorf("closing download: %w", err)
	}
	if _, err := root.Lstat(name); err == nil {
		return 0, fmt.Errorf("download output already exists: %s", outputPath)
	} else if !os.IsNotExist(err) {
		return 0, fmt.Errorf("checking download output: %w", err)
	}
	if err := root.Rename(temporaryName, name); err != nil {
		return 0, fmt.Errorf("finalizing download: %w", err)
	}
	keepTemporary = true
	return written, nil
}

// CallRESTUpload sends a multipart/form-data request with one local file as
// the body part named fileField, plus params on the query string (the body is
// owned by the multipart payload). It is the REST counterpart for endpoints
// that bind IFormFile — e.g. the stock CSV import. Auth, tenant, and CSRF
// headers mirror CallREST.
func (c *APIClient) CallRESTUpload(ctx context.Context, method, path, fileField, filePath string, params map[string]any, extraHeaders map[string]string, actionName string) (json.RawMessage, error) {
	return c.CallRESTUploadFiles(ctx, method, path, fileField, []string{filePath}, params, extraHeaders, actionName)
}

// maxMultipartUploadBytes caps the combined size of all files in one
// multipart upload. It matches the backend's 100 MB request size limit.
const maxMultipartUploadBytes = 100 * 1024 * 1024

// CallRESTUploadFiles sends one multipart/form-data request with every local
// file as a repeated body part named fileField, for endpoints that bind
// List<IFormFile> (e.g. journal image attach). The combined file size may not
// exceed 100 MB. Params travel on the query string; headers mirror CallREST.
func (c *APIClient) CallRESTUploadFiles(ctx context.Context, method, path, fileField string, filePaths []string, params map[string]any, extraHeaders map[string]string, actionName string) (json.RawMessage, error) {
	return c.callRESTMultipart(ctx, method, path, fileField, filePaths, params, nil, extraHeaders, actionName)
}

// CallRESTUploadForm sends one local file plus params as multipart/form-data fields
// in the same body, for endpoints that bind IFormFile together with a [FromForm]
// model (for example the SCADA log import). Field names follow CallRESTForm.
func (c *APIClient) CallRESTUploadForm(ctx context.Context, method, path, fileField, filePath string, params map[string]any, extraHeaders map[string]string, actionName string) (json.RawMessage, error) {
	return c.callRESTMultipart(ctx, method, path, fileField, []string{filePath}, nil, params, extraHeaders, actionName)
}

func (c *APIClient) callRESTMultipart(ctx context.Context, method, path, fileField string, filePaths []string, queryParams, formParams map[string]any, extraHeaders map[string]string, actionName string) (json.RawMessage, error) {
	if len(filePaths) == 0 {
		return nil, fmt.Errorf("at least one file is required")
	}
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil {
		return nil, clierrors.NewAuthError("loading token", err)
	}
	if token == nil || !token.IsValid() {
		return nil, &clierrors.NotAuthenticatedError{}
	}

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	var totalBytes int64
	fileNames := make([]string, 0, len(filePaths))
	for _, filePath := range filePaths {
		fileData, err := security.ReadFile(filePath, maxMultipartUploadBytes)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", filePath, err)
		}
		totalBytes += int64(len(fileData))
		if totalBytes > maxMultipartUploadBytes {
			return nil, fmt.Errorf("upload exceeds the %d byte request limit", maxMultipartUploadBytes)
		}
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, fileField, filepath.Base(filePath)))
		header.Set("Content-Type", uploadContentType(filePath))
		part, err := writer.CreatePart(header)
		if err != nil {
			return nil, fmt.Errorf("building multipart body: %w", err)
		}
		if _, err := part.Write(fileData); err != nil {
			return nil, fmt.Errorf("building multipart body: %w", err)
		}
		fileNames = append(fileNames, filepath.Base(filePath))
	}
	if err := writeFormFields(writer, formParams); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("building multipart body: %w", err)
	}

	if err := ensureRESTTokenAllowed(token, path); err != nil {
		return nil, err
	}
	target, err := c.resolveRequestTarget(ctx, token, path)
	if err != nil {
		return nil, err
	}
	query := buildQueryString(queryParams, actionName)

	execute := func(t requestTarget) (json.RawMessage, error) {
		var result json.RawMessage
		endpointURL := security.JoinAPIEndpoint(t.baseURL, path)
		fullURL := appendQueryString(endpointURL, query)
		httpClient := c.httpClientForOrigin(t.origin)

		err := RetryWithBackoff(ctx, c.logger, fmt.Sprintf("REST %s %s", method, path), c.retryOptionsForRequest(method), func() error {
			req, err := http.NewRequestWithContext(ctx, method, fullURL, bytes.NewReader(buf.Bytes()))
			if err != nil {
				return fmt.Errorf("creating request: %w", err)
			}
			req.Header.Set("Content-Type", writer.FormDataContentType())
			req.Header.Set("Authorization", "Bearer "+token.AccessToken)
			req.Header.Set("X-Requested-With", "XMLHttpRequest")

			if tenantID := c.legacyTenantID(token); tenantID > 0 {
				req.Header.Set("X-Tenant-ID", fmt.Sprintf("%d", tenantID))
			}
			if tenantGUID := c.tenantGUID(token); tenantGUID != "" {
				req.Header.Set("X-Tenant-Guid", tenantGUID)
			}

			for k, v := range extraHeaders {
				req.Header.Set(k, v)
			}

			c.logger.Debug("%s %s multipart files=%s tenant=%s", method, endpointURL, strings.Join(fileNames, ","), c.tenantGUID(token))

			resp, err := httpClient.Do(req)
			if err != nil {
				return fmt.Errorf("request failed: %w", err)
			}
			defer resp.Body.Close()

			respBody, err := security.ReadAll(resp.Body)
			if err != nil {
				return fmt.Errorf("reading response: %w", err)
			}

			if resp.StatusCode >= 400 {
				return clierrors.NewAPIError(resp.StatusCode, resp.Status, string(respBody))
			}

			result = json.RawMessage(respBody)
			return nil
		})
		return result, err
	}

	result, err := execute(target)
	if err != nil {
		retryTarget, handledErr := c.handleDedicatedFailure(ctx, token, target, method, path, extraHeaders, err)
		if handledErr != nil {
			reportServerAPIError(method, path, err)
			return nil, handledErr
		}
		result, err = execute(*retryTarget)
		if err != nil {
			reportServerAPIError(method, path, err)
			return nil, err
		}
	}
	return result, nil
}

func uploadContentType(filePath string) string {
	extension := strings.ToLower(filepath.Ext(filePath))
	known := map[string]string{
		".png":  "image/png",
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".gif":  "image/gif",
		".webp": "image/webp",
		".svg":  "image/svg+xml",
		".pdf":  "application/pdf",
		".doc":  "application/msword",
		".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
		".xls":  "application/vnd.ms-excel",
		".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		".ppt":  "application/vnd.ms-powerpoint",
		".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
		".txt":  "text/plain",
		".md":   "text/markdown",
		".csv":  "text/csv",
		".rtf":  "application/rtf",
		".json": "application/json",
		".xml":  "application/xml",
		".mp4":  "video/mp4",
		".mov":  "video/quicktime",
		".webm": "video/webm",
		".mkv":  "video/x-matroska",
	}
	if contentType, ok := known[extension]; ok {
		return contentType
	}
	if contentType := mime.TypeByExtension(extension); contentType != "" {
		return contentType
	}
	return "application/octet-stream"
}

// CallRESTUploadLimited uploads one local file without buffering the complete
// multipart payload in memory. The caller supplies the maximum accepted file
// size and the filename/content type exposed to the backend. Error bodies are
// deliberately not returned because provider failures may contain secrets or
// untrusted model output.
func (c *APIClient) CallRESTUploadLimited(
	ctx context.Context,
	method string,
	path string,
	fileField string,
	filePath string,
	uploadFileName string,
	contentType string,
	maxFileBytes int64,
	extraHeaders map[string]string,
) (json.RawMessage, error) {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil {
		return nil, clierrors.NewAuthError("loading token", err)
	}
	if token == nil || !token.IsValid() {
		return nil, &clierrors.NotAuthenticatedError{}
	}

	if err := validateUploadFile(filePath, maxFileBytes); err != nil {
		return nil, err
	}
	uploadFileName = safeUploadFileName(uploadFileName)
	if uploadFileName == "" {
		uploadFileName = "media.bin"
	}

	if err := ensureRESTTokenAllowed(token, path); err != nil {
		return nil, err
	}
	target, err := c.resolveRequestTarget(ctx, token, path)
	if err != nil {
		return nil, err
	}

	execute := func(t requestTarget) (json.RawMessage, error) {
		var result json.RawMessage
		endpointURL := security.JoinAPIEndpoint(t.baseURL, path)
		httpClient := c.httpClientForOrigin(t.origin)

		err := RetryWithBackoff(ctx, c.logger, fmt.Sprintf("REST %s %s", method, path), c.retryOptionsForMedia(method, path, extraHeaders), func() error {
			body, multipartContentType, streamErr := openMultipartFileStream(
				ctx,
				fileField,
				filePath,
				uploadFileName,
				contentType,
				maxFileBytes,
			)
			if streamErr != nil {
				return streamErr
			}
			defer body.Close()

			req, reqErr := http.NewRequestWithContext(ctx, method, endpointURL, body)
			if reqErr != nil {
				return fmt.Errorf("creating request: %w", reqErr)
			}
			req.Header.Set("Content-Type", multipartContentType)
			for key, value := range extraHeaders {
				req.Header.Set(key, value)
			}
			// Security-scoping headers always win over caller-supplied metadata.
			req.Header.Set("Authorization", "Bearer "+token.AccessToken)
			req.Header.Set("X-Requested-With", "XMLHttpRequest")
			if tenantGUID := c.tenantGUID(token); tenantGUID != "" {
				req.Header.Set("X-Tenant-Guid", tenantGUID)
			}

			c.logger.Debug("%s %s multipart upload", method, endpointURL)
			resp, requestErr := httpClient.Do(req)
			if requestErr != nil {
				return fmt.Errorf("request failed: %w", requestErr)
			}
			defer resp.Body.Close()

			if resp.StatusCode >= http.StatusBadRequest {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxUploadErrorBytes))
				return clierrors.NewAPIError(resp.StatusCode, resp.Status, "request rejected")
			}

			responseBody, readErr := io.ReadAll(io.LimitReader(resp.Body, maxUploadResponseBytes+1))
			if readErr != nil {
				return fmt.Errorf("reading response: %w", readErr)
			}
			if len(responseBody) > maxUploadResponseBytes {
				return fmt.Errorf("response exceeds %d bytes", maxUploadResponseBytes)
			}
			result = json.RawMessage(responseBody)
			return nil
		})
		return result, err
	}

	result, err := execute(target)
	if err != nil {
		retryTarget, handledErr := c.handleDedicatedFailure(ctx, token, target, method, path, extraHeaders, err)
		if handledErr != nil {
			reportServerAPIError(method, path, err)
			return nil, handledErr
		}
		result, err = execute(*retryTarget)
		if err != nil {
			reportServerAPIError(method, path, err)
			return nil, err
		}
	}
	return result, nil
}

func validateUploadFile(filePath string, maxFileBytes int64) error {
	if maxFileBytes <= 0 {
		return fmt.Errorf("maximum upload size must be positive")
	}
	info, err := os.Stat(filePath)
	if err != nil {
		return fmt.Errorf("reading upload file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("upload source must be a regular file")
	}
	if info.Size() == 0 {
		return fmt.Errorf("upload source is empty")
	}
	if info.Size() > maxFileBytes {
		return fmt.Errorf("upload source exceeds the %d byte limit", maxFileBytes)
	}
	return nil
}

func safeUploadFileName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, name)
	runes := []rune(name)
	if len(runes) > 200 {
		name = string(runes[:200])
	}
	return name
}

func openMultipartFileStream(
	ctx context.Context,
	fileField string,
	filePath string,
	uploadFileName string,
	contentType string,
	maxFileBytes int64,
) (io.ReadCloser, string, error) {
	reader, writer := io.Pipe()
	multipartWriter := multipart.NewWriter(writer)
	multipartContentType := multipartWriter.FormDataContentType()

	go func() {
		defer func() {
			_ = multipartWriter.Close()
			_ = writer.Close()
		}()

		file, err := security.OpenRegular(filePath, maxFileBytes)
		if err != nil {
			_ = writer.CloseWithError(fmt.Errorf("opening upload file: %w", err))
			return
		}
		defer file.Close()

		partHeader := make(textproto.MIMEHeader)
		partHeader.Set("Content-Disposition", fmt.Sprintf(`form-data; name=%q; filename=%q`, fileField, uploadFileName))
		partHeader.Set("Content-Type", contentType)
		part, err := multipartWriter.CreatePart(partHeader)
		if err != nil {
			_ = writer.CloseWithError(fmt.Errorf("creating multipart file: %w", err))
			return
		}

		written, err := io.Copy(part, io.LimitReader(file, maxFileBytes+1))
		if err != nil {
			_ = writer.CloseWithError(fmt.Errorf("streaming upload file: %w", err))
			return
		}
		if written > maxFileBytes {
			_ = writer.CloseWithError(fmt.Errorf("upload source exceeds the %d byte limit", maxFileBytes))
			return
		}

		select {
		case <-ctx.Done():
			_ = writer.CloseWithError(ctx.Err())
		default:
		}
	}()

	return reader, multipartContentType, nil
}

// buildQueryString converts params to URL query string for GET requests.
func buildQueryString(params map[string]any, actionName string) string {
	if len(params) == 0 {
		return ""
	}

	values := url.Values{}
	for k, v := range params {
		if k == "id" {
			continue
		}
		if k == "query" && actionName == "search" {
			k = "search"
		}
		values.Set(k, fmt.Sprint(v))
	}
	return values.Encode()
}

func appendQueryString(rawURL, query string) string {
	if query == "" {
		return rawURL
	}
	if strings.HasSuffix(rawURL, "?") || strings.HasSuffix(rawURL, "&") {
		return rawURL + query
	}
	if strings.Contains(rawURL, "?") {
		return rawURL + "&" + query
	}
	return rawURL + "?" + query
}

func (c *APIClient) WithProfile(profile string) *APIClient {
	c.mu.Lock()
	if c.profile != profile {
		c.resolvedRoute = nil
	}
	c.profile = profile
	c.mu.Unlock()
	return c
}

// WithTrustedBlobOrigins allows downloads from custom Blob endpoints explicitly
// trusted by the selected config profile. Entries are exact HTTPS origins.
func (c *APIClient) WithTrustedBlobOrigins(origins []string) *APIClient {
	c.trustedBlobOrigins = append([]string(nil), origins...)
	return c
}

// WithTimeout replaces the request timeout, for the few calls that outlast the profile default.
func (c *APIClient) WithTimeout(timeout time.Duration) *APIClient {
	c.timeout = timeout
	return c
}

// WithTenant pins the tenant a request names, overriding the one saved with the login: the profile's
// tenantGuid or UTEAMUP_TENANT_GUID. The backend still refuses a tenant the caller is not a member of.
func (c *APIClient) WithTenant(tenantGUID string) *APIClient {
	c.mu.Lock()
	next := strings.TrimSpace(tenantGUID)
	if !strings.EqualFold(c.tenant, next) {
		c.resolvedRoute = nil
	}
	c.tenant = next
	c.mu.Unlock()
	return c
}

// WithMinimumTimeout raises a shorter configured timeout for a slow request. A longer one is kept.
func (c *APIClient) WithMinimumTimeout(minimum time.Duration) *APIClient {
	c.timeout = max(c.timeout, minimum)
	return c
}

// SelectedTenantGUID resolves the same profile and tenant override as a REST read.
func (c *APIClient) SelectedTenantGUID() (string, error) {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil || token == nil || !token.IsValid() {
		return "", &clierrors.NotAuthenticatedError{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.tenantGUID(token), nil
}

// SessionPrincipal reports whether the current session is a signed-in person or an API key.
// Both are false when the saved session does not prove either one.
func (c *APIClient) SessionPrincipal() (person, apiKey bool, err error) {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil {
		return false, false, clierrors.NewAuthError("loading token", err)
	}
	if token == nil || !token.IsValid() {
		return false, false, &clierrors.NotAuthenticatedError{}
	}
	apiKey = auth.IsAPIKeyPrincipal(token)
	return !apiKey && token.IsUserSession(), apiKey, nil
}

// IsAPIKeySession reports whether requests run as an API key instead of a signed-in person.
func (c *APIClient) IsAPIKeySession() (bool, error) {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil || token == nil || !token.IsValid() {
		return false, &clierrors.NotAuthenticatedError{}
	}
	return auth.IsAPIKeyPrincipal(token), nil
}

// EnsureTimeout raises the request timeout to at least the given value and never lowers it.
func (c *APIClient) EnsureTimeout(minimum time.Duration) {
	if c.timeout > 0 && c.timeout < minimum {
		c.timeout = minimum
	}
}

func (c *APIClient) tenantGUID(token *auth.TokenData) string {
	if c.tenant != "" {
		return c.tenant
	}
	return token.TenantGUID
}

// legacyTenantID is the login's numeric tenant id, withheld when an override names another tenant so
// the request never carries two different tenants.
func (c *APIClient) legacyTenantID(token *auth.TokenData) int {
	if c.tenant != "" && !strings.EqualFold(c.tenant, token.TenantGUID) {
		return 0
	}
	return token.TenantID
}

// CallRESTDownload keeps authenticated file bodies out of the JSON response buffer.
func (c *APIClient) CallRESTDownload(ctx context.Context, method, path, outputPath string, params map[string]any, headers map[string]string, action string) (int64, error) {
	return c.CallRESTDownloadChecked(ctx, method, path, outputPath, params, headers, action, nil)
}

// CallRESTDownloadChecked lets the caller refuse a successful answer by its status and headers
// before anything is written. The caller must not read the body.
func (c *APIClient) CallRESTDownloadChecked(ctx context.Context, method, path, outputPath string, params map[string]any, headers map[string]string, action string, check func(*http.Response) error) (int64, error) {
	token, err := auth.LoadTokenForOrigin(c.baseURL, c.profile)
	if err != nil {
		return 0, err
	}
	if !token.IsValid() {
		return 0, &clierrors.NotAuthenticatedError{}
	}
	if err := ensureRESTTokenAllowed(token, path); err != nil {
		return 0, err
	}
	target, err := c.resolveRequestTarget(ctx, token, path)
	if err != nil {
		return 0, err
	}

	var query string
	var bodyBytes []byte
	if method == http.MethodGet || method == http.MethodDelete {
		query = buildQueryString(params, action)
	} else {
		bodyParams := make(map[string]any)
		for key, value := range params {
			if key != "id" {
				bodyParams[key] = value
			}
		}
		encoded, err := json.Marshal(bodyParams)
		if err != nil {
			return 0, fmt.Errorf("marshaling download request: %w", err)
		}
		bodyBytes = encoded
	}

	execute := func(t requestTarget) (int64, error) {
		fullURL := appendQueryString(security.JoinAPIEndpoint(t.baseURL, path), query)
		var body io.Reader
		if len(bodyBytes) > 0 {
			body = bytes.NewReader(bodyBytes)
		}
		request, err := http.NewRequestWithContext(ctx, method, fullURL, body)
		if err != nil {
			return 0, err
		}
		if body != nil {
			request.Header.Set("Content-Type", "application/json")
		}
		for name, value := range headers {
			request.Header.Set(name, value)
		}
		request.Header.Set("Authorization", "Bearer "+token.AccessToken)
		request.Header.Set("X-Requested-With", "XMLHttpRequest")
		if tenantGUID := c.tenantGUID(token); tenantGUID != "" {
			request.Header.Set("X-Tenant-Guid", tenantGUID)
		}
		response, err := c.httpClientForOrigin(t.origin).Do(request)
		if err != nil {
			return 0, err
		}
		defer response.Body.Close()
		if response.StatusCode >= 400 {
			respBody, readErr := security.ReadAll(response.Body)
			if readErr != nil {
				return 0, readErr
			}
			return 0, clierrors.NewAPIError(response.StatusCode, response.Status, string(respBody))
		}
		if response.ContentLength > maxDownloadBytes {
			return 0, fmt.Errorf("download exceeds limit")
		}
		if check != nil {
			if err := check(response); err != nil {
				return 0, err
			}
		}
		return WriteDownloadFile(outputPath, response.Body)
	}

	written, err := execute(target)
	if err != nil {
		retryTarget, handledErr := c.handleDedicatedFailure(ctx, token, target, method, path, headers, err)
		if handledErr != nil {
			reportServerAPIError(method, path, err)
			return 0, handledErr
		}
		written, err = execute(*retryTarget)
		if err != nil {
			reportServerAPIError(method, path, err)
			return 0, err
		}
	}
	return written, nil
}
