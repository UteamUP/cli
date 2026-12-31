package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/config"
	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/registry"
)

const (
	repairPlan     = "55555555-5555-4555-8555-555555555555"
	repairRun      = "66666666-6666-4666-8666-666666666666"
	repairAlert    = "77777777-7777-4777-8777-777777777777"
	repairRevision = "88888888-8888-4888-8888-888888888888"
	repairTenant   = "11111111-1111-4111-8111-111111111111"
)

type repairRig struct {
	t                  *testing.T
	enabled, available bool
	state, consequence string
	postStatus         int
	requests           []string
}

func newRepairRig(t *testing.T, method string) *repairRig {
	t.Helper()
	rig := &repairRig{t: t, enabled: true, available: true, state: "awaitingApproval",
		consequence: "Users lose\x1b[2J the \u202eprinter for a minute", postStatus: http.StatusOK}
	signInToTestServer(t, method, rig.serve)
	return rig
}

// signInToTestServer points the CLI at a local server with a synthetic sign-in.
func signInToTestServer(t *testing.T, method string, serve http.HandlerFunc) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range []string{"UTEAMUP_API_BASE_URL", "UTEAMUP_TENANT_GUID"} {
		t.Setenv(name, "")
	}
	server := httptest.NewTLSServer(serve)
	t.Cleanup(server.Close)

	cfg := config.DefaultConfig()
	profile := cfg.Profiles[cfg.ActiveProfile]
	profile.BaseURL, profile.TenantGUID = server.URL, repairTenant
	cfg.Profiles["repair"], cfg.ActiveProfile = profile, "repair"
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, Profile: "repair", AuthMethod: method, TenantGUID: repairTenant,
		AccessToken: "synthetic-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	oldProfile, oldFormat, oldInsecure := profileName, outputFormat, insecure
	t.Cleanup(func() { profileName, outputFormat, insecure = oldProfile, oldFormat, oldInsecure })
	profileName, insecure = "repair", true
}

func (rig *repairRig) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	rig.requests = append(rig.requests, strings.TrimSpace(r.Method+" "+strings.TrimPrefix(r.URL.Path, itRepairsPath)+" "+string(body)))
	run := map[string]any{"runGuid": repairRun, "revision": repairRevision, "planGuid": repairPlan, "alertGuid": repairAlert,
		"name": "Restart spooler", "consequence": rig.consequence, "target": "Spooler", "state": rig.state, "newField": "kept"}
	var answer any = run
	switch {
	case r.Method == http.MethodPost && rig.postStatus != http.StatusOK:
		w.WriteHeader(rig.postStatus)
		return
	case strings.HasSuffix(r.URL.Path, "/stop-all"):
		answer = map[string]any{"cancelledRuns": 3}
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/runs/"):
		answer = map[string]any{"run": run, "history": []any{map[string]any{"action": "requested", "atUtc": "2026-12-31T10:00:00Z"}}}
	case r.Method == http.MethodGet:
		answer = map[string]any{"enabled": rig.enabled, "available": rig.available, "runs": []any{run}, "plans": []any{map[string]any{
			"planGuid": repairPlan, "name": "Restart spooler", "consequence": rig.consequence, "target": "Spooler", "isActive": true}}}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer)
}

func (rig *repairRig) run(in io.Reader, args ...string) (stdout, stderr string, err error) {
	rig.t.Helper()
	outputFormat = "table"
	rig.requests = nil
	var out, asked bytes.Buffer
	command := newITRepairCommand(func() (*client.APIClient, error) {
		return newDomainAPIClient(logging.New(logging.LevelError), &registry.ExportConfig{})
	})
	command.SetArgs(args)
	command.SetIn(in)
	command.SetOut(&out)
	command.SetErr(&asked)
	command.SilenceUsage, command.SilenceErrors = true, true
	err = command.ExecuteContext(rig.t.Context())
	return out.String(), asked.String(), err
}

func (rig *repairRig) posts() (posts []string) {
	for _, r := range rig.requests {
		if strings.HasPrefix(r, "POST") {
			posts = append(posts, r)
		}
	}
	return posts
}

func TestITRepairShowsTheConsequenceAndSendsOnlyAfterYes(t *testing.T) {
	rig := newRepairRig(t, "login")
	ask := []string{"run", "--plan", repairPlan, "--alert", repairAlert, "--request-key", "my-key-1"}
	decision := "POST /runs/" + repairRun + "/decision "
	for _, c := range []struct {
		args []string
		want string
	}{
		{ask, `POST /runs {"alertGuid":"` + repairAlert + `","planGuid":"` + repairPlan + `","requestKey":"my-key-1"}`},
		{[]string{"approve", repairRun}, decision + `{"approve":true,"revision":"` + repairRevision + `"}`},
		{[]string{"approve", repairRun, "--reject"}, decision + `{"approve":false,"revision":"` + repairRevision + `"}`},
	} {
		for _, answer := range []string{"n\n", "\n", "", "yess\n"} {
			_, asked, err := rig.run(strings.NewReader(answer), c.args...)
			if err == nil || len(rig.posts()) != 0 {
				t.Errorf("%v with answer %q sent %v, %v", c.args, answer, rig.posts(), err)
			}
			shown, question := strings.Index(asked, "Consequence: Users lose"), strings.Index(asked, "[y/N]")
			if shown < 0 || question < shown || strings.ContainsAny(asked, "\x1b\u202e") {
				t.Errorf("%v asked %q", c.args, asked)
			}
		}
		if _, _, err := rig.run(strings.NewReader("y\n"), c.args...); err != nil {
			t.Fatalf("%v: %v", c.args, err)
		}
		if posts := rig.posts(); len(posts) != 1 || posts[0] != c.want {
			t.Errorf("%v sent %v, want %s", c.args, posts, c.want)
		}
	}
}

