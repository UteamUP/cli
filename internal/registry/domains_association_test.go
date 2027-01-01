package registry

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	testMeetingGUID = "32000000-0000-0000-0000-000000000001"
	testVoteGUID    = "32000000-0000-0000-0000-000000000002"
	testNoticeGUID  = "32000000-0000-0000-0000-000000000003"
	testUnitGUID    = "32000000-0000-0000-0000-000000000005"
	testReportGUID  = "32000000-0000-0000-0000-000000000006"
	testEntryGUID   = "32000000-0000-0000-0000-000000000007"
	testPlanGUID    = "32000000-0000-0000-0000-000000000008"
)

// The association commands mirror AssociationController (api/association); every record is
// addressed by GUID and the tenant comes from the session, never from an argument.
func TestAssociationCommandsMatchTheBackendRoutes(t *testing.T) {
	d := findDomain("association")
	if d == nil {
		t.Fatal("expected association domain to be registered")
	}

	meeting := map[string]any{"meetingGuid": testMeetingGUID}
	vote := map[string]any{"voteGuid": testVoteGUID}
	unit := map[string]any{"unitGuid": testUnitGUID}
	report := map[string]any{"reportGuid": testReportGUID}
	entry := map[string]any{"entryGuid": testEntryGUID}
	plan := map[string]any{"planGuid": testPlanGUID}
	base := "/api/association/"

	cases := []struct {
		action, method, tool string
		args                 map[string]any
		path                 string
	}{
		{"meetings-list", "GET", "uteamup_association_meetings_list", nil, base + "meetings"},
		{"meeting-get", "GET", "uteamup_association_meeting_get", meeting, base + "meetings/" + testMeetingGUID},
		{"meeting-create", "POST", "uteamup_association_meeting_create", nil, base + "meetings"},
		{"meeting-update", "PUT", "uteamup_association_meeting_update", meeting, base + "meetings/" + testMeetingGUID},
		{"meeting-delete", "DELETE", "uteamup_association_meeting_delete", meeting, base + "meetings/" + testMeetingGUID},
		{"meeting-notice-send", "POST", "uteamup_association_meeting_notice_send", meeting, base + "meetings/" + testMeetingGUID + "/send-notice"},
		{"attendance-get", "GET", "uteamup_association_attendance_get", meeting, base + "meetings/" + testMeetingGUID + "/attendance"},
		{"attendance-set", "PUT", "uteamup_association_attendance_set", meeting, base + "meetings/" + testMeetingGUID + "/attendance"},
		{"votes-list", "GET", "uteamup_association_votes_list", nil, base + "votes"},
		{"vote-create", "POST", "uteamup_association_vote_create", nil, base + "votes"},
		{"ballot-cast", "POST", "uteamup_association_ballot_cast", vote, base + "votes/" + testVoteGUID + "/ballot"},
		{"unit-ballot-record", "PUT", "uteamup_association_unit_ballot_record", map[string]any{"voteGuid": testVoteGUID, "unitGuid": testUnitGUID}, base + "votes/" + testVoteGUID + "/unit-ballots/" + testUnitGUID},
		{"vote-close", "POST", "uteamup_association_vote_close", vote, base + "votes/" + testVoteGUID + "/close"},
		{"notices-list", "GET", "uteamup_association_notices_list", nil, base + "notices"},
		{"notice-post", "POST", "uteamup_association_notice_post", nil, base + "notices"},
		{"notice-delete", "DELETE", "uteamup_association_notice_delete", map[string]any{"noticeGuid": testNoticeGUID}, base + "notices/" + testNoticeGUID},
		{"units-list", "GET", "uteamup_association_units_list", nil, base + "units"},
		{"unit-create", "POST", "uteamup_association_unit_create", nil, base + "units"},
		{"unit-update", "PUT", "uteamup_association_unit_update", unit, base + "units/" + testUnitGUID},
		{"unit-archive", "POST", "uteamup_association_unit_archive", unit, base + "units/" + testUnitGUID + "/archive"},
		{"unit-restore", "POST", "uteamup_association_unit_restore", unit, base + "units/" + testUnitGUID + "/restore"},
		{"unit-residents-set", "PUT", "uteamup_association_unit_residents_set", unit, base + "units/" + testUnitGUID + "/residents"},
		{"unit-statement", "GET", "uteamup_association_unit_statement", unit, base + "fund/unit-statement/" + testUnitGUID},
		{"reports-list", "GET", "uteamup_association_reports_list", nil, base + "reports"},
		{"report-get", "GET", "uteamup_association_report_get", report, base + "reports/" + testReportGUID},
		{"report-create", "POST", "uteamup_association_report_create", nil, base + "reports"},
		{"report-status-set", "PUT", "uteamup_association_report_status_set", report, base + "reports/" + testReportGUID + "/status"},
		{"report-archive", "POST", "uteamup_association_report_archive", report, base + "reports/" + testReportGUID + "/archive"},
		{"report-restore", "POST", "uteamup_association_report_restore", report, base + "reports/" + testReportGUID + "/restore"},
		{"fund-entries-list", "GET", "uteamup_association_fund_entries_list", nil, base + "fund/entries"},
		{"fund-entry-create", "POST", "uteamup_association_fund_entry_create", nil, base + "fund/entries"},
		{"fund-entry-update", "PUT", "uteamup_association_fund_entry_update", entry, base + "fund/entries/" + testEntryGUID},
		{"fund-entry-archive", "POST", "uteamup_association_fund_entry_archive", entry, base + "fund/entries/" + testEntryGUID + "/archive"},
		{"fund-entry-restore", "POST", "uteamup_association_fund_entry_restore", entry, base + "fund/entries/" + testEntryGUID + "/restore"},
		{"fee-plans-list", "GET", "uteamup_association_fee_plans_list", nil, base + "fund/fee-plans"},
		{"fee-plan-create", "POST", "uteamup_association_fee_plan_create", nil, base + "fund/fee-plans"},
		{"fee-plan-update", "PUT", "uteamup_association_fee_plan_update", plan, base + "fund/fee-plans/" + testPlanGUID},
		{"fee-plan-archive", "POST", "uteamup_association_fee_plan_archive", plan, base + "fund/fee-plans/" + testPlanGUID + "/archive"},
		{"fee-plan-restore", "POST", "uteamup_association_fee_plan_restore", plan, base + "fund/fee-plans/" + testPlanGUID + "/restore"},
		{"fees-list", "GET", "uteamup_association_fees_list", nil, base + "fund/fees"},
		{"fee-paid-set", "PUT", "uteamup_association_fee_paid_set", map[string]any{"planGuid": testPlanGUID, "unitGuid": testUnitGUID, "year": 2026, "month": 12}, base + "fund/fees/" + testPlanGUID + "/units/" + testUnitGUID + "/2026/12"},
		{"budget-get", "GET", "uteamup_association_budget_get", map[string]any{"year": 2027}, base + "fund/budget/2027"},
		{"budget-set", "PUT", "uteamup_association_budget_set", map[string]any{"year": 2027}, base + "fund/budget/2027"},
		{"fund-summary", "GET", "uteamup_association_fund_summary", nil, base + "fund/summary"},
		{"leak-propose", "POST", "uteamup_association_leak_proposal_create", map[string]any{"alertGuid": testVoteGUID}, base + "leak-alerts/" + testVoteGUID + "/proposal"},
		{"leak-approve", "POST", "AssociationLeakApprove", report, base + "reports/" + testReportGUID + "/approve-leak-job"},
		{"leak-progress", "GET", "uteamup_association_leak_progress_get", report, base + "reports/" + testReportGUID + "/leak-progress"},
	}
	if len(d.Actions) != len(cases) {
		t.Errorf("association has %d actions, want %d", len(d.Actions), len(cases))
	}
	for _, c := range cases {
		action := findAction(d, c.action)
		if action == nil {
			t.Errorf("expected %s action on association", c.action)
			continue
		}
		if action.MCPOnly {
			t.Errorf("%s has a REST endpoint and must not be MCPOnly", c.action)
		}
		if action.HTTPMethod != c.method || action.ToolName != c.tool {
			t.Errorf("%s = %s via %s, want %s via %s", c.action, action.HTTPMethod, action.ToolName, c.method, c.tool)
		}
		if !action.RejectExtraArgs {
			t.Errorf("%s must reject extra positional arguments", c.action)
		}
		args := c.args
		if args == nil {
			args = map[string]any{}
		}
		if path, _ := buildRESTPath(d, *action, args); path != c.path {
			t.Errorf("%s path = %q, want %q", c.action, path, c.path)
		}
		if len(action.Args) != len(c.args) {
			t.Errorf("%s takes %d positional args, want %d", c.action, len(action.Args), len(c.args))
		}
		for _, arg := range action.Args {
			wantType := "non-empty-uuid"
			if arg.Name == "year" || arg.Name == "month" {
				wantType = "int"
			}
			if arg.Type != wantType {
				t.Errorf("%s positional %s must be %s, got %s", c.action, arg.Name, wantType, arg.Type)
			}
		}
		for name := range flagsToMap(action.Flags) {
			switch name {
			case "id", "tenant-id", "tenant-guid", "user-id", "unit-id":
				t.Errorf("%s must not take an identity or integer id flag (--%s)", c.action, name)
			}
		}
	}
}

