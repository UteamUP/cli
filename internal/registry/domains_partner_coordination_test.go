package registry

import (
	"net/http"
	"testing"
)

const partnerCoordinationTestItemGUID = "44444444-4444-4444-8444-444444444444"

func TestPartnerCoordinationActionsMirrorTheBackendRoutes(t *testing.T) {
	const base = "/api/partnercoordination"
	link := map[string]any{"linkGuid": codingTestGUID}
	grant := map[string]any{"grantGuid": codingTestGUID}
	plan := map[string]any{"planGuid": codingTestGUID}
	linkURL := base + "/links/" + codingTestGUID
	grantURL := base + "/grants/" + codingTestGUID
	planURL := base + "/plans/" + codingTestGUID
	tests := []struct {
		action, tool, method, path string
		args                       map[string]any
	}{
		{"availability", "UteamupPartnerCoordinationAvailability", "GET", base + "/availability", nil},
		{"links", "UteamupPartnerLinksList", "GET", base + "/links", nil},
		{"link-invite", "UteamupPartnerLinkInvite", "POST", base + "/links", nil},
		{"link-accept", "UteamupPartnerLinkAccept", "POST", linkURL + "/accept", link},
		{"link-decline", "UteamupPartnerLinkDecline", "POST", linkURL + "/decline", link},
		{"link-revoke", "UteamupPartnerLinkRevoke", "POST", linkURL + "/revoke", link},
		{"log", "UteamupPartnerLinkLog", "GET", linkURL + "/log", link},
		{"grants", "UteamupPartnerGrantsList", "GET", linkURL + "/grants", link},
		{"grant-create", "UteamupPartnerGrantCreate", "POST", linkURL + "/grants", link},
		{"grant-update", "UteamupPartnerGrantUpdate", "PUT", grantURL, grant},
		{"grant-archive", "UteamupPartnerGrantArchive", "POST", grantURL + "/archive", grant},
		{"grant-restore", "UteamupPartnerGrantRestore", "POST", grantURL + "/restore", grant},
		{"grant-map", "UteamupPartnerGrantMap", "PUT", grantURL + "/mapping", grant},
		{"grant-unmap", "UteamupPartnerGrantUnmap", "PUT", grantURL + "/mapping", grant},
		{"plans", "UteamupPartnerPlansList", "GET", grantURL + "/plans", grant},
		{"plan-create", "UteamupPartnerPlanCreate", "POST", grantURL + "/plans", grant},
		{"plan-get", "UteamupPartnerPlanGet", "GET", planURL, plan},
		{"plan-update", "UteamupPartnerPlanUpdate", "PUT", planURL, plan},
		{"plan-cancel", "UteamupPartnerPlanCancel", "POST", planURL + "/cancel", plan},
		{"plan-done", "UteamupPartnerPlanDone", "POST", planURL + "/done", plan},
		{"plan-comment", "UteamupPartnerPlanComment", "POST", planURL + "/responses/comment", plan},
		{"plan-accept", "UteamupPartnerPlanAccept", "POST", planURL + "/responses/accept", plan},
		{"plan-request-shift", "UteamupPartnerPlanRequestShift", "POST", planURL + "/responses/request-shift", plan},
		{"plan-log", "UteamupPartnerPlanLog", "GET", planURL + "/log", plan},
		{"inbox", "UteamupPartnerInbox", "GET", base + "/inbox", nil},
	}
	domain := findDomain("partner-coordination")
	if domain == nil {
		t.Fatal("expected partner-coordination domain to be registered")
	}
	if len(domain.Actions) != len(tests) {
		t.Errorf("partner-coordination has %d actions, test covers %d", len(domain.Actions), len(tests))
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on partner-coordination", test.action)
			}
			if action.ToolName != test.tool {
				t.Errorf("ToolName = %q, want %q", action.ToolName, test.tool)
			}
			if action.HTTPMethod != test.method {
				t.Errorf("HTTPMethod = %q, want %q", action.HTTPMethod, test.method)
			}
			args := test.args
			if args == nil {
				args = map[string]any{}
			}
			if path, _ := buildRESTPath(domain, *action, args); path != test.path {
				t.Errorf("path = %q, want %q", path, test.path)
			}
			for _, arg := range action.Args {
				if arg.Type == "int" {
					t.Errorf("%s exposes an integer identifier %+v", test.action, arg)
				}
			}
		})
	}
}

