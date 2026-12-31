package cmd

import (
	"net/http"
	"strings"
	"testing"
)

const (
	flowRecoveryID = "55555555-5555-4555-8555-555555555555"
	flowNewTarget  = "66666666-6666-4666-8666-666666666666"
)

func recoveryBody(status, reason string, canApprove, canRollback string) string {
	return `{"automationGuid":"` + flowID + `","publishedVersion":4,"consecutiveFailures":3,"paused":true,"credits":0,"recoveryGuid":"` + flowRecoveryID +
		`","status":"` + status + `","reason":"` + reason + `","runGuid":"` + flowRunID + `","nodeId":"read\u001b[31m","errorCode":"resourceUnavailable","fromResourceGuid":"` + flowStepID +
		`","toResourceGuid":"` + flowNewTarget + `","comparedRuns":9,"matchingFailures":2,"previousVersion":3,"expectedUpdatedAt":"` + flowRev +
		`","canApprove":` + canApprove + `,"canRollback":` + canRollback + `,"fixVerified":false}`
}

func TestITFlowDiagnoseComparesTheSameStep(t *testing.T) {
	route := "GET /by-guid/" + flowID + "/recovery"
	replies := map[string]flowReply{route: {body: recoveryBody("proposed", "resourceMoved", "true", "false")}}
	out, calls, err := runFlow(t, "table", replies, "diagnose", flowID)
	if err != nil || flowRoutes(calls) != route {
		t.Fatalf("calls %s, err %v", flowRoutes(calls), err)
	}
	mustContain(t, out, "paused", "2 of 9", "nothing was run", "does not prove", "ut it flow approve "+flowID)
	sideBySide := false
	for _, line := range strings.Split(out, "\n") {
		sideBySide = sideBySide || strings.Contains(line, flowStepID) && strings.Contains(line, flowNewTarget)
	}
	if !sideBySide || strings.Contains(out, "\x1b") {
		t.Errorf("want old and new target on one line without control characters:\n%s", out)
	}

	out, _, err = runFlow(t, "json", replies, "diagnose", flowID)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, `"credits"`, `"fixVerified"`)

	healthy := `{"automationGuid":"` + flowID + `","publishedVersion":1,"recoveryGuid":null,"status":"monitoring","reason":"monitoring","expectedUpdatedAt":"` + flowRev + `"}`
	if out, _, err = runFlow(t, "table", map[string]flowReply{route: {body: healthy}}, "diagnose", flowID); err != nil || strings.Contains(out, "earlier runs") {
		t.Errorf("err %v:\n%s", err, out)
	}
	for status, want := range map[int]string{403: "ITManagement.View", 404: "must be published"} {
		if _, _, err = runFlow(t, "table", map[string]flowReply{route: {status: status}}, "diagnose", flowID); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %v", status, err)
		}
	}
	other := strings.Replace(healthy, flowID, flowGenID, 1)
	if _, _, err = runFlow(t, "table", map[string]flowReply{route: {body: other}}, "diagnose", flowID); err == nil {
		t.Error("accepted the diagnosis of another workflow")
	}
}

func TestITFlowVersions(t *testing.T) {
	route := "GET /by-guid/" + flowID + "/versions"
	out, _, err := runFlow(t, "table", map[string]flowReply{route: {body: `[{"version":2,"isCurrent":true,"publishedAtUtc":"` + flowRev + `","note":"Repair"},{"version":1,"note":null}]`}}, "versions", flowID)
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, out, "IN USE", "yes", "Repair", flowRev)
	if out, _, err = runFlow(t, "table", map[string]flowReply{route: {body: `[]`}}, "versions", flowID); err != nil || !strings.Contains(out, "Nothing has been published") {
		t.Errorf("out %q, err %v", out, err)
	}
}

