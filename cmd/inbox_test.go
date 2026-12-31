package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/uteamup/cli/internal/client"
)

const inboxTestID = "708be9c7-a5f4-430f-ae7e-e010c7779a68"
const inboxTestWork = "fb4bde96-2cdd-4599-9dd0-43280cb65406"
const inboxTestStamp = "2026-12-31T00:00:00Z"

func inboxFixture() map[string]any {
	return map[string]any{
		"maturity": "Preview", "kind": "stock", "requestGuid": inboxTestID, "requestedAtUtc": inboxTestStamp,
		"title": "Pakkning\x1b[31m", "sourcePath": "/stock/approvals", "quantity": 0, "onHand": 7, "unit": "pcs",
		"canApprove": true, "canReject": true,
	}
}

func TestInboxGetAndPagedListUseSeparateVersions(t *testing.T) {
	version := strings.Repeat("a", 64)
	for _, op := range []string{"list", "get", "empty", "first"} {
		t.Run(op, func(t *testing.T) {
			item := inboxFixture()
			args := []string{"--kind", "stock", "--page", "3", "--page-size", "1"}
			path := inboxPath + "?kind=stock&page=3&pageSize=1"
			var reply any = map[string]any{"maturity": "Preview", "asOfUtc": inboxTestStamp, "page": 3, "pageSize": 1,
				"groups": []any{map[string]any{"kind": "stock", "items": []any{item}, "hasMore": true}}}
			want := "ut inbox --kind stock --page 4 --page-size 1"
			switch op {
			case "get":
				args = []string{"get", "stock", inboxTestID}
				path = inboxPath + "/stock/" + inboxTestID
				item["reviewVersion"] = version
				reply = item
				want = "0 pcs"
			case "empty":
				args = []string{"--kind", "alert", "--page", "3", "--page-size", "1"}
				path = inboxPath + "?kind=alert&page=3&pageSize=1"
				reply = map[string]any{"maturity": "Preview", "asOfUtc": inboxTestStamp, "page": 3, "pageSize": 1,
					"groups": []any{map[string]any{"kind": "alert", "items": []any{}, "hasMore": true}}}
				want = "ut inbox --kind alert --page 4 --page-size 1"
			case "first":
				args = []string{}
				path = inboxPath + "?page=1&pageSize=12"
				reply = map[string]any{"maturity": "Preview", "asOfUtc": inboxTestStamp, "page": 1, "pageSize": 12,
					"groups": []any{map[string]any{"kind": "stock", "items": []any{item}, "hasMore": false}}}
				want = "Pakkning"
			}
			factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.RequestURI() != path {
					t.Errorf("wrong request %s", r.URL)
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(reply)
			})
			var out bytes.Buffer
			format := "table"
			cmd := newInboxCommand(factory, &format)
			cmd.SetOut(&out)
			cmd.SetArgs(args)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), want) || strings.Contains(out.String(), version) != (op == "get") || strings.Contains(out.String(), "\x1b") {
				t.Errorf("unsafe or incomplete view %s", out.String())
			}
		})
	}
}

