package autobug

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type capturedRequest struct {
	Method  string
	Path    string
	Headers http.Header
	Body    []byte
}

func TestDefaultReporterDisabledDuringGoTest(t *testing.T) {
	t.Setenv("UTEAMUP_AUTO_BUG_ALLOW_LOCALHOST", "true")
	t.Setenv("UTEAMUP_AUTO_BUG_ENABLED", "")

	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	Configure(Options{
		BaseURL: server.URL,
		Version: "1.0.0",
	})
	ReportHTTPServerError("GET", "/api/asset", http.StatusInternalServerError, "boom")

	if hits.Load() != 0 {
		t.Fatalf("expected 0 requests when running under go test, got %d", hits.Load())
	}
}

func TestEnvDisableAndLocalhostGuards(t *testing.T) {
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path == "/api/bugsandfeatures/anon-token" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"anon-tok","expiresAtUtc":"2099-01-01T00:00:00Z"}`))
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	// 1. Localhost blocked by default when UTEAMUP_AUTO_BUG_ALLOW_LOCALHOST is unset.
	t.Setenv("UTEAMUP_AUTO_BUG_ALLOW_LOCALHOST", "")
	t.Setenv("UTEAMUP_AUTO_BUG_ENABLED", "")
	r := newReporter(Options{BaseURL: server.URL, Version: "1.2.3"}, true)
	r.ReportHTTPServerError("GET", "/api/asset", http.StatusInternalServerError, "boom")
	if hits.Load() != 0 {
		t.Fatalf("expected localhost to be skipped by default, got %d hits", hits.Load())
	}

	// 2. Disabled explicitly via UTEAMUP_AUTO_BUG_ENABLED even when localhost is allowed.
	t.Setenv("UTEAMUP_AUTO_BUG_ALLOW_LOCALHOST", "true")
	for _, disabledVal := range []string{"false", "0", "no", "FALSE"} {
		t.Setenv("UTEAMUP_AUTO_BUG_ENABLED", disabledVal)
		r2 := newReporter(Options{BaseURL: server.URL, Version: "1.2.3"}, true)
		r2.ReportHTTPServerError("GET", "/api/asset", http.StatusInternalServerError, "boom")
	}
	if hits.Load() != 0 {
		t.Fatalf("expected UTEAMUP_AUTO_BUG_ENABLED disable values to block sends, got %d hits", hits.Load())
	}
}

func TestBearer401FallsBackToAnonToken(t *testing.T) {
	t.Setenv("UTEAMUP_AUTO_BUG_ALLOW_LOCALHOST", "true")
	t.Setenv("UTEAMUP_AUTO_BUG_ENABLED", "")

	var (
		mu       sync.Mutex
		requests []capturedRequest
	)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		requests = append(requests, capturedRequest{
			Method:  r.Method,
			Path:    r.URL.Path,
			Headers: r.Header.Clone(),
			Body:    body,
		})
		mu.Unlock()

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/bugsandfeatures" && r.Header.Get("Authorization") != "":
			w.WriteHeader(http.StatusUnauthorized)
		case r.Method == http.MethodGet && r.URL.Path == "/api/bugsandfeatures/anon-token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"signed-anon-token-abc","expiresAtUtc":"2099-01-01T00:00:00Z"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/bugsandfeatures":
			if r.Header.Get("X-Anon-Capture-Token") != "signed-anon-token-abc" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.WriteHeader(http.StatusAccepted)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	tenantGUID := "11111111-2222-4333-8444-555555555555"
	r := newReporter(Options{
		BaseURL:            server.URL,
		Version:            "6.25.1",
		TokenProvider:      func() string { return "expired-bearer-token" },
		TenantGUIDProvider: func() string { return tenantGUID },
	}, true)

	r.ReportHTTPServerError("GET", "/api/workorder", http.StatusInternalServerError, "database failure")

	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 3 {
		t.Fatalf("expected 3 requests (bearer POST -> anon-token GET -> anon POST), got %d", len(requests))
	}

	first := requests[0]
	if first.Method != http.MethodPost || first.Path != "/api/bugsandfeatures" {
		t.Fatalf("first request = %s %s", first.Method, first.Path)
	}
	if first.Headers.Get("Authorization") != "Bearer expired-bearer-token" {
		t.Fatalf("first Authorization = %q", first.Headers.Get("Authorization"))
	}
	if first.Headers.Get("X-Requested-With") != "XMLHttpRequest" {
		t.Fatalf("missing X-Requested-With header on first request")
	}
	uuidRe := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	if !uuidRe.MatchString(first.Headers.Get("Idempotency-Key")) {
		t.Fatalf("invalid Idempotency-Key %q", first.Headers.Get("Idempotency-Key"))
	}

	second := requests[1]
	if second.Method != http.MethodGet || second.Path != "/api/bugsandfeatures/anon-token" {
		t.Fatalf("second request = %s %s", second.Method, second.Path)
	}
	if second.Headers.Get("Authorization") != "" {
		t.Fatalf("anon-token GET must not send Authorization header")
	}

	third := requests[2]
	if third.Method != http.MethodPost || third.Path != "/api/bugsandfeatures" {
		t.Fatalf("third request = %s %s", third.Method, third.Path)
	}
	if third.Headers.Get("Authorization") != "" {
		t.Fatalf("anonymous fallback POST must not send Authorization header")
	}
	if third.Headers.Get("X-Anon-Capture-Token") != "signed-anon-token-abc" {
		t.Fatalf("third X-Anon-Capture-Token = %q", third.Headers.Get("X-Anon-Capture-Token"))
	}
	if third.Headers.Get("X-Requested-With") != "XMLHttpRequest" {
		t.Fatalf("missing X-Requested-With header on fallback request")
	}
	if third.Headers.Get("User-Agent") != second.Headers.Get("User-Agent") {
		t.Fatalf("User-Agent mismatch between anon-token (%q) and POST (%q)",
			second.Headers.Get("User-Agent"), third.Headers.Get("User-Agent"))
	}

	var payload bugReportPayload
	if err := json.Unmarshal(third.Body, &payload); err != nil {
		t.Fatalf("unmarshaling payload: %v", err)
	}
	if payload.Source != "CliAuto" || payload.Platform != "Cli" || payload.Type != "Bug" {
		t.Fatalf("unexpected payload metadata: %+v", payload)
	}
	if payload.Severity != "High" || payload.Environment != "Localhost" || payload.AppVersion != "6.25.1" {
		t.Fatalf("unexpected payload fields: %+v", payload)
	}
	if payload.TenantGuidHint != tenantGUID {
		t.Fatalf("tenantGuidHint = %q, want %q", payload.TenantGuidHint, tenantGUID)
	}
	if !strings.HasPrefix(payload.Title, "[auto] CLI ") {
		t.Fatalf("title = %q, want [auto] CLI prefix", payload.Title)
	}
}

func TestStatusFilteringAndLoopPrevention(t *testing.T) {
	t.Setenv("UTEAMUP_AUTO_BUG_ALLOW_LOCALHOST", "true")
	t.Setenv("UTEAMUP_AUTO_BUG_ENABLED", "")

	var (
		mu       sync.Mutex
		payloads []bugReportPayload
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/bugsandfeatures/anon-token" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"anon-tok","expiresAtUtc":"2099-01-01T00:00:00Z"}`))
			return
		}
		var p bugReportPayload
		_ = json.NewDecoder(r.Body).Decode(&p)
		mu.Lock()
		payloads = append(payloads, p)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	r := newReporter(Options{BaseURL: server.URL, Version: "1.0.0"}, true)

	// Loop prevention: /api/bugsandfeatures paths must never be reported.
	r.ReportHTTPServerError("POST", "/api/bugsandfeatures", http.StatusInternalServerError, "self error")
	r.ReportHTTPServerError("GET", "/api/bugsandfeatures/anon-token", http.StatusBadGateway, "self error")
	r.ReportHTTPServerError("PATCH", "/api/bugsandfeatures/abc/status?foo=bar", http.StatusGatewayTimeout, "self error")

	// Non-reportable status codes (4xx and 503 maintenance/freeze) must be skipped.
	for _, status := range []int{200, 400, 401, 403, 404, 409, 429, 503} {
		r.ReportHTTPServerError("GET", "/api/asset", status, "expected client/maintenance error")
	}

	// Reportable server errors: 500, 502, 504.
	r.ReportHTTPServerError("GET", "/api/asset", http.StatusInternalServerError, "err 500")
	r.ReportHTTPServerError("POST", "/api/workorder", http.StatusBadGateway, "err 502")
	r.ReportHTTPServerError("PUT", "/api/part", http.StatusGatewayTimeout, "err 504")

	mu.Lock()
	defer mu.Unlock()
	if len(payloads) != 3 {
		t.Fatalf("expected exactly 3 reports (500, 502, 504), got %d: %+v", len(payloads), payloads)
	}
	wantTypes := []string{"HTTP500", "HTTP502", "HTTP504"}
	for i, want := range wantTypes {
		if payloads[i].ExceptionType != want {
			t.Errorf("payload[%d].ExceptionType = %q, want %q", i, payloads[i].ExceptionType, want)
		}
	}
}

