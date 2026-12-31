package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	flowID     = "11111111-1111-4111-8111-111111111111"
	flowGenID  = "22222222-2222-4222-8222-222222222222"
	flowRunID  = "33333333-3333-4333-8333-333333333333"
	flowStepID = "44444444-4444-4444-8444-444444444444"
	flowRev    = "2026-12-30T20:59:26.458123Z"

	flowOld = `{"nodes":[{"id":"t","type":"trigger","label":"Alert","position":{"x":1,"y":2},"data":{"kind":"event"}},
{"id":"r","type":"action","label":"Read server","data":{"actionType":"itResourceRead","config":{"resourceGuid":"` + flowRunID + `"}}}],
"edges":[{"id":"e","source":"t","target":"r"}]}`
	flowNew = `{"nodes":[{"id":"t","type":"trigger","label":"Alert","position":{"x":9,"y":9},"data":{"kind":"event"}},
{"id":"r","type":"action","label":"Read server","data":{"actionType":"itResourceRead","timeoutSeconds":30,"config":{"resourceGuid":"` + flowRunID + `"}}},
{"id":"n","type":"action","label":"Notify","data":{"actionType":"notify","forEach":["a","b"]}}],
"edges":[{"id":"e","source":"t","target":"r"},{"id":"f","source":"r","target":"n","sourceHandle":"failed"}]}`
	flowDraftReply = `{"generationGuid":"` + flowGenID + `","status":"completed","name":"Server alert","explanation":"Reads the server","clarifications":["Which team?"],
"unresolvedReferences":[],"validation":{"isValid":true,"errors":[],"warnings":[]},"creditsCharged":5,"definition":` + flowNew + `}`
	flowValid   = `{"isValid":true,"errors":[],"warnings":[]}`
	flowInvalid = `{"isValid":false,"errors":[{"code":"missingConfig","nodeId":"r","message":"Choose a resource"}],"warnings":[]}`
)

type flowReply struct {
	status int
	body   string
}

type flowCallLog struct {
	route string
	body  map[string]any
}

// runFlow executes one command against canned replies; an unlisted route fails the test.
func runFlow(t *testing.T, format string, replies map[string]flowReply, args ...string) (string, []flowCallLog, error) {
	t.Helper()
	var calls []flowCallLog
	factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		call := flowCallLog{route: r.Method + " " + strings.TrimPrefix(r.URL.Path, flowPath)}
		_ = json.NewDecoder(r.Body).Decode(&call.body)
		calls = append(calls, call)
		reply, ok := replies[call.route]
		if !ok {
			t.Errorf("unexpected request %s", call.route)
			reply.status = http.StatusTeapot
		}
		w.Header().Set("Content-Type", "application/json")
		if reply.status != 0 {
			w.WriteHeader(reply.status)
		}
		_, _ = io.WriteString(w, reply.body)
	})
	var out bytes.Buffer
	cmd := newITFlowCommand(factory, &format)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), calls, err
}

func flowRoutes(calls []flowCallLog) string {
	routes := make([]string, len(calls))
	for i, call := range calls {
		routes[i] = call.route
	}
	return strings.Join(routes, ", ")
}

func flowDraftBody(graph string) string {
	data, _ := json.Marshal(flowDraft{UpdatedAt: flowRev, WorkflowDefinitionJSON: graph})
	return string(data)
}

