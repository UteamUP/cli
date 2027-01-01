package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/uteamup/cli/internal/auth"
)

const handoverTestProject = "d981fe84-2612-4821-8040-6080205b0efe"

func handoverTestID(n int) string { return fmt.Sprintf("11111111-1111-4111-8111-%012d", n) }

type handoverServer struct {
	t        *testing.T
	check    map[string]any
	requests []string
	bodies   []map[string]any
	reply    func(call int, machines []any) (int, map[string]any)
}

func (s *handoverServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.requests = append(s.requests, r.Method+" "+r.URL.RequestURI())
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodGet {
		_ = json.NewEncoder(w).Encode(s.check)
		return
	}
	var body map[string]any
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		s.t.Error("invalid body")
	}
	s.bodies = append(s.bodies, body)
	status, reply := s.reply(len(s.bodies), body["machines"].([]any))
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(reply)
}

func handoverTestCheck(machines int) map[string]any {
	list := []any{}
	for i := 1; i <= machines; i++ {
		list = append(list, map[string]any{"deliverableGuid": handoverTestID(i), "description": fmt.Sprintf("Pump %d", i),
			"recordedDelivery": "2026-12-20", "serialNumber": fmt.Sprintf("SN-%d", i)})
	}
	return map[string]any{"maturity": "Preview", "projectGuid": handoverTestProject, "complete": false, "machines": list,
		"sections": []any{
			map[string]any{"kind": "MaintenancePlans", "observed": 3, "supported": 2},
			map[string]any{"kind": "Warranties", "observed": nil, "supported": nil},
		},
		"findings": []any{map[string]any{"section": "MaintenancePlans", "reason": "PlanNotCreated", "recordGuid": handoverTestID(99), "blocking": false}}}
}

// handoverTestReply answers every machine in the group with one outcome.
func handoverTestReply(machines []any, complete bool, outcome, reason string) map[string]any {
	results := []any{}
	for _, item := range machines {
		result := map[string]any{"deliverableGuid": item.(map[string]any)["deliverableGuid"], "outcome": outcome}
		if reason != "" {
			result["reason"] = reason
		}
		results = append(results, result)
	}
	return map[string]any{"projectGuid": handoverTestProject, "complete": complete, "remainingMachines": 0, "machines": results,
		"check": map[string]any{"complete": complete}}
}

func signInForHandover(t *testing.T, method string) {
	t.Helper()
	token, err := auth.LoadToken()
	if err != nil || token == nil {
		t.Fatal("no test session", err)
	}
	token.AuthMethod = method
	if err := auth.SaveToken(token); err != nil {
		t.Fatal(err)
	}
}

func runHandover(t *testing.T, server *handoverServer, method, answer string, terminal bool, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	server.t = t
	factory := newJournalImagesTestClient(t, server.ServeHTTP)
	signInForHandover(t, method)
	format := "table"
	cmd := newProjectHandoverCommand(factory, &format, func() bool { return terminal })
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetIn(strings.NewReader(answer))
	cmd.SetArgs(args)
	err = cmd.Execute()
	return out.String(), errOut.String(), err
}

func TestHandoverCheckShowsSerialPlannedMaintenanceAndComplete(t *testing.T) {
	for name, tc := range map[string]struct {
		complete any
		want     string
	}{"finished": {true, "Complete: yes"}, "unfinished": {false, "Complete: no"}, "older server": {nil, "Complete: unknown"}} {
		t.Run(name, func(t *testing.T) {
			server := &handoverServer{check: handoverTestCheck(1)}
			server.check["complete"] = tc.complete
			server.check["machines"].([]any)[0].(map[string]any)["description"] = "Pump\x1b[31m"
			// Reading stays open to API keys.
			out, _, err := runHandover(t, server, "apikey", "", false, "check", handoverTestProject)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{tc.want, "SN-1", "2026-12-20", "Planned maintenance", "Plan not created", "not available to you"} {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in\n%s", want, out)
				}
			}
			if strings.Contains(out, "\x1b") {
				t.Error("terminal control text was not escaped")
			}
			if len(server.requests) != 1 || server.requests[0] != "GET /api/projects/"+handoverTestProject+"/service-readiness/handover/check" {
				t.Errorf("requests = %v", server.requests)
			}
		})
	}
}

