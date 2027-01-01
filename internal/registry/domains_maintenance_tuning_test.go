package registry

import (
	"encoding/json"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/uteamup/cli/internal/output"
)

const tuningTestGUID = "7ef9a020-a404-4e2c-a0e6-4e8187b906a7"

func TestMaintenanceTuningCommandsSendOneScopedRead(t *testing.T) {
	for _, test := range []struct {
		domain string
		args   []string
		path   string
		query  url.Values
	}{
		{"asset-maintenance-plan", []string{"tuning", "list"}, "/api/maintenance-tuning/proposals",
			url.Values{"page": {"1"}, "pageSize": {"25"}}},
		{"asset-maintenance-plan", []string{"tuning", "list", "--status", "RolledBack", "--asset-guid", tuningTestGUID, "--page", "2", "--page-size", "100"},
			"/api/maintenance-tuning/proposals",
			url.Values{"status": {"RolledBack"}, "assetGuid": {tuningTestGUID}, "page": {"2"}, "pageSize": {"100"}}},
		{"asset-maintenance-plan", []string{"tuning", "preview", tuningTestGUID}, "/api/maintenance-tuning/proposals/" + tuningTestGUID + "/preview", url.Values{}},
		{"asset-maintenance-plan", []string{"check", tuningTestGUID}, "/api/maintenance-tuning/assets/" + tuningTestGUID + "/check", url.Values{}},
		{"iot", []string{"rule", "replay", tuningTestGUID}, "/api/iot/rules/" + tuningTestGUID + "/replay", url.Values{"days": {"90"}}},
		{"iot", []string{"rule", "replay", tuningTestGUID, "--days", "1"}, "/api/iot/rules/" + tuningTestGUID + "/replay", url.Values{"days": {"1"}}},
	} {
		calls, err := runRegisteredDomainCommand(t, test.domain, test.args...)
		if err != nil || len(calls) != 1 {
			t.Fatalf("%v: calls %d, error %v", test.args, len(calls), err)
		}
		if calls[0].method != "GET" || calls[0].path != test.path || len(calls[0].body) != 0 {
			t.Errorf("%v: unexpected request %+v", test.args, calls[0])
		}
		if !reflect.DeepEqual(url.Values(calls[0].query), test.query) {
			t.Errorf("%v: query %v, want %v", test.args, calls[0].query, test.query)
		}
	}
}

func TestMaintenanceTuningCommandsRejectBadInputBeforeSending(t *testing.T) {
	for _, test := range []struct {
		domain string
		args   []string
	}{
		{"asset-maintenance-plan", []string{"tuning", "list", "--status", "Approved"}},
		{"asset-maintenance-plan", []string{"tuning", "list", "--asset-guid", "12"}},
		{"asset-maintenance-plan", []string{"tuning", "list", "--page", "0"}},
		{"asset-maintenance-plan", []string{"tuning", "list", "--page-size", "101"}},
		{"asset-maintenance-plan", []string{"tuning", "list", tuningTestGUID}},
		{"asset-maintenance-plan", []string{"tuning", "preview"}},
		{"asset-maintenance-plan", []string{"tuning", "preview", emptyUUIDValue}},
		{"asset-maintenance-plan", []string{"check", "12"}},
		{"iot", []string{"rule", "replay", "12"}},
		{"iot", []string{"rule", "replay", tuningTestGUID, "--days", "0"}},
		{"iot", []string{"rule", "replay", tuningTestGUID, "--days", "91"}},
	} {
		calls, err := runRegisteredDomainCommand(t, test.domain, test.args...)
		if err == nil || len(calls) != 0 {
			t.Errorf("%v: calls %d, error %v", test.args, len(calls), err)
		}
	}
}