func mustContain(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestITFlowIsReachableUnderIT(t *testing.T) {
	cmd, _, err := rootCmd.Find([]string{"it", "flow", "rerun"})
	if err != nil || cmd.CommandPath() != "uteamup itmanagement flow rerun" {
		t.Fatalf("got %v, %v", cmd.CommandPath(), err)
	}
	flow := cmd.Parent()
	for _, name := range []string{"price", "create", "apply", "show", "edit", "test", "publish", "run", "runs", "detail", "rerun", "diagnose", "versions", "approve", "rollback"} {
		if found, _, err := flow.Find([]string{name}); err != nil || found.Name() != name || found.Short == "" {
			t.Errorf("%s is missing or has no help", name)
		}
	}
	mustContain(t, flow.Long, "forEach", "parallel", "timeoutSeconds", "continueOnError", "itResourceRead", "_hasHeartbeat")
}

func TestITFlowCreateSpendsNothingWithoutConsent(t *testing.T) {
	_, calls, err := runFlow(t, "table", map[string]flowReply{"GET /generate/price": {body: "5"}},
		"create", "--from", "Notify the team about alerts", "--max-credits", "4")
	if err == nil || flowRoutes(calls) != "GET /generate/price" {
		t.Fatalf("calls %s, err %v", flowRoutes(calls), err)
	}
	mustContain(t, err.Error(), "5 AI credits", "nothing was used", "--max-credits 5")

	// A format this command cannot print is refused before any request.
	if _, calls, err = runFlow(t, "csv", nil, "create", "--from", "Notify the team about alerts", "--max-credits", "5"); err == nil || len(calls) != 0 {
		t.Fatalf("calls %s, err %v", flowRoutes(calls), err)
	}
}

func TestITFlowCreateSavesADisabledDraft(t *testing.T) {
	out, calls, err := runFlow(t, "table", map[string]flowReply{
		"GET /generate/price":                {body: "5"},
		"POST /generate":                     {body: flowDraftReply},
		"POST /from-generation/" + flowGenID: {body: `{"automationGuid":"` + flowID + `","name":"Server alert"}`},
	}, "create", "--from", "  Notify the team about alerts ", "--max-credits", "5")
	if err != nil {
		t.Fatal(err)
	}
	if got := flowRoutes(calls); got != "GET /generate/price, POST /generate, POST /from-generation/"+flowGenID {
		t.Fatal(got)
	}
	id, _ := calls[1].body["requestGuid"].(string)
	if calls[1].body["prompt"] != "Notify the team about alerts" || !validPublicGUID(id) {
		t.Fatalf("body %v", calls[1].body)
	}
	mustContain(t, out, "Which team?", "AI credits used: 5", `forEach=["a","b"]`, "[failed]", "turned off and not published", "ut it flow test "+flowID)
}

func TestITFlowCreatePreviewDoesNotSave(t *testing.T) {
	out, calls, err := runFlow(t, "table", map[string]flowReply{"GET /generate/price": {body: "0"}, "POST /generate": {body: flowDraftReply}},
		"create", "--from", "Notify the team about alerts", "--preview")
	if err != nil || len(calls) != 2 {
		t.Fatalf("calls %s, err %v", flowRoutes(calls), err)
	}
	mustContain(t, out, "ut it flow apply "+flowGenID)
}

func TestITFlowCreateKeepsTheWayBackAfterAFailure(t *testing.T) {
	args := []string{"create", "--from", "Notify the team about alerts", "--max-credits", "5", "--request-guid", flowRunID}
	_, _, err := runFlow(t, "table", map[string]flowReply{"GET /generate/price": {body: "5"}, "POST /generate": {status: 502}}, args...)
	if err == nil {
		t.Fatal("expected an error")
	}
	mustContain(t, err.Error(), "--request-guid "+flowRunID)

	_, _, err = runFlow(t, "table", map[string]flowReply{"GET /generate/price": {body: "5"}, "POST /generate": {body: flowDraftReply},
		"POST /from-generation/" + flowGenID: {status: 500}}, args...)
	if err == nil {
		t.Fatal("expected an error")
	}
	mustContain(t, err.Error(), "ut it flow apply "+flowGenID)

	_, calls, err := runFlow(t, "table", map[string]flowReply{"GET /generate/price": {body: "5"},
		"POST /generate": {body: `{"generationGuid":"` + flowGenID + `","status":"quotaBlocked","quotaBlockedReason":"Exhausted"}`}}, args...)
	if err == nil || len(calls) != 2 {
		t.Fatalf("a blocked draft must not be saved: %v", err)
	}
	mustContain(t, err.Error(), "Exhausted")
}

func TestITFlowEditShowsTheChangeBeforeSaving(t *testing.T) {
	file := filepath.Join(t.TempDir(), "flow.json")
	if err := os.WriteFile(file, []byte(flowNew), 0o600); err != nil {
		t.Fatal(err)
	}
	replies := map[string]flowReply{
		"GET /by-guid/" + flowID + "/workflow":  {body: flowDraftBody(flowOld)},
		"POST /by-guid/" + flowID + "/validate": {body: flowValid},
	}
	out, _, err := runFlow(t, "table", replies, "edit", flowID, "--file", file)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "~ node Read server (r), timeoutSeconds: null => 30", "+ node Notify (n)", "+ edge Read server (r) -> Notify (n) [failed]",
		"Not saved", "--confirm --expected-updated-at '"+flowRev+"'")
	if strings.Contains(out, "position") {
		t.Error("canvas positions are not a change")
	}

	replies["PUT /by-guid/"+flowID+"/workflow"] = flowReply{body: `{"updatedAt":"2026-12-31T00:00:00Z"}`}
	out, calls, err := runFlow(t, "table", replies, "edit", flowID, "--file", file, "--confirm", "--expected-updated-at", flowRev)
	if err != nil {
		t.Fatal(err)
	}
	last := calls[len(calls)-1]
	if last.route != "PUT /by-guid/"+flowID+"/workflow" || last.body["expectedUpdatedAt"] != flowRev || last.body["workflowDefinitionJson"] != flowNew {
		t.Fatalf("saved %v", last)
	}
	mustContain(t, out, "Draft saved, not published")

	// Someone saved between the check and the write.
	replies["PUT /by-guid/"+flowID+"/workflow"] = flowReply{status: http.StatusConflict, body: `{}`}
	if _, _, err = runFlow(t, "table", replies, "edit", flowID, "--file", file, "--confirm", "--expected-updated-at", flowRev); err != errFlowChanged {
		t.Fatalf("got %v", err)
	}
	// Someone saved before the command started.
	delete(replies, "PUT /by-guid/"+flowID+"/workflow")
	if _, calls, err = runFlow(t, "table", replies, "edit", flowID, "--file", file, "--confirm", "--expected-updated-at", "2026-12-01T00:00:00Z"); err != errFlowChanged || len(calls) != 1 {
		t.Fatalf("calls %s, err %v", flowRoutes(calls), err)
	}
}