func TestAssociationFlagsMapToTheBackendModels(t *testing.T) {
	d := findDomain("association")
	if d == nil {
		t.Fatal("expected association domain to be registered")
	}

	want := map[string]map[string]struct {
		body     string
		required bool
	}{
		"meeting-create":     {"title": {"title", true}, "kind": {"kind", true}, "held-on": {"heldOn", true}, "location": {"location", false}, "agenda": {"agenda", false}, "minutes-text": {"minutesText", false}, "minutes-document-guid": {"minutesDocumentGuid", false}},
		"meeting-update":     {"title": {"title", true}, "kind": {"kind", true}, "held-on": {"heldOn", true}, "location": {"location", false}, "agenda": {"agenda", false}, "minutes-text": {"minutesText", false}, "minutes-document-guid": {"minutesDocumentGuid", false}},
		"vote-create":        {"title": {"title", true}, "description": {"description", false}, "closes-at": {"closesAt", false}, "counting": {"counting", false}, "meeting-guid": {"meetingGuid", false}, "tender-guid": {"tenderGuid", false}},
		"ballot-cast":        {"choice": {"choice", true}},
		"unit-ballot-record": {"choice": {"choice", true}, "is-proxy": {"isProxy", false}},
		"notice-post":        {"title": {"title", true}, "body": {"body", true}},
		"attendance-set":     {"units-file": {"units", true}},
		"unit-create":        {"name": {"name", false}, "ownership-share-percent": {"ownershipSharePercent", true}, "location-guid": {"locationGuid", false}},
		"unit-update":        {"name": {"name", true}, "ownership-share-percent": {"ownershipSharePercent", true}},
		"unit-residents-set": {"user-guids": {"userGuids", true}},
		"report-create":      {"title": {"title", true}, "description": {"description", false}, "place": {"place", false}, "photo-document-guid": {"photoDocumentGuid", false}},
		"report-status-set":  {"status": {"status", true}, "board-note": {"boardNote", false}},
		"fund-entry-create":  {"occurred-on": {"occurredOn", true}, "kind": {"kind", true}, "amount": {"amount", true}, "description": {"description", true}, "category": {"category", false}, "document-guid": {"documentGuid", false}},
		"fund-entry-update":  {"occurred-on": {"occurredOn", true}, "kind": {"kind", true}, "amount": {"amount", true}, "description": {"description", true}, "category": {"category", false}, "document-guid": {"documentGuid", false}},
		"fee-plan-create":    {"name": {"name", true}, "monthly-total": {"monthlyTotal", true}, "starts-on": {"startsOn", true}, "ends-on": {"endsOn", false}},
		"fee-plan-update":    {"name": {"name", true}, "monthly-total": {"monthlyTotal", true}, "starts-on": {"startsOn", true}, "ends-on": {"endsOn", false}},
		"fee-paid-set":       {"paid": {"paid", true}},
		"budget-set":         {"lines-file": {"lines", true}},
	}
	for actionName, flags := range want {
		got := flagsToMap(findAction(d, actionName).Flags)
		if len(got) != len(flags) {
			t.Errorf("%s has %d flags, want %d", actionName, len(got), len(flags))
		}
		for name, expected := range flags {
			flag, ok := got[name]
			if !ok || flag.BodyName != expected.body || flag.Required != expected.required {
				t.Errorf("--%s on %s must map to %s (required %v), got %+v", name, actionName, expected.body, expected.required, flag)
			}
		}
	}

	kind := flagsToMap(findAction(d, "meeting-create").Flags)["kind"]
	if len(kind.AllowedValues) != 3 || !containsExact(kind.AllowedValues, "residents") {
		t.Errorf("--kind must allow general, board and residents, got %v", kind.AllowedValues)
	}
	choice := flagsToMap(findAction(d, "ballot-cast").Flags)["choice"]
	for _, value := range []string{"yes", "no", "abstain"} {
		if !containsExact(choice.AllowedValues, value) {
			t.Errorf("--choice must allow %s, got %v", value, choice.AllowedValues)
		}
	}
	if len(choice.AllowedValues) != 3 {
		t.Errorf("--choice must allow exactly yes, no and abstain, got %v", choice.AllowedValues)
	}
}

