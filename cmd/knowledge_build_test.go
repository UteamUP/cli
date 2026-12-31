package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const (
	kbAsset   = "11111111-1111-4111-8111-111111111111"
	kbAsset2  = "22222222-2222-4222-8222-222222222222"
	kbSpace   = "33333333-3333-4333-8333-333333333333"
	kbQuote   = "44444444-4444-4444-8444-444444444444"
	kbRequest = "55555555-5555-4555-8555-555555555555"
	kbBuild   = "66666666-6666-4666-8666-666666666666"
	kbSecA    = "77777777-7777-4777-8777-777777777777"
	kbSecB    = "88888888-8888-4888-8888-888888888888"
	kbDoc     = "99999999-9999-4999-8999-999999999999"
)

type kbCall struct {
	path string
	body map[string]any
}

// kbServer is a mock of the UTE-6775 contract. post answers every POST.
type kbServer struct {
	t        *testing.T
	posts    []kbCall
	assets   string
	proposal string
	post     func(n int, path string) (int, string)
}

func (s *kbServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		call := kbCall{path: r.URL.Path}
		if err := json.NewDecoder(r.Body).Decode(&call.body); err != nil {
			s.t.Error(err)
		}
		s.posts = append(s.posts, call)
		status, body := s.post(len(s.posts), r.URL.Path)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
		return
	}
	switch r.URL.Path {
	case "/api/asset/mention-search":
		_, _ = io.WriteString(w, s.assets)
	case "/api/asset/by-guid/" + kbAsset + "/documents":
		_, _ = io.WriteString(w, `[{"guid":"`+kbDoc+`","fileName":"pump.pdf"}]`)
	case "/api/knowledgespace":
		_, _ = io.WriteString(w, `[{"guid":"`+kbSpace+`","name":"Pumps","canEdit":true},{"guid":"`+kbAsset2+`","name":"System","canEdit":false}]`)
	case "/api/KnowledgeArticle/builds/" + kbBuild + "/proposal":
		_, _ = io.WriteString(w, s.proposal)
	default:
		http.NotFound(w, r)
	}
}

func kbQuoteOrQueue(_ int, path string) (int, string) {
	if strings.HasSuffix(path, "/estimate") {
		return 200, `{"quoteGuid":"` + kbQuote + `","maximumCredits":12,"lines":[{"key":"pages","units":3,"credits":12}],"expiresAtUtc":"2027-01-01T00:00:00Z"}`
	}
	return 200, `{"buildGuid":"` + kbBuild + `","status":"queued","articleGuid":null,"errorCode":null}`
}

func kbHuman(*cobra.Command) error { return nil }
func kbNoHuman(*cobra.Command) error {
	return errors.New("a person must confirm this in a terminal")
}

func runKnowledge(t *testing.T, s *kbServer, human func(*cobra.Command) error, format, input string, args ...string) (string, string, error) {
	t.Helper()
	s.t = t
	if s.assets == "" {
		s.assets = `[{"guid":"` + kbAsset + `","label":"LP-02"},{"guid":"` + kbAsset2 + `","label":"LP-021"}]`
	}
	if s.post == nil {
		s.post = kbQuoteOrQueue
	}
	factory := newJournalImagesTestClient(t, s.ServeHTTP)
	root := &cobra.Command{Use: "knowledge", SilenceErrors: true, SilenceUsage: true}
	root.AddCommand(newKnowledgeBuildCmd(factory, &format, human), newKnowledgeProposalCmd(factory, &format, human))
	var out, stderr bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader(input))
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), stderr.String(), err
}

func TestKnowledgeEstimateResolvesNamesAndNeverStartsABuild(t *testing.T) {
	s := &kbServer{}
	out, _, err := runKnowledge(t, s, kbNoHuman, "json", "", "build", "--asset", "lp-02", "--source", "document:"+kbDoc,
		"--request-guid", kbRequest, "--estimate")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.posts) != 1 || s.posts[0].path != "/api/KnowledgeArticle/builds/estimate" {
		t.Fatalf("unexpected requests %v", s.posts)
	}
	body := s.posts[0].body
	if body["subjectGuid"] != kbAsset || body["subjectType"] != "asset" || body["spaceGuid"] != kbSpace ||
		body["requestGuid"] != kbRequest || body["locale"] != "en" {
		t.Fatalf("unexpected body %v", body)
	}
	for _, key := range []string{"quoteGuid", "maximumCredits", "articleGuid"} {
		if _, ok := body[key]; ok {
			t.Errorf("estimate sent %s", key)
		}
	}
	if !strings.Contains(out, kbRequest) || !strings.Contains(out, `"maximumCredits":12`) {
		t.Fatalf("unexpected output %s", out)
	}
}

