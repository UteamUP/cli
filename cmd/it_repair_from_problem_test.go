package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/registry"
)

const (
	fromProblem      = "22222222-2222-4222-8222-222222222222"
	fromProblemAgent = "33333333-3333-4333-8333-333333333333"
	fromProblemDraft = "44444444-4444-4444-8444-444444444444"
	fromProblemPage  = "/it-management?tab=problems&problemGuid=" + fromProblem
)

type fromProblemRig struct {
	t                     *testing.T
	offer                 map[string]any
	outcome               string
	charged               int
	uncertain             bool
	getStatus, postStatus int
	requests              []string
}

func newFromProblemRig(t *testing.T, method string) *fromProblemRig {
	t.Helper()
	t.Setenv("UTEAMUP_WEB_BASE_URL", "https://app.uteamup.com")
	rig := &fromProblemRig{t: t, outcome: "drafted", charged: 5, getStatus: http.StatusOK, postStatus: http.StatusOK,
		offer: map[string]any{"problemGuid": fromProblem, "maximumCredits": 5, "draftVersion": fromProblemDraft, "planGuids": []any{}, "newField": "kept",
			"source": map[string]any{"whatWasDone": "Restarted\x1b[2J the \u202espooler", "heldMinutes": 3000}}}
	signInToTestServer(t, method, rig.serve)
	return rig
}

func fromProblemDraftBody() map[string]any {
	return map[string]any{"agentGuid": fromProblemAgent, "commandName": "Restart service", "values": map[string]any{"name": "Spooler"},
		"target": "Spooler", "name": "Restart the spooler", "consequence": "Printing stops\x1b[2J for a minute"}
}

func (rig *fromProblemRig) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	rig.requests = append(rig.requests, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
	status, answer := rig.getStatus, any(rig.offer)
	if r.Method == http.MethodPost {
		repair := map[string]any{"problemGuid": fromProblem, "maximumCredits": 5}
		if rig.outcome == "drafted" {
			repair["draft"] = fromProblemDraftBody()
		}
		status, answer = rig.postStatus, map[string]any{"outcome": rig.outcome, "creditsCharged": rig.charged, "refundUncertain": rig.uncertain, "repair": repair}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if status == http.StatusOK {
		_ = json.NewEncoder(w).Encode(answer)
	}
}

func (rig *fromProblemRig) run(in io.Reader, args ...string) (stdout, stderr string, err error) {
	rig.t.Helper()
	outputFormat = "table"
	rig.requests = nil
	var out, asked bytes.Buffer
	command := newITRepairCommand(func() (*client.APIClient, error) {
		return newDomainAPIClient(logging.New(logging.LevelError), &registry.ExportConfig{})
	})
	command.SetArgs(append([]string{"from-problem"}, args...))
	command.SetIn(in)
	command.SetOut(&out)
	command.SetErr(&asked)
	command.SilenceUsage, command.SilenceErrors = true, true
	err = command.ExecuteContext(rig.t.Context())
	return out.String(), asked.String(), err
}

func (rig *fromProblemRig) posts() (posts []string) {
	for _, r := range rig.requests {
		if strings.HasPrefix(r, http.MethodPost) {
			posts = append(posts, r)
		}
	}
	return posts
}

func TestITRepairFromProblemReadsForFree(t *testing.T) {
	rig := newFromProblemRig(t, "login")
	rig.offer["draft"] = fromProblemDraftBody()
	out, asked, err := rig.run(strings.NewReader("y\n"), fromProblem)
	if err != nil || asked != "" || len(rig.requests) != 1 || rig.requests[0] != "GET /api/itmanagement/problems/"+fromProblem+"/repair" {
		t.Fatalf("requests %v, asked %q, %v", rig.requests, asked, err)
	}
	for _, want := range []string{"Restarted", "2 d 2 h", "Highest price: 5", `Run "Restart service" with {"name":"Spooler"}`, "Consequence: Printing stops", fromProblemPage, "--agent"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %q", want, out)
		}
	}
	if strings.ContainsAny(out, "\x1b\u202e") {
		t.Errorf("unsafe text: %q", out)
	}
	if out, _, err = rig.run(strings.NewReader(""), fromProblem, "--json"); err != nil || !json.Valid([]byte(out)) || !strings.Contains(out, "newField") {
		t.Errorf("json: %q %v", out, err)
	}
}

func TestITRepairFromProblemShowsThePriceAndDraftsOnlyAfterYes(t *testing.T) {
	rig := newFromProblemRig(t, "login")
	args := []string{fromProblem, "--agent", fromProblemAgent}
	for _, answer := range []string{"n\n", "\n", "", "yess\n"} {
		_, asked, err := rig.run(strings.NewReader(answer), args...)
		price, question := strings.Index(asked, "Highest price: 5"), strings.Index(asked, "at most 5 AI credits? [y/N]")
		if err == nil || len(rig.posts()) != 0 || price < 0 || question < price || strings.ContainsAny(asked, "\x1b\u202e") {
			t.Errorf("answer %q: asked %q, sent %v, %v", answer, asked, rig.posts(), err)
		}
	}
	out, _, err := rig.run(strings.NewReader("y\n"), args...)
	want := "POST /api/itmanagement/problems/" + fromProblem + `/repair/draft {"agentGuid":"` + fromProblemAgent +
		`","confirmed":true,"draftVersion":"` + fromProblemDraft + `","maximumCredits":5}`
	if posts := rig.posts(); err != nil || len(posts) != 1 || posts[0] != want {
		t.Fatalf("sent %v, want %s, %v", posts, want, err)
	}
	for _, text := range []string{"Nothing has run", "Charged: 5", "Restart the spooler", fromProblemPage} {
		if !strings.Contains(out, text) {
			t.Errorf("missing %q in %q", text, out)
		}
	}
	if out, _, err = rig.run(strings.NewReader("y\n"), append(args, "--json")...); err != nil || !json.Valid([]byte(out)) {
		t.Errorf("json: %q %v", out, err)
	}
}