func associationTestFactory(t *testing.T, handler http.HandlerFunc) (APIClientFactory, *logging.Logger) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("UTEAMUP_TENANT_GUID", "52e73fd7-cd7b-45c6-9872-b6be9415203c")
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "test-token", AuthMethod: "apikey", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	return func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{}, logger), nil
	}, logger
}

func TestAssociationBallotCastSendsTheChoiceToTheVoteRoute(t *testing.T) {
	var body map[string]any
	factory, logger := associationTestFactory(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/association/votes/"+testVoteGUID+"/ballot" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"guid":"` + testVoteGUID + `","myChoice":"abstain"}`))
	})
	format := "json"
	command := buildActionCommand(findDomain("association"), *findAction(findDomain("association"), "ballot-cast"), factory, logger, &format, nil)
	command.SetArgs([]string{testVoteGUID, "--choice", "abstain"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if body["choice"] != "abstain" {
		t.Errorf("choice = %v, want abstain", body["choice"])
	}
	if _, leaked := body["voteGuid"]; leaked {
		t.Error("voteGuid belongs in the path, not the body")
	}
}

func TestAssociationRejectsBadInputBeforeAnyRequest(t *testing.T) {
	cases := []struct {
		name, action string
		args         []string
	}{
		{"invalid ballot choice", "ballot-cast", []string{testVoteGUID, "--choice", "maybe"}},
		{"integer vote id", "ballot-cast", []string{"42", "--choice", "yes"}},
		{"non-GUID minutes document", "meeting-create", []string{"--title", "Fundur", "--kind", "general", "--held-on", "2026-11-05T18:00:00Z", "--minutes-document-guid", "7"}},
		{"invalid meeting kind", "meeting-create", []string{"--title", "Fundur", "--kind", "annual", "--held-on", "2026-11-05T18:00:00Z"}},
		{"notice without body", "notice-post", []string{"--title", "Vatnslaust"}},
		{"extra positional argument", "votes-list", []string{testVoteGUID}},
		{"invalid vote counting", "vote-create", []string{"--title", "Mála?", "--counting", "perShare"}},
		{"non-GUID tender", "vote-create", []string{"--title", "Mála?", "--tender-guid", "12"}},
		{"integer unit id", "unit-archive", []string{"7"}},
		{"empty unit GUID", "unit-statement", []string{"00000000-0000-0000-0000-000000000000"}},
		{"share that is not a number", "unit-update", []string{testUnitGUID, "--name", "0101", "--ownership-share-percent", "half"}},
		{"invalid report status", "report-status-set", []string{testReportGUID, "--status", "closed"}},
		{"invalid fund entry kind", "fund-entry-create", []string{"--occurred-on", "2026-12-01", "--kind", "transfer", "--amount", "5000", "--description", "Þrif"}},
		{"paid flag missing", "fee-paid-set", []string{testPlanGUID, testUnitGUID, "2026", "12"}},
		{"budget without lines file", "budget-set", []string{"2027"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			factory, logger := associationTestFactory(t, func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("no request may be sent, got %s %s", r.Method, r.URL.Path)
			})
			format := "json"
			d := findDomain("association")
			command := buildActionCommand(d, *findAction(d, c.action), factory, logger, &format, nil)
			command.SilenceUsage = true
			command.SilenceErrors = true
			command.SetArgs(c.args)
			if err := command.Execute(); err == nil {
				t.Fatal("expected the command to fail")
			}
		})
	}
}

