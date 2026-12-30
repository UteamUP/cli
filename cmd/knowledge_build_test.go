package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

func newTestKnowledgeClient(t *testing.T, handler http.HandlerFunc) (*client.APIClient, func()) {
	t.Helper()
	srv := httptest.NewServer(handler)
	c := client.New(srv.URL, "test-token", logging.New(logging.LevelError))
	return c, srv.Close
}

func TestKnowledgeBuildEstimateAndDisambiguation(t *testing.T) {
	var sawEstimate bool
	apiClient, closeSrv := newTestKnowledgeClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/asset"):
			q := r.URL.Query().Get("search")
			if q == "AMBIG" {
				_ = json.NewEncoder(w).Encode([]map[string]string{
					{"guid": "11111111-1111-4111-8111-111111111111", "name": "AMBIG-1"},
					{"guid": "22222222-2222-4222-8222-222222222222", "name": "AMBIG-2"},
				})
				return
			}
			_ = json.NewEncoder(w).Encode([]map[string]string{
				{"guid": "11111111-1111-4111-8111-111111111111", "name": "LP-02"},
			})
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/knowledgespace"):
			_ = json.NewEncoder(w).Encode([]map[string]string{
				{"guid": "33333333-3333-4333-8333-333333333333", "name": "MainSpace"},
			})
		case r.Method == "POST" && r.URL.Path == "/api/KnowledgeArticle/builds/estimate":
			sawEstimate = true
			_ = json.NewEncoder(w).Encode(knowledgeBuildEstimateResponse{
				QuoteGUID:      "44444444-4444-4444-8444-444444444444",
				MaximumCredits: 12.5,
				ExpiresAtUTC:   "2026-12-30T22:00:00Z",
			})
		default:
			http.NotFound(w, r)
		}
	})
	defer closeSrv()

	factory := func() (*client.APIClient, error) { return apiClient, nil }

	var out bytes.Buffer
	cmd := newKnowledgeBuildCmd(factory)
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--asset", "LP-02", "--space", "MainSpace", "--estimate", "--request-guid", "55555555-5555-4555-8555-555555555555"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("estimate failed: %v", err)
	}
	if !sawEstimate {
		t.Fatal("expected POST /api/KnowledgeArticle/builds/estimate")
	}
	if !strings.Contains(out.String(), "44444444-4444-4444-8444-444444444444") {
		t.Fatalf("unexpected output: %s", out.String())
	}

	ambigCmd := newKnowledgeBuildCmd(factory)
	ambigCmd.SetArgs([]string{"--asset", "AMBIG", "--space", "MainSpace", "--estimate"})
	if err := ambigCmd.Execute(); err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("expected ambiguous error, got: %v", err)
	}
}

func TestKnowledgeProposalApprove409ClearsSelectionAndRefreshes(t *testing.T) {
	var proposalCalls int32
	var approveCalls int32
	apiClient, closeSrv := newTestKnowledgeClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/proposal"):
			atomic.AddInt32(&proposalCalls, 1)
			_ = json.NewEncoder(w).Encode(knowledgeBuildStatusResponse{
				BuildGUID: "66666666-6666-4666-8666-666666666666",
				Status:    "proposed",
				Sections: []knowledgeProposalSection{
					{
						SectionGUID: "77777777-7777-4777-8777-777777777777",
						Heading:     "Safety",
						Before:      "Old text",
						After:       "New text",
						Conflict:    true,
						Citations:   []knowledgeProposalCitation{{Kind: "document", SourceGUID: "88888888-8888-4888-8888-888888888888", Version: "v2"}},
					},
				},
			})
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/approve"):
			n := atomic.AddInt32(&approveCalls, 1)
			if n == 1 {
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":"stale"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "applied"})
		default:
			http.NotFound(w, r)
		}
	})
	defer closeSrv()

	factory := func() (*client.APIClient, error) { return apiClient, nil }
	var out bytes.Buffer
	cmd := newKnowledgeProposalCmd(factory)
	cmd.SetOut(&out)
	cmd.SetIn(strings.NewReader("77777777-7777-4777-8777-777777777777\ny\n77777777-7777-4777-8777-777777777777\ny\n"))
	cmd.SetArgs([]string{"approve", "66666666-6666-4666-8666-666666666666"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("approve failed: %v", err)
	}
	if atomic.LoadInt32(&proposalCalls) != 2 {
		t.Fatalf("expected 2 proposal fetches (initial + 409 refresh), got %d", proposalCalls)
	}
	if !strings.Contains(out.String(), "[CONFLICT]") || !strings.Contains(out.String(), "409 Conflict") {
		t.Fatalf("expected conflict and 409 refresh output, got: %s", out.String())
	}
}