func TestKnowledgeBuildDisambiguatesAndValidatesBeforeSpending(t *testing.T) {
	src := "document:" + kbDoc
	for name, tc := range map[string]struct {
		assets string
		args   []string
		want   string
	}{
		"duplicate name":  {`[{"guid":"` + kbAsset + `","label":"LP-02"},{"guid":"` + kbAsset2 + `","label":"LP-02"}]`, []string{"--asset", "LP-02", "--source", src}, "ambiguous"},
		"partial match":   {`[{"guid":"` + kbAsset2 + `","label":"LP-021"}]`, []string{"--asset", "LP-02", "--source", src}, "no exact match"},
		"no match":        {`[]`, []string{"--asset", "LP-02", "--source", src}, "no asset named"},
		"no source":       {"", []string{"--asset", "LP-02"}, "document:" + kbDoc + "  pump.pdf"},
		"source kind":     {"", []string{"--asset", "LP-02", "--source", "photo:" + kbDoc}, "invalid --source"},
		"twice":           {"", []string{"--asset", "LP-02", "--source", src, "--source", src}, "more than once"},
		"two subjects":    {"", []string{"--asset", "LP-02", "--part", "P", "--source", src}, "only one"},
		"read-only space": {"", []string{"--asset", "LP-02", "--space", "System", "--source", src}, "no knowledge space"},
		"locale":          {"", []string{"--asset", "LP-02", "--locale", "xx", "--source", src}, "--locale"},
	} {
		t.Run(name, func(t *testing.T) {
			s := &kbServer{assets: tc.assets}
			_, _, err := runKnowledge(t, s, kbHuman, "table", "", append([]string{"build", "--estimate"}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) || len(s.posts) != 0 {
				t.Fatalf("err %v, posts %v", err, s.posts)
			}
		})
	}
}

func TestKnowledgeBuildStartsOnlyAfterCapAcceptance(t *testing.T) {
	args := []string{"build", "--asset", kbAsset, "--source", "document:" + kbDoc}
	for _, input := range []string{"", "n\n"} {
		s := &kbServer{}
		if _, _, err := runKnowledge(t, s, kbHuman, "table", input, args...); err == nil || len(s.posts) != 1 {
			t.Fatalf("declined cap: err %v, posts %v", err, s.posts)
		}
	}

	s := &kbServer{}
	if _, _, err := runKnowledge(t, s, kbNoHuman, "table", "y\n", args...); err == nil || len(s.posts) != 0 {
		t.Fatal("a script must not reach the prompt")
	}

	s = &kbServer{}
	out, prompt, err := runKnowledge(t, s, kbHuman, "json", "y\n", args...)
	if err != nil || len(s.posts) != 2 {
		t.Fatalf("err %v, posts %v", err, s.posts)
	}
	estimate, start := s.posts[0].body, s.posts[1].body
	if s.posts[1].path != "/api/KnowledgeArticle/builds" || start["quoteGuid"] != kbQuote ||
		start["maximumCredits"] != float64(12) || start["requestGuid"] != estimate["requestGuid"] {
		t.Fatalf("unexpected start %v", start)
	}
	if !json.Valid([]byte(out)) || !strings.Contains(prompt, "maximum of 12 credits") {
		t.Fatalf("stdout %q, stderr %q", out, prompt)
	}
}

func TestKnowledgeBuildRetryKeepsRequestQuoteAndCap(t *testing.T) {
	s := &kbServer{post: func(int, string) (int, string) { return 503, "busy" }}
	args := []string{"build", "--asset", kbAsset, "--source", "document:" + kbDoc,
		"--request-guid", kbRequest, "--quote-guid", kbQuote, "--accept-cap", "12"}
	_, _, err := runKnowledge(t, s, kbNoHuman, "table", "", args...)
	if err == nil || !strings.Contains(err.Error(), "--request-guid "+kbRequest+" --quote-guid "+kbQuote+" --accept-cap 12") {
		t.Fatalf("missing retry instructions: %v", err)
	}
	if len(s.posts) != 1 || s.posts[0].path != "/api/KnowledgeArticle/builds" || s.posts[0].body["requestGuid"] != kbRequest {
		t.Fatalf("a reviewed quote must not be priced again: %v", s.posts)
	}

	s = &kbServer{}
	if _, _, err := runKnowledge(t, s, kbHuman, "table", "", "build", "--asset", kbAsset, "--source", "document:"+kbDoc, "--accept-cap", "12"); err == nil || len(s.posts) != 0 {
		t.Fatal("a cap without its quote must be rejected")
	}
}

func kbProposal(status string) string {
	return `{"buildGuid":"` + kbBuild + `","status":"` + status + `","sections":[
	{"sectionGuid":"` + kbSecA + `","heading":"Safety","before":"","after":"Line one\nLine \u001b[31mtwo","citations":[],"conflict":false},
	{"sectionGuid":"` + kbSecB + `","heading":"Torque","before":"<b>40 Nm</b>","after":"45 Nm","conflict":true,
	 "citations":[{"kind":"document","sourceGuid":"` + kbDoc + `","version":"2"},{"kind":"workorder","sourceGuid":"` + kbAsset + `","version":"2026-12-01T00:00:00Z"}]}]}`
}

const kbApplied = `{"buildGuid":"` + kbBuild + `","status":"applied","articleGuid":"` + kbAsset2 + `"}`

func TestKnowledgeProposalViewShowsPlainTextConflictsAndVersions(t *testing.T) {
	out, _, err := runKnowledge(t, &kbServer{proposal: kbProposal("proposed")}, kbNoHuman, "table", "", "proposal", "view", kbBuild)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Line one\n", "CONFLICT", "version 2\n", "version 2026-12-01T00:00:00Z", "<b>40 Nm</b>"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Error("source text reached the terminal unescaped")
	}
}