func TestITFlowEditWithAIIsReviewedThenSavedWithoutNewCredits(t *testing.T) {
	replies := map[string]flowReply{
		"GET /by-guid/" + flowID + "/workflow":  {body: flowDraftBody(flowOld)},
		"POST /by-guid/" + flowID + "/validate": {body: flowInvalid},
		"GET /generate/price":                   {body: "5"},
		"POST /generate":                        {body: flowDraftReply},
	}
	out, calls, err := runFlow(t, "table", replies, "edit", flowID, "--instruction", "Notify the team on failure", "--max-credits", "5")
	if err != nil {
		t.Fatal(err)
	}
	if body := calls[2].body; body["existingAutomationGuid"] != flowID || body["instruction"] != "Notify the team on failure" {
		t.Fatalf("body %v", body)
	}
	mustContain(t, out, "Error (r): Choose a resource", "cannot be published", "ut it flow edit "+flowID+" --generation "+flowGenID+" --confirm")

	_, calls, err = runFlow(t, "table", map[string]flowReply{
		"GET /by-guid/" + flowID + "/workflow":  {body: flowDraftBody(flowOld)},
		"GET /generations/" + flowGenID:         {body: flowDraftReply},
		"POST /by-guid/" + flowID + "/validate": {body: flowValid},
		"PUT /by-guid/" + flowID + "/workflow":  {body: `{"updatedAt":"2026-12-31T00:00:00Z"}`},
	}, "edit", flowID, "--generation", flowGenID, "--confirm", "--expected-updated-at", flowRev)
	if err != nil || strings.Contains(flowRoutes(calls), "POST /generate") {
		t.Fatalf("calls %s, err %v", flowRoutes(calls), err)
	}
}