func TestInboxDecisionsSendExactlyTheReviewedBody(t *testing.T) {
	version := strings.Repeat("0", 64)
	for _, op := range []string{"approve", "reject", "mismatch", "conflict", "missing-work-order"} {
		t.Run(op, func(t *testing.T) {
			count := 0
			approve := op != "reject"
			factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				count++
				if r.URL.RequestURI() != inboxPath+"/alert/"+inboxTestID+"/decide" || r.Method != "POST" {
					t.Error("wrong endpoint")
				}
				var b map[string]any
				if json.NewDecoder(r.Body).Decode(&b) != nil || len(b) != 4 || b["approve"] != approve || b["reason"] != "Yfirfarið" || b["confirm"] != true || b["reviewVersion"] != version {
					t.Error("unexpected decision")
				}
				w.Header().Set("Content-Type", "application/json")
				if op == "conflict" {
					w.WriteHeader(http.StatusConflict)
					_, _ = io.WriteString(w, "{}")
					return
				}
				result := map[string]any{"maturity": "Preview", "kind": "alert", "requestGuid": inboxTestID, "actorGuid": inboxTestWork, "outcome": "rejected", "recordedAtUtc": inboxTestStamp}
				if approve {
					result["outcome"] = "approved"
					if op != "missing-work-order" {
						result["workorderGuid"] = inboxTestWork
					}
				}
				if op == "mismatch" {
					result["requestGuid"] = inboxTestWork
				}
				_ = json.NewEncoder(w).Encode(result)
			})
			format := "table"
			cmd := newInboxCommand(factory, &format)
			cmd.SetIn(strings.NewReader("Yfirfarið\n"))
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(io.Discard)
			cmd.SilenceUsage = true
			verb := "approve"
			if !approve {
				verb = "reject"
			}
			cmd.SetArgs([]string{verb, "alert", inboxTestID, "--review-version", version, "--confirm", "--reason-stdin"})
			err := cmd.Execute()
			if count != 1 || (err == nil) != (op == "approve" || op == "reject") {
				t.Fatalf("unexpected result count=%d err=%v", count, err)
			}
			if err != nil && out.Len() != 0 || strings.Contains(out.String(), "Work order:") != (op == "approve") {
				t.Error("invalid receipt printed")
			}
		})
	}
}

func TestInboxChecksBeforeAccess(t *testing.T) {
	version := strings.Repeat("a", 64)
	for _, args := range [][]string{
		{"--page", "2"}, {"--page-size", "26"}, {"--kind", "unknown"}, {"get", "stock", "7"}, {"get", "upmate", "00000000-0000-0000-0000-000000000000"},
		{"reject", "stock", inboxTestID, "--reason", "why", "--review-version", version},
		{"approve", "stock", inboxTestID, "--review-version", version, "--confirm"},
		{"approve", "stock", inboxTestID, "--review-version", "bad", "--reason", "why", "--confirm"},
		{"approve", "stock", inboxTestID, "--review-version", version, "--reason", strings.Repeat("🚀", 251), "--confirm"},
		{"reject", "timesheet", inboxTestID, "--review-version", version, "--reason", "\n  ", "--confirm"},
		{"reject", "automation", inboxTestID, "--review-version", version, "--reason", "why", "--reason-stdin", "--confirm"},
		{"reject", "permit", inboxTestID, "--review-version", version, "--reason", "why", "--confirm"},
		{"approve", "purchase", inboxTestID, "--review-version", version, "--reason", "why", "--confirm"},
		{"approve", "upmate", inboxTestID, "--review-version", version, "--reason", "why", "--confirm"},
	} {
		format := "table"
		cmd := newInboxCommand(func() (*client.APIClient, error) { t.Fatal("called factory"); return nil, nil }, &format)
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		cmd.SetArgs(args)
		if cmd.Execute() == nil {
			t.Error("accepted", args[0])
		}
	}
}

func TestInboxNeverOffersReviewFromListOrUntrustedSource(t *testing.T) {
	item := inboxItem{Kind: "stock", SourcePath: "/stock/approvals", RequestGuid: inboxTestID, Maturity: "Preview", CanApprove: true}
	if err := json.Unmarshal([]byte(`{"requestedAtUtc":"`+inboxTestStamp+`"}`), &item); err != nil {
		t.Fatal(err)
	}
	if item.valid("stock", true) || !item.valid("stock", false) {
		t.Error("missing version")
	}
	item.ReviewVersion = strings.Repeat("a", 64)
	if !item.valid("stock", true) || item.valid("stock", false) {
		t.Error("leaked list version")
	}
	item.SourcePath = "//outside.example"
	if item.valid("stock", true) {
		t.Error("off-site redirect")
	}
}