func TestHandoverMissingLinksAreExplainedAndSentAgain(t *testing.T) {
	server := &handoverServer{check: handoverTestCheck(1)}
	server.check["machines"].([]any)[0].(map[string]any)["assetGuid"] = handoverTestID(500)
	server.check["findings"] = []any{
		map[string]any{"section": "SpareParts", "reason": "SpareNotLinked", "recordGuid": handoverTestID(7)},
		map[string]any{"section": "Documents", "reason": "DocumentNotLinked", "recordGuid": handoverTestID(8)},
		map[string]any{"section": "Documents", "reason": "SomethingNew", "recordGuid": handoverTestID(9)},
	}
	out, _, err := runHandover(t, server, "login", "", true, "check", handoverTestProject)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Spare part is not linked to its asset. Run apply again", "Document is not linked to its asset. Run apply again", "Something new"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}

	server.reply = func(_ int, group []any) (int, map[string]any) {
		return 200, handoverTestReply(group, true, "alreadyApplied", "")
	}
	out, review, err := runHandover(t, server, "login", "yes\n", true, "apply", handoverTestProject)
	if err != nil || len(server.bodies) != 1 {
		t.Fatalf("existing asset was not sent: %v", err)
	}
	if !strings.Contains(review, "adds missing links") || !strings.Contains(out, "Already there") {
		t.Errorf("review = %s\nout = %s", review, out)
	}
}

func TestHandoverApplyNeedsAPersonAndTheirConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name, method, answer, want string
		terminal                   bool
		requests                   int
	}{
		{"API key", "apikey", "yes\n", "API key cannot", true, 0},
		{"unknown session", "", "yes\n", "API key cannot", true, 0},
		{"script", "login", "yes\n", "in a terminal", false, 0},
		{"no", "login", "no\n", "not confirmed", true, 1},
		{"short yes", "login", "y\n", "not confirmed", true, 1},
		{"end of input", "login", "", "not confirmed", true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := &handoverServer{check: handoverTestCheck(1)}
			out, _, err := runHandover(t, server, tc.method, tc.answer, tc.terminal, "apply", handoverTestProject)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "Nothing was changed") {
				t.Errorf("err = %v", err)
			}
			if len(server.bodies) != 0 || len(server.requests) != tc.requests || out != "" {
				t.Errorf("requests = %v, out = %q", server.requests, out)
			}
		})
	}
}

func TestHandoverApplyHasNoFlagThatSkipsTheConfirmation(t *testing.T) {
	format := "table"
	apply, _, err := newProjectHandoverCommand(nil, &format, nil).Find([]string{"apply"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"yes", "confirm", "force"} {
		if apply.Flags().Lookup(name) != nil {
			t.Errorf("--%s would skip the review", name)
		}
	}
}

func TestHandoverApplySendsReviewedMachinesInGroups(t *testing.T) {
	server := &handoverServer{check: handoverTestCheck(27)}
	machines := server.check["machines"].([]any)
	machines[0].(map[string]any)["serialNumber"] = nil
	machines[1].(map[string]any)["assetGuid"] = handoverTestID(500)
	machines[26].(map[string]any)["recordedDelivery"] = nil
	server.reply = func(call int, group []any) (int, map[string]any) {
		return 200, handoverTestReply(group, call == 2, "applied", "")
	}
	out, review, err := runHandover(t, server, "browser", "yes\n", true, "apply", handoverTestProject, "--no-serial", handoverTestID(1), "--warranty-months", "24")
	if err != nil {
		t.Fatal(err)
	}
	if len(server.bodies) != 2 || len(server.bodies[0]["machines"].([]any)) != 25 || len(server.bodies[1]["machines"].([]any)) != 1 {
		t.Fatalf("groups = %v", server.bodies)
	}
	first := server.bodies[0]["machines"].([]any)[0].(map[string]any)
	second := server.bodies[0]["machines"].([]any)[1].(map[string]any)
	if first["reviewedDelivery"] != "2026-12-20" || first["confirmNoSerial"] != true || first["warrantyMonths"] != 24.0 {
		t.Errorf("first = %v", first)
	}
	if _, sent := second["warrantyMonths"]; sent || second["confirmNoSerial"] != nil {
		t.Errorf("existing asset = %v", second)
	}
	if server.bodies[0]["createMaintenancePlans"] != true {
		t.Error("planned maintenance was not requested")
	}
	for _, want := range []string{"SN-3", "2026-12-20", "none, you confirm this", "NOT SENT", "Record the delivery date", "Hand over 26 machine(s)?"} {
		if !strings.Contains(review, want) {
			t.Errorf("review misses %q", want)
		}
	}
	if !strings.Contains(out, "Handover complete.") {
		t.Errorf("out = %s", out)
	}
}

func TestHandoverApplyNeverClaimsAnUnfinishedHandover(t *testing.T) {
	for _, tc := range []struct {
		name, wantErr, wantOut string
		reply                  func(call int, group []any) (int, map[string]any)
		groups                 int
	}{
		{"every machine saved but project incomplete", "", "Created", func(_ int, g []any) (int, map[string]any) {
			return 200, handoverTestReply(g, false, "applied", "")
		}, 2},
		{"stopped with a known reason", "26 machine(s) stopped", "Another asset has this serial number", func(_ int, g []any) (int, map[string]any) {
			return 200, handoverTestReply(g, false, "blocked", "CompareExistingSerial")
		}, 2},
		{"stopped with server text", "stopped", "refused to create the asset: bad\\u001b text", func(_ int, g []any) (int, map[string]any) {
			reply := handoverTestReply(g, false, "blocked", "CommissioningRefused")
			for _, m := range reply["machines"].([]any) {
				m.(map[string]any)["detail"] = "bad\x1b text"
			}
			return 200, reply
		}, 2},
		{"refused", "Sign in as a person", "0 of 26", func(int, []any) (int, map[string]any) { return 403, map[string]any{} }, 1},
		{"second group fails after a complete reply", "may have been saved", "25 of 26", func(call int, g []any) (int, map[string]any) {
			if call == 2 {
				return 500, map[string]any{}
			}
			return 200, handoverTestReply(g, true, "applied", "")
		}, 2},
		{"reply for other machines", "did not confirm", "0 of 26", func(_ int, g []any) (int, map[string]any) {
			return 200, handoverTestReply(g[1:], true, "applied", "")
		}, 1},
		{"unknown outcome", "did not confirm", "0 of 26", func(_ int, g []any) (int, map[string]any) {
			return 200, handoverTestReply(g, true, "queued", "")
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := &handoverServer{check: handoverTestCheck(26), reply: tc.reply}
			out, _, err := runHandover(t, server, "login", "yes\n", true, "apply", handoverTestProject)
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Errorf("err = %v", err)
			}
			if strings.Contains(out, "complete") || !strings.Contains(out, "not finished") || !strings.Contains(out, tc.wantOut) || strings.Contains(out, "\x1b") {
				t.Errorf("out = %s", out)
			}
			if len(server.bodies) != tc.groups {
				t.Errorf("sent %d groups, want %d", len(server.bodies), tc.groups)
			}
		})
	}
}