func TestAssociationFeePaidSetSendsThePaidTickToTheMonthRoute(t *testing.T) {
	var body map[string]any
	factory, logger := associationTestFactory(t, func(w http.ResponseWriter, r *http.Request) {
		want := "/api/association/fund/fees/" + testPlanGUID + "/units/" + testUnitGUID + "/2026/12"
		if r.Method != http.MethodPut || r.URL.Path != want {
			t.Errorf("unexpected request: %s %s, want PUT %s", r.Method, r.URL.Path, want)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"paid":true}`))
	})
	format := "json"
	d := findDomain("association")
	command := buildActionCommand(d, *findAction(d, "fee-paid-set"), factory, logger, &format, nil)
	command.SetArgs([]string{testPlanGUID, testUnitGUID, "2026", "12", "--paid"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if body["paid"] != true {
		t.Errorf("paid = %v, want true", body["paid"])
	}
	for _, leaked := range []string{"planGuid", "unitGuid", "year", "month"} {
		if _, ok := body[leaked]; ok {
			t.Errorf("%s belongs in the path, not the body", leaked)
		}
	}
}

func TestAssociationFeesListSendsYearAndMonthAsQuery(t *testing.T) {
	factory, logger := associationTestFactory(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/association/fund/fees" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("year") != "2026" || r.URL.Query().Get("month") != "11" {
			t.Errorf("query = %s, want year=2026 and month=11", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	})
	format := "json"
	d := findDomain("association")
	command := buildActionCommand(d, *findAction(d, "fees-list"), factory, logger, &format, nil)
	command.SetArgs([]string{"--year", "2026", "--month", "11"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestAssociationVoteCreateSendsPerUnitCountingAndLinks(t *testing.T) {
	var body map[string]any
	factory, logger := associationTestFactory(t, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"guid":"` + testVoteGUID + `"}`))
	})
	format := "json"
	d := findDomain("association")
	command := buildActionCommand(d, *findAction(d, "vote-create"), factory, logger, &format, nil)
	command.SetArgs([]string{"--title", "Mála stigaganginn?", "--counting", "perUnit", "--meeting-guid", testMeetingGUID})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if body["counting"] != "perUnit" || body["meetingGuid"] != testMeetingGUID {
		t.Errorf("body = %v, want counting perUnit and the meeting GUID", body)
	}
	if _, sent := body["tenderGuid"]; sent {
		t.Error("an omitted --tender-guid must not be sent")
	}
}
