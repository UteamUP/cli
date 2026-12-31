package cmd

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/registry"
)

const (
	playbookGUID     = "99999999-9999-4999-8999-999999999999"
	playbookRevision = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	playbookUpdated  = "2026-12-31T10:00:00.1234567Z"
	playbookScript   = "systemctl restart 'cups'\n"
)

type playbookRig struct {
	t          *testing.T
	postStatus int
	passes     bool // the test and the publish check
	digest     string
	status     string
	requests   []string
}

func newPlaybookRig(t *testing.T, method string) *playbookRig {
	t.Helper()
	sum := sha256.Sum256([]byte(playbookScript))
	rig := &playbookRig{t: t, postStatus: http.StatusOK, passes: true, digest: hex.EncodeToString(sum[:]), status: "missing"}
	signInToTestServer(t, method, rig.serve)
	t.Setenv("UTEAMUP_WEB_BASE_URL", "")
	return rig
}

func (rig *playbookRig) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	path := strings.TrimPrefix(r.URL.Path, itPlaybooksPath)
	rig.requests = append(rig.requests, strings.TrimSpace(r.Method+" "+path+" "+string(body)))
	if r.Method == http.MethodPost && rig.postStatus != http.StatusOK {
		w.WriteHeader(rig.postStatus)
		return
	}
	playbook := map[string]any{"playbookGuid": playbookGUID, "revision": playbookRevision, "updatedAt": playbookUpdated,
		"name": "Print\x1b[2J \u202eserver", "serviceName": "cups", "level": "ask", "origin": "template", "enabled": false, "newField": "kept"}
	steps := map[string]any{"nodes": []any{map[string]any{"id": "repair", "type": "action", "label": "Restart\x1b[2J it"}}}
	var answer any = map[string]any{"playbook": playbook, "steps": steps, "newField": "kept",
		"templateUpdate": map[string]any{"currentVersion": 1, "latestVersion": 2, "hasOwnEdits": true, "added": []string{"check"}}}
	switch {
	case path == "" && r.Method == http.MethodGet:
		answer = []any{playbook}
	case path == "/templates":
		answer = []any{map[string]any{"key": "print-service", "version": 1, "action": "restartService", "steps": steps, "newField": "kept"}}
	case strings.HasSuffix(path, "/test"):
		answer = map[string]any{"success": rig.passes, "message": "Done", "newField": "kept",
			"steps": []any{map[string]any{"step": "repair", "description": "Would restart", "success": rig.passes}}}
	case strings.HasSuffix(path, "/enable"):
		playbook["enabled"] = rig.passes
		answer = map[string]any{"enabled": rig.passes, "playbook": playbook, "problems": []any{map[string]any{"nodeId": "repair", "message": "No recipient"}}}
	case strings.HasSuffix(path, "/disable"):
		answer = playbook
	case strings.Contains(path, "/readiness/"):
		answer = map[string]any{"agentGuid": repairPlan, "ready": rig.status == "approved", "newField": "kept", "commands": []any{map[string]any{
			"name": "RestartPrint", "runtime": "bash", "status": rig.status, "script": playbookScript, "fileName": "RestartPrint.sh",
			"sha256": rig.digest, "hostCommand": "uteamup it agent allow add --name RestartPrint"}}}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(answer)
}