func TestITFlowShowGraphCanBeEditedAsAFile(t *testing.T) {
	out, _, err := runFlow(t, "table", map[string]flowReply{"GET /by-guid/" + flowID + "/workflow": {body: flowDraftBody(flowNew)}}, "show", flowID, "--graph")
	if err != nil {
		t.Fatal(err)
	}
	saved, err := parseFlowGraph([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	original, _ := parseFlowGraph([]byte(flowNew))
	if changes := diffFlow(original, saved); len(changes) != 0 {
		t.Fatalf("round trip changed %v", changes)
	}
	mustContain(t, out, `"position"`)
}

func TestITFlowTestSimulatesTheDraft(t *testing.T) {
	replies := map[string]flowReply{
		"GET /by-guid/" + flowID: {body: `{"triggerEntity":"ItAlert","triggerAction":"Opened"}`},
		"POST /test":             {body: `{"success":true,"result":"Done","executionSteps":[{"step":"Read","description":"Simulated","success":true}]}`},
	}
	out, calls, err := runFlow(t, "table", replies, "test", flowID, "--approval", "rejected", "--data", `{"Name":"web-01"}`)
	if err != nil {
		t.Fatal(err)
	}
	body := calls[1].body
	if body["automationGuid"] != flowID || body["entityType"] != "ItAlert" || body["action"] != "Opened" || body["simulatedApprovalDecision"] != "rejected" ||
		body["entityData"].(map[string]any)["Name"] != "web-01" {
		t.Fatalf("body %v", body)
	}
	mustContain(t, out, "No actions were carried out", "Simulated")

	replies["POST /test"] = flowReply{body: `{"success":false,"result":"Stopped","error":"No resource"}`}
	if _, _, err = runFlow(t, "table", replies, "test", flowID); err == nil || !strings.Contains(err.Error(), "No resource") {
		t.Fatalf("got %v", err)
	}
	for _, data := range []string{"null", "[]", "{} {}"} {
		if _, calls, err = runFlow(t, "table", nil, "test", flowID, "--data", data); err == nil || len(calls) != 0 {
			t.Errorf("accepted %s", data)
		}
	}
}

func TestITFlowPublishNeedsAReviewedRevision(t *testing.T) {
	out, calls, err := runFlow(t, "table", map[string]flowReply{
		"GET /by-guid/" + flowID + "/workflow":  {body: flowDraftBody(flowOld)},
		"GET /by-guid/" + flowID + "/state":     {body: `{"publishedVersion":2}`},
		"POST /by-guid/" + flowID + "/validate": {body: flowValid},
	}, "publish", flowID)
	if err != nil {
		t.Fatal(err)
	}
	if calls[2].body["workflowDefinitionJson"] != flowOld {
		t.Error("the graph on screen must be the one validated")
	}
	mustContain(t, out, "replace published version 2", "Not published", "--confirm --expected-updated-at '"+flowRev+"'")

	for _, args := range [][]string{{"--confirm"}, {"--expected-updated-at", flowRev}} {
		if _, calls, err = runFlow(t, "table", nil, append([]string{"publish", flowID}, args...)...); err == nil || len(calls) != 0 {
			t.Errorf("%v was accepted", args)
		}
	}

	confirm := []string{"publish", flowID, "--confirm", "--expected-updated-at", flowRev}
	route := "POST /by-guid/" + flowID + "/publish"
	out, calls, err = runFlow(t, "table", map[string]flowReply{route: {body: `{"version":3,"published":true,"validation":` + flowValid + `}`},
		"GET /by-guid/" + flowID: {body: `{"enabled":false}`}}, confirm...)
	if err != nil || calls[0].body["expectedUpdatedAt"] != flowRev {
		t.Fatalf("body %v, err %v", calls[0].body, err)
	}
	mustContain(t, out, "Published version 3", "turned off")

	if _, _, err = runFlow(t, "table", map[string]flowReply{route: {status: 409, body: `{}`}}, confirm...); err != errFlowChanged {
		t.Errorf("conflict: %v", err)
	}
	if _, _, err = runFlow(t, "table", map[string]flowReply{route: {status: 403}}, confirm...); err == nil || !strings.Contains(err.Error(), "signed in as yourself") {
		t.Errorf("forbidden: %v", err)
	}
	out, _, err = runFlow(t, "table", map[string]flowReply{route: {body: `{"published":false,"validation":` + flowInvalid + `}`}}, confirm...)
	if err == nil || !strings.Contains(out, "Choose a resource") {
		t.Errorf("a refused publish must fail and explain: %v", err)
	}
}

func TestITFlowRunReportsFailureAndUnknownOutcome(t *testing.T) {
	route := "POST /by-guid/" + flowID + "/trigger"
	out, _, err := runFlow(t, "table", map[string]flowReply{route: {body: `{"success":true,"message":"Succeeded","resultData":{"runGuid":"` + flowRunID + `"}}`}}, "run", flowID)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "ut it flow detail "+flowRunID)
	if _, _, err = runFlow(t, "table", map[string]flowReply{route: {body: `{"success":false,"message":"unavailable or disabled"}`}}, "run", flowID); err == nil {
		t.Error("a workflow that did not start must fail the command")
	}
	if _, calls, err := runFlow(t, "table", map[string]flowReply{route: {status: 503}}, "run", flowID); err == nil || len(calls) != 1 || !strings.Contains(err.Error(), "ut it flow runs "+flowID) {
		t.Errorf("calls %s, err %v", flowRoutes(calls), err)
	}
}

func TestITFlowRunsDetailAndRerun(t *testing.T) {
	out, calls, err := runFlow(t, "table", map[string]flowReply{"POST /runs/search": {body: `{"items":[{"guid":"` + flowRunID + `","status":"failed","automationName":"Server"}],"totalItems":1,"totalPages":1}`}},
		"runs", flowID, "--status", "failed")
	if err != nil || calls[0].body["automationGuid"] != flowID || calls[0].body["status"] != "failed" || calls[0].body["pageSize"] != float64(25) {
		t.Fatalf("calls %v, err %v", calls, err)
	}
	mustContain(t, out, flowRunID, "Page 1 of 1")

	detail := func(dryRun string) string {
		return `{"automationName":"Server\u001b[31m","status":"failed","isDryRun":` + dryRun + `,"steps":[{"guid":"` + flowStepID + `","sequence":2,"nodeType":"action","nodeLabel":"Read","status":"failed","errorSummary":"Timed out"}]}`
	}
	out, _, err = runFlow(t, "table", map[string]flowReply{"GET /runs/" + flowRunID: {body: detail("false")}}, "detail", flowRunID)
	if err != nil {
		t.Fatal(err)
	}
	rerun := "ut it flow rerun " + flowRunID + " --step " + flowStepID
	mustContain(t, out, "Timed out", rerun)
	if strings.Contains(out, "\x1b") {
		t.Error("terminal control characters must be escaped")
	}
	if out, _, _ = runFlow(t, "table", map[string]flowReply{"GET /runs/" + flowRunID: {body: detail("true")}}, "detail", flowRunID); strings.Contains(out, rerun) {
		t.Error("a simulation cannot be continued")
	}

	route := "POST /runs/" + flowRunID + "/steps/" + flowStepID + "/rerun"
	if _, _, err = runFlow(t, "table", map[string]flowReply{route: {body: `{"success":true,"message":"Succeeded"}`}}, "rerun", flowRunID, "--step", flowStepID); err != nil {
		t.Fatal(err)
	}
	if _, _, err = runFlow(t, "table", map[string]flowReply{route: {status: 404}}, "rerun", flowRunID, "--step", flowStepID); err == nil || !strings.Contains(err.Error(), "cannot continue") {
		t.Errorf("got %v", err)
	}
	if _, calls, err = runFlow(t, "table", map[string]flowReply{route: {status: 500}}, "rerun", flowRunID, "--step", flowStepID); err == nil || len(calls) != 1 || !strings.Contains(err.Error(), "ut it flow detail") {
		t.Errorf("calls %s, err %v", flowRoutes(calls), err)
	}
}

func TestITFlowAcceptsOnlyGUIDs(t *testing.T) {
	for _, args := range [][]string{{"show", "12"}, {"apply", "12"}, {"edit", "12", "--generation", flowGenID}, {"test", "../x"}, {"publish", "12"},
		{"run", "00000000-0000-0000-0000-000000000000"}, {"runs", "12"}, {"detail", "12"}, {"rerun", flowRunID, "--step", "12"}, {"rerun", flowRunID},
		{"diagnose", "12"}, {"versions", "12"}, {"approve", "12"}, {"rollback", "12"}} {
		if _, calls, err := runFlow(t, "table", nil, args...); err == nil || len(calls) != 0 {
			t.Errorf("%v was sent", args)
		}
	}
}

func TestParseFlowGraphRejectsUnusableGraphs(t *testing.T) {
	for _, graph := range []string{"", "null", "{}", `{"nodes":[]}`, `{"nodes":[{"id":""}]}`, `{"nodes":[{"id":"a"},{"id":"a"}]}`, `{"nodes":[{"id":"a"}]} x`} {
		if _, err := parseFlowGraph([]byte(graph)); err == nil {
			t.Errorf("accepted %q", graph)
		}
	}
}