func TestITRepairFromProblemNeedsATerminalToPay(t *testing.T) {
	rig := newFromProblemRig(t, "login")
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	_, _ = write.WriteString("y\n")
	_ = write.Close()
	if _, _, err = rig.run(read, fromProblem, "--agent", fromProblemAgent); err == nil || !strings.Contains(err.Error(), "terminal") || len(rig.posts()) != 0 {
		t.Errorf("a pipe could pay: %v %v", rig.posts(), err)
	}
}

func TestITRepairFromProblemExplainsWhyItCannotDraft(t *testing.T) {
	rig := newFromProblemRig(t, "login")
	for code, want := range map[string]string{"firstTime": "first time", "nothingWorked": "no fix is known", "noRule": "no alert rule",
		"repairExists": "already made", "noAccess": "ITCommand.View", "newReason": "newReason"} {
		rig.offer["unavailable"] = code
		if out, _, err := rig.run(strings.NewReader(""), fromProblem); err != nil || !strings.Contains(out, want) || strings.Contains(out, "--agent") {
			t.Errorf("%s: %q %v", code, out, err)
		}
		_, asked, err := rig.run(strings.NewReader("y\n"), fromProblem, "--agent", fromProblemAgent)
		if err == nil || !strings.Contains(err.Error(), want) || asked != "" || len(rig.posts()) != 0 {
			t.Errorf("%s: asked %q, sent %v, %v", code, asked, rig.posts(), err)
		}
	}
}

func TestITRepairFromProblemRefusesAnIncompleteOffer(t *testing.T) {
	for _, field := range []string{"maximumCredits", "draftVersion", "problemGuid"} {
		rig := newFromProblemRig(t, "login")
		delete(rig.offer, field)
		if _, asked, err := rig.run(strings.NewReader("y\n"), fromProblem, "--agent", fromProblemAgent); err == nil || asked != "" || len(rig.posts()) != 0 {
			t.Errorf("without %s: asked %q, sent %v, %v", field, asked, rig.posts(), err)
		}
	}
}

func TestITRepairFromProblemFailsWithoutADraft(t *testing.T) {
	rig := newFromProblemRig(t, "login")
	for outcome, want := range map[string]string{"noCommands": "no approved commands", "noMatch": "None of the server's", "notEnoughCredits": "enough AI credits",
		"failed": "could not finish", "somethingNew": "somethingNew"} {
		rig.outcome, rig.charged, rig.uncertain = outcome, 2, true
		out, _, err := rig.run(strings.NewReader("y\n"), fromProblem, "--agent", fromProblemAgent)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(out, "Charged: 2") || !strings.Contains(out, "refund is not confirmed") ||
			strings.Contains(out, "made a draft") {
			t.Errorf("%s: %q %v", outcome, out, err)
		}
	}
}

func TestITRepairFromProblemExplainsFailures(t *testing.T) {
	rig := newFromProblemRig(t, "login")
	for status, want := range map[int]string{http.StatusForbidden: "switched off", http.StatusNotFound: "not found"} {
		rig.getStatus = status
		if _, asked, err := rig.run(strings.NewReader("y\n"), fromProblem, "--agent", fromProblemAgent); err == nil || !strings.Contains(err.Error(), want) || asked != "" {
			t.Errorf("read %d: %q %v", status, asked, err)
		}
	}
	rig.getStatus = http.StatusOK
	for status, want := range map[int]string{http.StatusForbidden: "switched off", http.StatusNotFound: "server was not found",
		http.StatusConflict: "nothing was drafted or charged", http.StatusBadGateway: "not certain", http.StatusRequestTimeout: "not certain"} {
		rig.postStatus = status
		// One request only: a paid draft is never repeated by itself.
		if _, _, err := rig.run(strings.NewReader("y\n"), fromProblem, "--agent", fromProblemAgent); err == nil || !strings.Contains(err.Error(), want) || len(rig.posts()) != 1 {
			t.Errorf("draft %d: %v %v", status, rig.posts(), err)
		}
	}
}

func TestITRepairFromProblemRejectsInvalidInputBeforeSending(t *testing.T) {
	rig := newFromProblemRig(t, "login")
	empty := "00000000-0000-0000-0000-000000000000"
	for _, args := range [][]string{{}, {"12"}, {empty}, {fromProblem, "extra"}, {fromProblem, "--agent", ""}, {fromProblem, "--agent", "12"}, {fromProblem, "--agent", empty}} {
		if _, _, err := rig.run(strings.NewReader("y\n"), args...); err == nil || len(rig.requests) != 0 {
			t.Errorf("%v: %v %v", args, rig.requests, err)
		}
	}
}

func TestITRepairFromProblemNeverApproves(t *testing.T) {
	rig := newFromProblemRig(t, "apikey")
	if _, _, err := rig.run(strings.NewReader("y\n"), fromProblem, "--agent", fromProblemAgent); err != nil || len(rig.posts()) != 1 {
		t.Fatal(err)
	}
	for _, r := range rig.requests {
		if strings.Contains(r, "approve") {
			t.Errorf("sent %s", r)
		}
	}
	if cmd, _, err := rootCmd.Find([]string{"it", "repair", "from-problem"}); err != nil || cmd.CommandPath() != "uteamup itmanagement repair from-problem" {
		t.Errorf("%v", err)
	}
}
