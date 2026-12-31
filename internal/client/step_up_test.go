package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/logging"
)

type stepUpServer struct {
	refusal   string // body of the first 401
	challenge string // what the server asks for
	accept    bool
	proofs    []map[string]any
	changes   []string // body + grant of each protected request
}

func (s *stepUpServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == stepUpPath {
		var proof map[string]any
		_ = json.Unmarshal(body, &proof)
		s.proofs = append(s.proofs, proof)
		switch {
		case len(proof) == 1:
			_, _ = io.WriteString(w, s.challenge)
		case s.accept:
			_, _ = io.WriteString(w, `{"grant":"one-use"}`)
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"code":"STEP_UP_FAILED"}`)
		}
		return
	}
	grant := r.Header.Get(stepUpHeader)
	s.changes = append(s.changes, string(body)+"|"+grant)
	if grant != "one-use" {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, s.refusal)
		return
	}
	_, _ = io.WriteString(w, `{"ok":true}`)
}

func stepUpClient(t *testing.T, handler http.Handler, method string, prompt StepUpPrompt) *APIClient {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("UTEAMUP_WEB_BASE_URL", "https://app.example.com")
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "test-token", AuthMethod: method, ExpiresAt: time.Now().Add(time.Hour), TenantGUID: "b966b8c7-04a4-45d4-aa51-519ecf2ef13a"}); err != nil {
		t.Fatal(err)
	}
	return NewAPIClient(server.URL, 5*time.Second, true, RetryOptions{}, logging.New(logging.LevelError)).WithStepUpPrompt(prompt)
}

func TestStepUpAsksThePersonAndSendsTheSameChangeOnce(t *testing.T) {
	for _, tc := range []struct {
		name, path, refusal, challenge, purpose string
		answers                                 []string
		want                                    map[string]any
	}{
		{"named purpose with second factor", "/api/tenant-approval-settings", `{"code":"STEP_UP_REQUIRED","purpose":"tenant-admin"}`,
			`{"requiresPassword":true,"requiresMfa":true}`, "tenant-admin", []string{" kept as typed ", " 123456 "},
			map[string]any{"password": " kept as typed ", "code": "123456"}},
		{"ownership names no purpose", "/api/tenant/x/change-owner", `{"Code":"STEP_UP_REQUIRED"}`,
			`{"requiresPassword":true}`, "tenant-member-admin", []string{"answer"}, map[string]any{"password": "answer"}},
		{"billing with emailed code", "/api/billing/orders", `{"code":"STEP_UP_REQUIRED","purpose":"tenant-admin"}`,
			`{"requiresEmailCode":true,"challengeToken":"c1"}`, "tenant-admin", []string{"654321"},
			map[string]any{"code": "654321", "challengeToken": "c1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := &stepUpServer{refusal: tc.refusal, challenge: tc.challenge, accept: true}
			asked := 0
			api := stepUpClient(t, server, "login", func(string) (string, error) {
				asked++
				return tc.answers[asked-1], nil
			})
			result, err := api.CallREST(context.Background(), "POST", tc.path, map[string]any{"a": 1}, nil, "")
			if err != nil || string(result) != `{"ok":true}` {
				t.Fatalf("result=%s err=%v", result, err)
			}
			if asked != len(tc.answers) || len(server.proofs) != 2 || server.proofs[0]["purpose"] != tc.purpose || server.proofs[1]["purpose"] != tc.purpose {
				t.Fatalf("asked=%d proofs=%v", asked, server.proofs)
			}
			for key, value := range tc.want {
				if server.proofs[1][key] != value {
					t.Errorf("%s = %v, want %v", key, server.proofs[1][key], value)
				}
			}
			if len(server.changes) != 2 || server.changes[0] != `{"a":1}|` || server.changes[1] != `{"a":1}|one-use` {
				t.Fatalf("changes = %v", server.changes)
			}
		})
	}
}

func TestStepUpFailsClosed(t *testing.T) {
	const adminRefusal = `{"code":"STEP_UP_REQUIRED","purpose":"tenant-admin"}`
	answer := func(string) (string, error) { return "answer", nil }
	for _, tc := range []struct {
		name, session, refusal, challenge string
		prompt                            StepUpPrompt
		proofs                            int
		link                              bool
	}{
		{"API key", "apikey", adminRefusal, `{"requiresPassword":true}`, answer, 0, true},
		{"unproven session", "", adminRefusal, `{"requiresPassword":true}`, answer, 0, true},
		{"no terminal", "browser", adminRefusal, `{"requiresPassword":true}`, nil, 0, true},
		{"unknown purpose", "login", `{"code":"STEP_UP_REQUIRED","purpose":"account-close"}`, `{"requiresPassword":true}`, answer, 0, true},
		{"unknown challenge", "login", adminRefusal, `{}`, answer, 1, true},
		{"cancelled", "login", adminRefusal, `{"requiresPassword":true}`, func(string) (string, error) { return "", io.EOF }, 1, false},
		{"wrong answer is not repeated", "login", adminRefusal, `{"requiresPassword":true}`, answer, 2, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := &stepUpServer{refusal: tc.refusal, challenge: tc.challenge}
			api := stepUpClient(t, server, tc.session, tc.prompt)
			_, err := api.CallREST(context.Background(), "PUT", "/api/tenant-approval-settings", map[string]any{"a": 1}, nil, "")
			if err == nil || !strings.Contains(err.Error(), "Nothing was changed") {
				t.Fatalf("err = %v", err)
			}
			if len(server.changes) != 1 || len(server.proofs) != tc.proofs {
				t.Fatalf("changes=%v proofs=%d", server.changes, len(server.proofs))
			}
			if got := clierrors.PersonLink(err); (got == "https://app.example.com") != tc.link {
				t.Errorf("link = %q", got)
			}
			if strings.Contains(logging.SafeDiagnostic(err.Error()), "REDACTED") {
				t.Errorf("message loses words to redaction: %v", err)
			}
		})
	}
}

func TestStepUpDoesNotLoopWhenTheGrantIsRefused(t *testing.T) {
	server := &stepUpServer{refusal: `{"code":"STEP_UP_REQUIRED","purpose":"tenant-admin"}`, challenge: `{"requiresPassword":true}`, accept: true}
	api := stepUpClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(stepUpHeader) != "" {
			r.Header.Set(stepUpHeader, "stale")
		}
		server.ServeHTTP(w, r)
	}), "login", func(string) (string, error) { return "answer", nil })
	_, err := api.CallREST(context.Background(), "DELETE", "/api/role/1", nil, nil, "")
	var apiErr *clierrors.APIError
	if !errors.As(err, &apiErr) || len(server.changes) != 2 || len(server.proofs) != 2 {
		t.Fatalf("err=%v changes=%v proofs=%d", err, server.changes, len(server.proofs))
	}
}

func TestRefusedApprovalKeepsTheFinishLink(t *testing.T) {
	const link = "https://app.uteamup.com/stock/approvals?partRequest=11111111-1111-4111-8111-111111111111"
	for _, tc := range []struct{ name, body, want string }{
		{"key", `{"code":"approval_requires_person","message":"m","finishUrl":"` + link + `"}`, link},
		{"requester", `{"code":"approval_requires_second_person","finishUrl":"` + link + `"}`, link},
		{"owner choice", `{"code":"self_approval_choice_required","finishUrl":"` + link + `"}`, link},
		{"stock protection", `{"code":"stock_protection_required","finishPath":"/stock/settings"}`, "https://app.example.com/stock/settings"},
		{"other site path", `{"code":"stock_protection_required","finishPath":"//evil.example"}`, ""},
		{"plain http", `{"code":"approval_requires_person","finishUrl":"http://app.uteamup.com/x"}`, ""},
		{"credentials in link", `{"code":"approval_requires_person","finishUrl":"https://a:b@evil.example/x"}`, ""},
		{"other conflict", `{"error":"changed","finishUrl":"` + link + `"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			api := stepUpClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(http.StatusConflict)
				_, _ = io.WriteString(w, tc.body)
			}), "apikey", nil)
			_, err := api.CallREST(context.Background(), "POST", "/api/stock/approvals/x/approve", nil, nil, "")
			var apiErr *clierrors.APIError
			if calls != 1 || !errors.As(err, &apiErr) || clierrors.PersonLink(err) != tc.want {
				t.Fatalf("calls=%d err=%v link=%q", calls, err, clierrors.PersonLink(err))
			}
		})
	}
	t.Run("MCP tool", func(t *testing.T) {
		api := stepUpClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"jsonrpc":"2.0","id":1,"result":{"isError":true,"content":[{"type":"text","text":"approval_requires_person: A signed-in person must approve this. `+link+`"}]}}`)
		}), "apikey", nil)
		if _, err := api.CallTool(context.Background(), "approve", nil); clierrors.PersonLink(err) != link {
			t.Fatalf("err=%v link=%q", err, clierrors.PersonLink(err))
		}
	})
}