func TestITFlowRecoveryIsReviewedBeforeItChanges(t *testing.T) {
	route := "GET /by-guid/" + flowID + "/recovery"
	for action, body := range map[string]string{
		"approve":  recoveryBody("proposed", "resourceMoved", "true", "false"),
		"rollback": recoveryBody("active", "resourceMoved", "false", "true"),
	} {
		out, calls, err := runFlow(t, "table", map[string]flowReply{route: {body: body}}, action, flowID)
		if err != nil || flowRoutes(calls) != route {
			t.Fatalf("%s: calls %s, err %v", action, flowRoutes(calls), err)
		}
		mustContain(t, out, "Nothing has been changed", "ut it flow "+action+" "+flowID+" --confirm --recovery-guid "+flowRecoveryID+" --expected-updated-at '"+flowRev+"'")

		for _, args := range [][]string{{"--confirm"}, {"--confirm", "--expected-updated-at", flowRev}, {"--confirm", "--recovery-guid", flowRecoveryID},
			{"--recovery-guid", flowRecoveryID}, {"--confirm", "--recovery-guid", "12", "--expected-updated-at", flowRev}} {
			if _, calls, err = runFlow(t, "table", nil, append([]string{action, flowID}, args...)...); err == nil || len(calls) != 0 {
				t.Errorf("%s %v was sent", action, args)
			}
		}
	}

	// An API key or a person without the permissions gets the way to human review, not a command.
	out, _, err := runFlow(t, "table", map[string]flowReply{route: {body: recoveryBody("proposed", "resourceMoved", "false", "false")}}, "approve", flowID)
	if err != nil || strings.Contains(out, "--confirm") {
		t.Errorf("err %v:\n%s", err, out)
	}
	mustContain(t, out, "/automations/"+flowID)
	out, _, _ = runFlow(t, "table", map[string]flowReply{route: {body: recoveryBody("manual", "checkInventory", "false", "false")}}, "rollback", flowID)
	mustContain(t, out, "no active repair to roll back")
}

func TestITFlowRecoveryConfirmsExactlyWhatWasReviewed(t *testing.T) {
	confirm := func(action string) []string {
		return []string{action, flowID, "--confirm", "--recovery-guid", flowRecoveryID, "--expected-updated-at", flowRev}
	}
	for action, want := range map[string]struct{ status, text string }{
		"approve":  {"active", "Published version 4 and turned the workflow on"},
		"rollback": {"rolledBack", "The workflow is paused"},
	} {
		route := "POST /by-guid/" + flowID + "/recovery/" + action
		out, calls, err := runFlow(t, "table", map[string]flowReply{route: {body: recoveryBody(want.status, "resourceMoved", "false", "false")}}, confirm(action)...)
		if err != nil || flowRoutes(calls) != route {
			t.Fatalf("%s: calls %s, err %v", action, flowRoutes(calls), err)
		}
		if body := calls[0].body; len(body) != 2 || body["recoveryGuid"] != flowRecoveryID || body["expectedUpdatedAt"] != flowRev {
			t.Fatalf("%s: body %v", action, body)
		}
		mustContain(t, out, want.text)

		if _, _, err = runFlow(t, "table", map[string]flowReply{route: {status: http.StatusConflict, body: `{}`}}, confirm(action)...); err != errRecoveryChanged {
			t.Errorf("%s conflict: %v", action, err)
		}
		if _, _, err = runFlow(t, "table", map[string]flowReply{route: {status: http.StatusForbidden}}, confirm(action)...); err == nil || !strings.Contains(err.Error(), "/automations/"+flowID) {
			t.Errorf("%s forbidden: %v", action, err)
		}
		if _, calls, err = runFlow(t, "table", map[string]flowReply{route: {status: 502}}, confirm(action)...); err == nil || len(calls) != 1 || !strings.Contains(err.Error(), "ut it flow diagnose "+flowID) {
			t.Errorf("%s unknown outcome: calls %s, err %v", action, flowRoutes(calls), err)
		}
		out, _, err = runFlow(t, "table", map[string]flowReply{route: {body: recoveryBody("manual", "priorVersionUnavailable", "false", "false")}}, confirm(action)...)
		if err == nil || strings.Contains(out, "Restored version") || !strings.Contains(out, "could not be restored") {
			t.Errorf("%s must fail when it did not take effect: %v\n%s", action, err, out)
		}
	}
}