func TestPartnerCoordinationResellerDomainStaysSeparate(t *testing.T) {
	if domain := findDomain("partner"); domain == nil || domain.APIPath == "/api/partnercoordination" {
		t.Fatalf("the reseller partner domain must stay on its own API, got %+v", domain)
	}
}

func TestPartnerCoordinationLinksAndLogSendTheirQuery(t *testing.T) {
	links, err := runCodingCommand(t, "partner-coordination", "links", "--include-revoked")
	if err != nil {
		t.Fatalf("links: %v", err)
	}
	if links.method != http.MethodGet || links.query.Get("includeRevoked") != "true" {
		t.Errorf("links = %s %s ?%v", links.method, links.path, links.query)
	}
	log, err := runCodingCommand(t, "partner-coordination", "log", codingTestGUID, "--before", "2027-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("log: %v", err)
	}
	if log.query.Get("before") != "2027-01-01T00:00:00Z" || log.query.Get("take") != "50" {
		t.Errorf("log query = %v, want before and the default take 50", log.query)
	}
	if log.query.Has("linkGuid") {
		t.Errorf("linkGuid leaked into the query: %v", log.query)
	}
}

func TestPartnerCoordinationLinkInviteSendsThePartner(t *testing.T) {
	request, err := runCodingCommand(t, "partner-coordination", "link-invite",
		"--partner-tenant-guid", partnerCoordinationTestItemGUID, "--note", "Tie line 132 kV")
	if err != nil {
		t.Fatalf("link-invite: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/partnercoordination/links" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if request.body["partnerTenantGuid"] != partnerCoordinationTestItemGUID || request.body["note"] != "Tie line 132 kV" {
		t.Errorf("body = %#v", request.body)
	}
}

func TestPartnerCoordinationGrantCreateSendsTheGrant(t *testing.T) {
	request, err := runCodingCommand(t, "partner-coordination", "grant-create", codingTestGUID,
		"--code-guid", partnerCoordinationTestItemGUID, "--interface-label", "Tie line 132 kV",
		"--direction", "mutual", "--levels", "notifyChange,planAndComment")
	if err != nil {
		t.Fatalf("grant-create: %v", err)
	}
	if request.path != "/api/partnercoordination/links/"+codingTestGUID+"/grants" {
		t.Errorf("path = %s", request.path)
	}
	if request.body["codeGuid"] != partnerCoordinationTestItemGUID || request.body["interfaceLabel"] != "Tie line 132 kV" ||
		request.body["direction"] != "mutual" {
		t.Errorf("body = %#v", request.body)
	}
	levels, ok := request.body["levels"].([]any)
	if !ok || len(levels) != 2 || levels[0] != "notifyChange" || levels[1] != "planAndComment" {
		t.Errorf("levels = %#v", request.body["levels"])
	}
	if _, leaked := request.body["linkGuid"]; leaked {
		t.Errorf("linkGuid leaked into the body: %#v", request.body)
	}
}

func TestPartnerCoordinationGrantMapAndUnmapSendTheMapping(t *testing.T) {
	mapped, err := runCodingCommand(t, "partner-coordination", "grant-map", codingTestGUID,
		"--partner-code-guid", partnerCoordinationTestItemGUID)
	if err != nil {
		t.Fatalf("grant-map: %v", err)
	}
	if mapped.method != http.MethodPut || mapped.body["partnerCodeGuid"] != partnerCoordinationTestItemGUID {
		t.Errorf("grant-map = %s %#v", mapped.method, mapped.body)
	}
	unmapped, err := runCodingCommand(t, "partner-coordination", "grant-unmap", codingTestGUID)
	if err != nil {
		t.Fatalf("grant-unmap: %v", err)
	}
	value, present := unmapped.body["partnerCodeGuid"]
	if unmapped.method != http.MethodPut || !present || value != nil {
		t.Errorf("grant-unmap = %s %#v, want an explicit null partnerCodeGuid", unmapped.method, unmapped.body)
	}
}

func TestPartnerCoordinationPlanCreateSendsThePlan(t *testing.T) {
	request, err := runCodingCommand(t, "partner-coordination", "plan-create", codingTestGUID,
		"--title", "Breaker overhaul", "--starts-at", "2027-01-10T08:00:00Z", "--ends-at", "2027-01-10T16:00:00Z",
		"--kind", "outage", "--impact-summary", "Line out of service", "--workorder-guid", partnerCoordinationTestItemGUID)
	if err != nil {
		t.Fatalf("plan-create: %v", err)
	}
	want := map[string]any{
		"title": "Breaker overhaul", "startsAt": "2027-01-10T08:00:00Z", "endsAt": "2027-01-10T16:00:00Z",
		"kind": "outage", "impactSummary": "Line out of service", "workorderGuid": partnerCoordinationTestItemGUID,
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	if _, leaked := request.body["grantGuid"]; leaked {
		t.Errorf("grantGuid leaked into the body: %#v", request.body)
	}
}

func TestPartnerCoordinationResponsesSendTheirBodies(t *testing.T) {
	comment, err := runCodingCommand(t, "partner-coordination", "plan-comment", codingTestGUID, "--text", "Crew on site")
	if err != nil {
		t.Fatalf("plan-comment: %v", err)
	}
	if comment.path != "/api/partnercoordination/plans/"+codingTestGUID+"/responses/comment" || comment.body["text"] != "Crew on site" {
		t.Errorf("plan-comment = %s %#v", comment.path, comment.body)
	}
	accept, err := runCodingCommand(t, "partner-coordination", "plan-accept", codingTestGUID)
	if err != nil {
		t.Fatalf("plan-accept: %v", err)
	}
	if _, sent := accept.body["text"]; sent {
		t.Errorf("plan-accept without --text sent %#v", accept.body)
	}
	shift, err := runCodingCommand(t, "partner-coordination", "plan-request-shift", codingTestGUID,
		"--proposed-starts-at", "2027-01-17T08:00:00Z", "--proposed-ends-at", "2027-01-17T16:00:00Z", "--text", "Crew away")
	if err != nil {
		t.Fatalf("plan-request-shift: %v", err)
	}
	if shift.body["proposedStartsAt"] != "2027-01-17T08:00:00Z" || shift.body["proposedEndsAt"] != "2027-01-17T16:00:00Z" ||
		shift.body["text"] != "Crew away" {
		t.Errorf("plan-request-shift body = %#v", shift.body)
	}
}

func TestPartnerCoordinationRejectsInvalidInputBeforeSending(t *testing.T) {
	cases := [][]string{
		{"link-invite"},
		{"link-invite", "--partner-tenant-guid", "nope"},
		{"link-invite", "--partner-tenant-guid", "00000000-0000-0000-0000-000000000000"},
		{"link-accept", "not-a-guid"},
		{"grants", "not-a-guid"},
		{"grant-create", codingTestGUID, "--interface-label", "x", "--direction", "mutual"},
		{"grant-create", codingTestGUID, "--code-guid", codingTestGUID, "--interface-label", "x", "--direction", "sideways"},
		{"grant-create", codingTestGUID, "--code-guid", codingTestGUID, "--direction", "mutual"},
		{"grant-map", codingTestGUID},
		{"plan-create", codingTestGUID, "--title", "x", "--starts-at", "2027-01-10T08:00:00Z", "--ends-at", "2027-01-10T16:00:00Z"},
		{"plan-create", codingTestGUID, "--title", "x", "--starts-at", "2027-01-10T08:00:00Z", "--ends-at", "2027-01-10T16:00:00Z", "--kind", "party"},
		{"plan-create", codingTestGUID, "--title", "x", "--starts-at", "s", "--ends-at", "e", "--kind", "work", "--workorder-guid", "nope"},
		{"plan-comment", codingTestGUID},
		{"plan-comment", codingTestGUID, "--text", " "},
		{"plan-request-shift", codingTestGUID, "--proposed-starts-at", "2027-01-17T08:00:00Z"},
		{"plan-get", "not-a-guid"},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "partner-coordination", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}