func TestKnowledgeApprovalNeedsAPersonAndAnExplicitSelection(t *testing.T) {
	s := &kbServer{proposal: kbProposal("proposed")}
	if _, _, err := runKnowledge(t, s, kbNoHuman, "table", "1\ny\n", "proposal", "approve", kbBuild); err == nil || len(s.posts) != 0 {
		t.Fatal("a script approved a proposal")
	}
	for _, input := range []string{"", "\ny\n", "1\n", "1\nn\n", "3\ny\n", "1,1\ny\n", "all\ny\n"} {
		s := &kbServer{proposal: kbProposal("proposed")}
		if _, _, err := runKnowledge(t, s, kbHuman, "table", input, "proposal", "approve", kbBuild); err == nil || len(s.posts) != 0 {
			t.Errorf("input %q: err %v, posts %v", input, err, s.posts)
		}
	}
	s = &kbServer{proposal: kbProposal("obsolete")}
	if _, _, err := runKnowledge(t, s, kbHuman, "table", "1\ny\n", "proposal", "approve", kbBuild); err == nil || len(s.posts) != 0 {
		t.Fatal("an obsolete proposal was approved")
	}
}

func TestKnowledgeApprovalConflictClearsTheSelection(t *testing.T) {
	s := &kbServer{proposal: kbProposal("proposed"), post: func(n int, _ string) (int, string) {
		if n == 1 {
			return 409, `{"error":"stale"}`
		}
		return 200, kbApplied
	}}
	out, _, err := runKnowledge(t, s, kbHuman, "table", "1\ny\n2\ny\n", "proposal", "approve", kbBuild)
	if err != nil || len(s.posts) != 2 {
		t.Fatalf("err %v, posts %v", err, s.posts)
	}
	first, second := s.posts[0].body, s.posts[1].body
	if ids := second["acceptedSectionGuids"].([]any); len(ids) != 1 || ids[0] != kbSecB {
		t.Fatalf("the first selection was carried over: %v", ids)
	}
	if first["operationGuid"] == second["operationGuid"] {
		t.Error("a new decision reused the old operation")
	}
	if !strings.Contains(out, "choices were cleared") || strings.Count(out, "Torque") != 2 || !strings.Contains(out, "conflicting sources") {
		t.Fatalf("unexpected output %s", out)
	}

	// Without a new selection nothing more is sent.
	s = &kbServer{proposal: kbProposal("proposed"), post: func(int, string) (int, string) { return 409, "" }}
	if _, _, err := runKnowledge(t, s, kbHuman, "table", "1\ny\n", "proposal", "approve", kbBuild); err == nil || len(s.posts) != 1 {
		t.Fatalf("err %v, posts %v", err, s.posts)
	}
}

func TestKnowledgeBuildsFailClosed(t *testing.T) {
	for status, want := range map[int]string{401: "access", 403: "access", 404: "not available", 501: "not available", 503: "not confirmed"} {
		s := &kbServer{proposal: kbProposal("proposed"), post: func(int, string) (int, string) { return status, "" }}
		_, _, err := runKnowledge(t, s, kbHuman, "table", "1\ny\n", "proposal", "approve", kbBuild)
		if err == nil || !strings.Contains(err.Error(), want) || len(s.posts) != 1 {
			t.Errorf("%d: err %v, posts %d", status, err, len(s.posts))
		}
	}
	for _, body := range []string{"<html></html>", `{}`, `{"quoteGuid":"` + kbQuote + `","expiresAtUtc":"2027-01-01T00:00:00Z"}`} {
		s := &kbServer{post: func(int, string) (int, string) { return 200, body }}
		if _, _, err := runKnowledge(t, s, kbHuman, "table", "y\n", "build", "--asset", kbAsset, "--source", "document:"+kbDoc); err == nil || len(s.posts) != 1 {
			t.Errorf("accepted price %s", body)
		}
	}
	if _, _, err := runKnowledge(t, &kbServer{proposal: strings.Replace(kbProposal("proposed"), kbBuild, kbAsset, 1)}, kbHuman, "table", "", "proposal", "view", kbBuild); err == nil {
		t.Error("accepted another build")
	}
}