func TestHandoverApplyRejectsBadSelectionBeforeWriting(t *testing.T) {
	for _, args := range [][]string{
		{"21"}, {"00000000-0000-0000-0000-000000000000"},
		{handoverTestProject, "--warranty-months", "0"}, {handoverTestProject, "--warranty-months", "241"},
		{handoverTestProject, "--machine", handoverTestID(2)}, {handoverTestProject, "--no-serial", handoverTestID(2)},
	} {
		server := &handoverServer{check: handoverTestCheck(1)}
		if _, _, err := runHandover(t, server, "login", "yes\n", true, append([]string{"apply"}, args...)...); err == nil || len(server.bodies) != 0 {
			t.Errorf("%v reached the server: %v", args, err)
		}
	}
}

func TestHandoverApplyPrintsOneJSONDocument(t *testing.T) {
	server := &handoverServer{t: t, check: handoverTestCheck(1), reply: func(_ int, g []any) (int, map[string]any) {
		return 200, handoverTestReply(g, true, "alreadyApplied", "")
	}}
	factory := newJournalImagesTestClient(t, server.ServeHTTP)
	signInForHandover(t, "login")
	format := "json"
	cmd := newProjectHandoverCommand(factory, &format, func() bool { return true })
	cmd.SetErr(io.Discard)
	cmd.SetIn(strings.NewReader("yes\n"))
	cmd.SetArgs([]string{"apply", handoverTestProject, "--skip-maintenance-plans"})
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = writer
	runErr := cmd.Execute()
	os.Stdout = stdout
	_ = writer.Close()
	var result map[string]any
	if err := json.NewDecoder(reader).Decode(&result); err != nil || runErr != nil {
		t.Fatal(err, runErr)
	}
	if result["complete"] != true || len(result["machines"].([]any)) != 1 || result["check"] == nil {
		t.Errorf("result = %v", result)
	}
	if server.bodies[0]["createMaintenancePlans"] != false {
		t.Error("planned maintenance was requested")
	}
}

func TestProjectKeepsTheFirstHandoverCheckName(t *testing.T) {
	for _, path := range [][]string{{"project", "handover-check"}, {"project", "handover", "check"}, {"project", "handover", "apply"}} {
		found, rest, err := rootCmd.Find(path)
		if err != nil || len(rest) != 0 || found.Name() != path[len(path)-1] {
			t.Errorf("%v is not available: %v", path, err)
		}
	}
}