func (rig *playbookRig) run(in io.Reader, args ...string) (stdout, stderr string, err error) {
	rig.t.Helper()
	outputFormat = "table"
	rig.requests = nil
	var out, asked bytes.Buffer
	command := newITPlaybookCommand(func() (*client.APIClient, error) {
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

func createPlaybookArgs(extra ...string) []string {
	return append([]string{"create", "--server", repairPlan, "--service", "cups", "--rule", repairRun, "--workorder-template", repairAlert}, extra...)
}

func TestITPlaybookEnableShowsTheStepsAndSendsWhatWasShown(t *testing.T) {
	rig := newPlaybookRig(t, "login")
	for _, answer := range []string{"n\n", "\n", "", "yess\n"} {
		_, asked, err := rig.run(strings.NewReader(answer), "enable", playbookGUID)
		if err == nil || len(rig.requests) != 1 {
			t.Errorf("answer %q sent %v, %v", answer, rig.requests, err)
		}
		shown, question := strings.Index(asked, "Restart"), strings.Index(asked, "[y/N]")
		if shown < 0 || question < shown || strings.ContainsAny(asked, "\x1b\u202e") {
			t.Errorf("asked %q", asked)
		}
	}
	out, _, err := rig.run(strings.NewReader("y\n"), "enable", playbookGUID)
	want := `POST /` + playbookGUID + `/enable {"expectedUpdatedAt":"` + playbookUpdated + `","revision":"` + playbookRevision + `"}`
	if err != nil || len(rig.requests) != 2 || rig.requests[1] != want || !strings.Contains(out, "is on") {
		t.Errorf("sent %v, want %s: %q %v", rig.requests, want, out, err)
	}
}

func TestITPlaybookEnableNeedsATerminal(t *testing.T) {
	rig := newPlaybookRig(t, "login")
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	_, _ = write.WriteString("y\n")
	_ = write.Close()
	if _, _, err = rig.run(read, "enable", playbookGUID); err == nil || !strings.Contains(err.Error(), "terminal") || len(rig.requests) != 1 {
		t.Errorf("a pipe could answer: %v %v", rig.requests, err)
	}
}

func TestITPlaybookAPIKeyGetsALinkInsteadOfEnabling(t *testing.T) {
	rig := newPlaybookRig(t, "apikey")
	page := "/it-management/playbooks?playbook=" + playbookGUID
	for override, want := range map[string]string{"": "https://localhost:3000" + page, "https://app.example.com": "https://app.example.com" + page} {
		t.Setenv("UTEAMUP_WEB_BASE_URL", override)
		out, asked, err := rig.run(strings.NewReader("y\n"), "enable", playbookGUID, "--json")
		if err == nil || !strings.Contains(err.Error(), "signed-in person") || !strings.Contains(asked, want+"\n") || out != "" || len(rig.requests) != 0 {
			t.Errorf("want %s: %q %q %v %v", want, out, asked, rig.requests, err)
		}
	}
	for _, args := range [][]string{{"test", playbookGUID}, {"disable", playbookGUID}, createPlaybookArgs("--template", "print-service")} {
		if _, _, err := rig.run(strings.NewReader(""), args...); err != nil || len(rig.requests) != 1 {
			t.Errorf("%v: %v %v", args, rig.requests, err)
		}
	}
}

func TestITPlaybookFailedChecksExitWithAnError(t *testing.T) {
	rig := newPlaybookRig(t, "login")
	rig.passes = false
	for action, want := range map[string]string{"test": "Test passed: false", "enable": "No recipient"} {
		out, _, err := rig.run(strings.NewReader("y\n"), action, playbookGUID)
		if err == nil || !strings.Contains(out, want) {
			t.Errorf("%s: %q %v", action, out, err)
		}
	}
}

func TestITPlaybookCreate(t *testing.T) {
	rig := newPlaybookRig(t, "login")
	base := `"language":"en",%s"resourceGuid":"` + repairPlan + `","ruleGuid":"` + repairRun + `","serviceName":"cups",%s"workorderTemplateGuid":"` + repairAlert + `"}`
	for _, c := range []struct {
		extra       []string
		first, peer string
		last        string
	}{
		{[]string{"--template", "print-service"}, "", "", `"templateKey":"print-service",`},
		{[]string{"--draft", playbookGUID, "--stand-in", playbookRevision}, `"generationGuid":"` + playbookGUID + `",`,
			`"peerResourceGuid":"` + playbookRevision + `",`, ""},
	} {
		want := "POST  {" + c.first + strings.Replace(strings.Replace(base, "%s", c.peer, 1), "%s", c.last, 1)
		if _, _, err := rig.run(strings.NewReader(""), createPlaybookArgs(c.extra...)...); err != nil || len(rig.requests) != 1 || rig.requests[0] != want {
			t.Errorf("sent %v, want %s: %v", rig.requests, want, err)
		}
	}
	for _, extra := range [][]string{nil, {"--template", ""}, {"--draft", "x"}, {"--template", "dns", "--draft", playbookGUID},
		{"--template", "dns", "--stand-in", ""}, {"--template", "dns", "--service", " "}} {
		if _, _, err := rig.run(strings.NewReader(""), createPlaybookArgs(extra...)...); err == nil || len(rig.requests) != 0 {
			t.Errorf("%v: %v %v", extra, rig.requests, err)
		}
	}
}

func TestITPlaybookReadinessPrintsAndRunsNothing(t *testing.T) {
	rig := newPlaybookRig(t, "login")
	args := []string{"readiness", playbookGUID, "--agent", repairPlan}
	out, _, err := rig.run(strings.NewReader(""), args...)
	if err != nil || len(rig.requests) != 1 || rig.requests[0] != "GET /"+playbookGUID+"/readiness/"+repairPlan {
		t.Fatalf("%v %v", rig.requests, err)
	}
	for _, want := range []string{"Ready: false", strings.TrimSpace(playbookScript), "allow add --name RestartPrint", rig.digest, "Nothing was run"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q is missing from %q", want, out)
		}
	}
	rig.status = "approved"
	if out, _, err = rig.run(strings.NewReader(""), args...); err != nil || strings.Contains(out, "systemctl") {
		t.Errorf("an approved command still asks for work: %q %v", out, err)
	}
	rig.status, rig.digest = "missing", strings.Repeat("0", 64)
	for _, extra := range []string{"--json=false", "--json"} {
		if out, _, err = rig.run(strings.NewReader(""), append(args, extra)...); err == nil || out != "" {
			t.Errorf("showed a script with the wrong hash: %q %v", out, err)
		}
	}
}

func TestITPlaybookOutput(t *testing.T) {
	rig := newPlaybookRig(t, "login")
	for _, args := range [][]string{{"list"}, {"templates"}, {"show", playbookGUID}, {"test", playbookGUID}, {"disable", playbookGUID},
		{"readiness", playbookGUID, "--agent", repairPlan}} {
		out, _, err := rig.run(strings.NewReader(""), args...)
		if err != nil || out == "" || strings.ContainsAny(out, "\x1b\u202e") {
			t.Errorf("%v: %q %v", args, out, err)
		}
		out, _, err = rig.run(strings.NewReader(""), append(args, "--json")...)
		if err != nil || !json.Valid([]byte(out)) || !strings.Contains(out, "newField") {
			t.Errorf("%v --json: %q %v", args, out, err)
		}
	}
	if out, _, _ := rig.run(strings.NewReader(""), "show", playbookGUID); !strings.Contains(out, "Template version 2") || !strings.Contains(out, "cannot replace") {
		t.Errorf("the template update is not shown: %q", out)
	}
}

func TestAgentOutputWritesAListAsYAML(t *testing.T) {
	old := outputFormat
	t.Cleanup(func() { outputFormat = old })
	outputFormat = "yaml"
	var out bytes.Buffer
	if err := writeAgentOutput(&out, json.RawMessage(`[{"name":"cups"}]`), nil); err != nil {
		t.Fatal(err)
	}
	var list []map[string]any
	if err := yaml.Unmarshal(out.Bytes(), &list); err != nil || len(list) != 1 || list[0]["name"] != "cups" {
		t.Errorf("%q %v", out.String(), err)
	}
}

func TestITPlaybookExplainsFailures(t *testing.T) {
	rig := newPlaybookRig(t, "login")
	for status, want := range map[int]string{http.StatusForbidden: "do not have access", http.StatusNotFound: "not found",
		http.StatusConflict: "nothing was changed", http.StatusBadGateway: "not certain"} {
		rig.postStatus = status
		for _, args := range [][]string{{"enable", playbookGUID}, {"disable", playbookGUID}, createPlaybookArgs("--template", "print-service")} {
			if _, _, err := rig.run(strings.NewReader("y\n"), args...); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%d %v: %v", status, args, err)
			}
		}
	}
	if _, _, err := rig.run(strings.NewReader(""), "show", "../x"); err == nil || len(rig.requests) != 0 {
		t.Errorf("a path was accepted: %v %v", rig.requests, err)
	}
}

func TestITPlaybookSharesTheReleasedAlias(t *testing.T) {
	for _, action := range []string{"list", "templates", "show", "create", "test", "enable", "disable", "readiness"} {
		cmd, _, err := rootCmd.Find([]string{"it", "playbook", action})
		if err != nil || cmd.CommandPath() != "uteamup itmanagement playbook "+action || isLocalOnly(cmd) {
			t.Errorf("%s: %s %v", action, cmd.CommandPath(), err)
		}
	}
}