func TestPanicPayloadShapeAndRedaction(t *testing.T) {
	t.Setenv("UTEAMUP_AUTO_BUG_ALLOW_LOCALHOST", "true")
	t.Setenv("UTEAMUP_AUTO_BUG_ENABLED", "")

	var (
		mu      sync.Mutex
		payload bugReportPayload
		count   int
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/bugsandfeatures/anon-token" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"anon-tok","expiresAtUtc":"2099-01-01T00:00:00Z"}`))
			return
		}
		mu.Lock()
		_ = json.NewDecoder(r.Body).Decode(&payload)
		count++
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	r := newReporter(Options{
		BaseURL:            server.URL,
		Version:            "6.26.0",
		TenantGUIDProvider: func() string { return "not-a-valid-guid" },
	}, true)

	rawJWT := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiJ1c2VyMTIzIn0.signatureSecretValue123"
	panicMsg := "nil pointer with Bearer top-secret-bearer and apiKey=key-secret-999"
	stack := []byte("goroutine 1 [running]:\nmain.go:42 https://blob.example/file?sig=sas-secret-777\n" +
		"/api/mcp/upload-tickets/ticket-secret-888\n" +
		"jwt=" + rawJWT + "\npassword=super-secret-pass")

	r.ReportPanic(panicMsg, stack)

	mu.Lock()
	defer mu.Unlock()
	if count != 1 {
		t.Fatalf("expected 1 panic report, got %d", count)
	}
	if payload.Type != "Bug" || payload.Severity != "Critical" || payload.Source != "CliAuto" || payload.Platform != "Cli" {
		t.Fatalf("unexpected panic metadata: %+v", payload)
	}
	if !strings.HasPrefix(payload.Title, "[auto] CLI ") {
		t.Fatalf("panic title = %q, want [auto] CLI prefix", payload.Title)
	}
	if payload.ExceptionType != "Panic" || payload.RoutePath != "cli/panic" {
		t.Fatalf("unexpected exceptionType/routePath: %q / %q", payload.ExceptionType, payload.RoutePath)
	}
	if payload.TenantGuidHint != "" {
		t.Fatalf("invalid tenantGuidHint should be omitted, got %q", payload.TenantGuidHint)
	}

	combined := payload.Title + "\n" + payload.Description
	for _, secret := range []string{
		"top-secret-bearer",
		"key-secret-999",
		"sas-secret-777",
		"ticket-secret-888",
		"signatureSecretValue123",
		"super-secret-pass",
	} {
		if strings.Contains(combined, secret) {
			t.Errorf("secret %q leaked into report payload:\n%s", secret, combined)
		}
	}
}