func TestITRepairRefusesWithoutATerminal(t *testing.T) {
	rig := newRepairRig(t, "login")
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	_, _ = write.WriteString("y\n")
	_ = write.Close()
	if _, _, err = rig.run(read, "approve", repairRun); err == nil || !strings.Contains(err.Error(), "terminal") || len(rig.posts()) != 0 {
		t.Errorf("a pipe could answer: %v %v", rig.posts(), err)
	}
}

func TestITRepairRefusesWithoutAConsequence(t *testing.T) {
	rig := newRepairRig(t, "login")
	rig.consequence = " "
	if _, _, err := rig.run(strings.NewReader("y\n"), "approve", repairRun); err == nil || len(rig.posts()) != 0 {
		t.Errorf("approved without a consequence: %v %v", rig.posts(), err)
	}
}

func TestITRepairAPIKeyMayAskAndStopButNotAnswer(t *testing.T) {
	rig := newRepairRig(t, "apikey")
	for _, args := range [][]string{{"approve", repairRun}, {"approve", repairRun, "--reject"}} {
		if _, _, err := rig.run(strings.NewReader("y\n"), args...); err == nil || !strings.Contains(err.Error(), "signed-in person") || len(rig.requests) != 0 {
			t.Errorf("%v: %v %v", args, rig.requests, err)
		}
	}
	for _, args := range [][]string{{"run", "--plan", repairPlan, "--alert", repairAlert}, {"stop-all"}} {
		if _, _, err := rig.run(strings.NewReader("y\n"), args...); err != nil || len(rig.posts()) != 1 {
			t.Errorf("%v: %v %v", args, rig.posts(), err)
		}
	}
}

func TestITRepairWhenServersCannotReceive(t *testing.T) {
	rig := newRepairRig(t, "login")
	rig.available = false
	for _, args := range [][]string{{"run", "--plan", repairPlan, "--alert", repairAlert}, {"approve", repairRun}} {
		_, asked, err := rig.run(strings.NewReader("y\n"), args...)
		if err == nil || strings.Contains(asked, "[y/N]") || len(rig.posts()) != 0 {
			t.Errorf("%v offered a yes: %q %v %v", args, asked, rig.posts(), err)
		}
	}
	for _, args := range [][]string{{"approve", repairRun, "--reject"}, {"stop-all"}} {
		if _, _, err := rig.run(strings.NewReader("y\n"), args...); err != nil || len(rig.posts()) != 1 {
			t.Errorf("%v: %v %v", args, rig.posts(), err)
		}
	}
	if out, _, err := rig.run(strings.NewReader(""), "list"); err != nil || !strings.Contains(out, "cannot receive repairs yet") {
		t.Errorf("list: %q %v", out, err)
	}
}

func TestITRepairRefusesWhenOffOrNotWaiting(t *testing.T) {
	rig := newRepairRig(t, "login")
	rig.enabled, rig.state = false, "rejected"
	for _, args := range [][]string{{"run", "--plan", repairPlan, "--alert", repairAlert}, {"approve", repairRun}} {
		if _, asked, err := rig.run(strings.NewReader("y\n"), args...); err == nil || asked != "" || len(rig.posts()) != 0 {
			t.Errorf("%v: %q %v %v", args, asked, rig.posts(), err)
		}
	}
}

func TestITRepairOutput(t *testing.T) {
	rig := newRepairRig(t, "login")
	for _, args := range [][]string{{"list"}, {"get", repairRun}} {
		out, _, err := rig.run(strings.NewReader(""), args...)
		if err != nil || !strings.Contains(out, repairRun) || strings.ContainsAny(out, "\x1b\u202e") {
			t.Errorf("%v: %q %v", args, out, err)
		}
	}
	for _, args := range [][]string{{"list", "--json"}, {"get", repairRun, "--json"}, {"approve", repairRun, "--json"}, {"stop-all", "--json"}} {
		out, _, err := rig.run(strings.NewReader("y\n"), args...)
		if err != nil || !json.Valid([]byte(out)) || (args[0] != "stop-all" && !strings.Contains(out, "newField")) {
			t.Errorf("%v: %q %v", args, out, err)
		}
	}
}

func TestITRepairExplainsFailures(t *testing.T) {
	rig := newRepairRig(t, "login")
	ask := []string{"run", "--plan", repairPlan, "--alert", repairAlert, "--request-key", "my-key-1"}
	for status, want := range map[int]string{http.StatusForbidden: "do not have access", http.StatusNotFound: "not found",
		http.StatusConflict: "has changed", http.StatusBadGateway: "--request-key my-key-1"} {
		rig.postStatus = status
		if _, _, err := rig.run(strings.NewReader("y\n"), ask...); err == nil || !strings.Contains(err.Error(), want) || len(rig.posts()) != 1 {
			t.Errorf("%d: %v %v", status, rig.posts(), err)
		}
	}
}

func TestITRepairSharesTheReleasedAlias(t *testing.T) {
	for _, action := range []string{"list", "get", "run", "approve", "stop-all"} {
		cmd, _, err := rootCmd.Find([]string{"it", "repair", action})
		if err != nil || cmd.CommandPath() != "uteamup itmanagement repair "+action {
			t.Errorf("%s: %s %v", action, cmd.CommandPath(), err)
		}
	}
}