func TestMaintenanceTuningHasTheShortNameAndNoDecisionCommand(t *testing.T) {
	domain := findDomain("asset-maintenance-plan")
	if domain == nil || !containsExact(domain.Aliases, "maintenance-plan") {
		t.Fatal("expected the maintenance-plan alias")
	}
	var names []string
	for _, action := range domain.Actions {
		if action.Group == "tuning" {
			names = append(names, action.Name)
		}
	}
	if !reflect.DeepEqual(names, []string{"list", "preview"}) {
		t.Fatalf("tuning must stay read-only, got %v", names)
	}
	for _, other := range DefaultRegistry.domains {
		if other != domain && (other.Name == "maintenance-plan" || containsExact(other.Aliases, "maintenance-plan")) {
			t.Fatalf("maintenance-plan is also claimed by %s", other.Name)
		}
	}
	for tool, want := range map[string]string{
		maintenanceTuningListTool:     "uteamup_maintenance_tuning_list",
		maintenanceTuningPreviewTool:  "uteamup_maintenance_tuning_preview",
		"UteamupMaintenancePlanCheck": "uteamup_maintenance_plan_check",
		iotRuleReplayTool:             "uteamup_iot_rule_replay",
	} {
		if got := mcpToolName(tool); got != want {
			t.Errorf("tool name %s, want %s", got, want)
		}
	}
}

func TestMissingCountsAreShownAsUnknownNotZero(t *testing.T) {
	for _, test := range []struct{ name, tool, response, asJSON, asTable string }{
		{"replay without enough data", iotRuleReplayTool, `{"state":"InsufficientData","readingCount":4}`,
			`{"state":"InsufficientData","readingCount":4,"alarmCount":null,"suppressedCount":null,"alarmsPerWeek":null}`,
			`{"state":"InsufficientData","readingCount":4,"alarmCount":"unknown","suppressedCount":"unknown","alarmsPerWeek":"unknown"}`},
		{"replay with a real zero", iotRuleReplayTool, `{"state":"Ready","alarmCount":0,"suppressedCount":0,"alarmsPerWeek":0}`,
			`{"state":"Ready","alarmCount":0,"suppressedCount":0,"alarmsPerWeek":0}`,
			`{"state":"Ready","alarmCount":0,"suppressedCount":0,"alarmsPerWeek":0}`},
		{"list", maintenanceTuningListTool, `{"items":[{"kind":"shorten"},{"kind":"stop","minutesSavedPerYear":90}],"page":1}`,
			`{"items":[{"kind":"shorten","minutesSavedPerYear":null},{"kind":"stop","minutesSavedPerYear":90}],"page":1}`,
			`{"items":[{"kind":"shorten","minutesSavedPerYear":"unknown"},{"kind":"stop","minutesSavedPerYear":90}],"page":1}`},
		{"preview", maintenanceTuningPreviewTool, `{"canApprove":true,"trialEndsAtUtc":"new","proposal":{"kind":"merge","trialEndsAtUtc":"old"}}`,
			`{"canApprove":true,"trialEndsAtUtc":"new","proposal":{"kind":"merge","trialEndsAtUtc":"old","minutesSavedPerYear":null}}`,
			`{"canApprove":true,"trialEndsAtUtc":"new","kind":"merge","minutesSavedPerYear":"unknown"}`},
		{"other action", "UteamupAssetList", `{"items":[{"name":"Pump"}]}`, `{"items":[{"name":"Pump"}]}`, `{"items":[{"name":"Pump"}]}`},
	} {
		for format, want := range map[output.Format]string{output.FormatJSON: test.asJSON, output.FormatYAML: test.asJSON, output.FormatTable: test.asTable} {
			got := showUnknownValues(Action{ToolName: test.tool}, json.RawMessage(test.response), format)
			var gotValue, wantValue any
			if err := json.Unmarshal(got, &gotValue); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(want), &wantValue); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotValue, wantValue) {
				t.Errorf("%s as %s: got %s, want %s", test.name, format, got, want)
			}
		}
	}
	if got := showUnknownValues(Action{ToolName: iotRuleReplayTool}, json.RawMessage(`[]`), output.FormatTable); strings.TrimSpace(string(got)) != "[]" {
		t.Errorf("an unexpected shape must pass through, got %s", got)
	}
}