func TestDeduplicationAndMCPAndUnmarshalHelpers(t *testing.T) {
	t.Setenv("UTEAMUP_AUTO_BUG_ALLOW_LOCALHOST", "true")
	t.Setenv("UTEAMUP_AUTO_BUG_ENABLED", "")

	var (
		mu       sync.Mutex
		payloads []bugReportPayload
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/bugsandfeatures/anon-token" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"token":"anon-tok","expiresAtUtc":"` + time.Now().UTC().Add(10*time.Minute).Format(time.RFC3339) + `"}`))
			return
		}
		var p bugReportPayload
		_ = json.NewDecoder(r.Body).Decode(&p)
		mu.Lock()
		payloads = append(payloads, p)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	r := newReporter(Options{BaseURL: server.URL, Version: "6.26.0"}, true)

	// Duplicate HTTP errors in the same CLI invocation collapse to one report.
	r.ReportHTTPServerError("GET", "/api/asset?token=leak-1", http.StatusInternalServerError, "first")
	r.ReportHTTPServerError("GET", "/api/asset?token=leak-2", http.StatusInternalServerError, "second")

	// MCP errors: -32603 and -32700 reported; -32602 skipped.
	r.ReportMCPError("uteamup_asset_list", -32602, "invalid params")
	r.ReportMCPError("uteamup_asset_list", -32603, "internal crash")
	r.ReportMCPError("uteamup_asset_list", -32603, "duplicate internal crash")
	r.ReportMCPError("uteamup_asset_list", -32700, "parse failure")

	// Unmarshal errors.
	r.ReportUnmarshalError("asset/list/poll-status", errors.New("invalid character '<'"))
	r.ReportUnmarshalError("asset/list/poll-status", nil)

	mu.Lock()
	defer mu.Unlock()
	if len(payloads) != 4 {
		t.Fatalf("expected 4 deduplicated reports (1 HTTP + 2 MCP + 1 unmarshal), got %d: %+v", len(payloads), payloads)
	}
	if strings.Contains(payloads[0].RoutePath, "leak-1") || strings.Contains(payloads[0].Title, "leak-1") {
		t.Fatalf("query string secret leaked in route/title: %+v", payloads[0])
	}
	if payloads[1].ExceptionType != "MCPInternalError" {
		t.Errorf("payload[1].ExceptionType = %q, want MCPInternalError", payloads[1].ExceptionType)
	}
	if payloads[2].ExceptionType != "MCPParseError" {
		t.Errorf("payload[2].ExceptionType = %q, want MCPParseError", payloads[2].ExceptionType)
	}
	if payloads[3].ExceptionType != "UnmarshalError" {
		t.Errorf("payload[3].ExceptionType = %q, want UnmarshalError", payloads[3].ExceptionType)
	}
}

func TestResolveEnvironment(t *testing.T) {
	cases := []struct {
		url  string
		want string
	}{
		{"https://api.uteamup.com", "Production"},
		{"https://vesturberg.api.uteamup.com", "Production"},
		{"https://devback.uteamup.com", "Development"},
		{"https://staging.uteamup.com", "Staging"},
		{"https://localhost:5002", "Localhost"},
		{"http://127.0.0.1:8080", "Localhost"},
		{"https://custom.example.org", "Unknown"},
	}
	for _, tc := range cases {
		if got := resolveEnvironment(tc.url); got != tc.want {
			t.Errorf("resolveEnvironment(%q) = %q, want %q", tc.url, got, tc.want)
		}
	}
}
