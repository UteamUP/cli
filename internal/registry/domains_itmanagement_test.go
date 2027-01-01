package registry

import (
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func itManagementAction(t *testing.T, name string) Action {
	t.Helper()
	domain := findDomain("itmanagement")
	if domain == nil {
		t.Fatal("expected itmanagement domain to be registered")
	}
	for _, action := range domain.Actions {
		if action.Name == name {
			return action
		}
	}
	t.Fatalf("missing itmanagement action %q", name)
	return Action{}
}

func TestITManagementDomainMirrorsMCPTools(t *testing.T) {
	domain := findDomain("itmanagement")
	if domain == nil {
		t.Fatal("expected itmanagement domain to be registered")
	}
	expected := map[string]string{
		"dashboard":                 "UteamupITManagementDashboard",
		"upcoming":                  "UteamupITManagementUpcoming",
		"alerts":                    "UteamupITManagementAlertsList",
		"alert":                     "UteamupITManagementAlertGet",
		"alert-ack":                 "UteamupITManagementAlertAcknowledge",
		"alert-resolve":             "UteamupITManagementAlertResolve",
		"alert-to-workorder":        "UteamupITAlertToWorkorder",
		"alert-workorder-preview":   "UteamupITWorkorderPreview",
		"problem-to-workorder":      "UteamupITProblemToWorkorder",
		"problem-workorder-preview": "UteamupITProblemWorkorderPreview",
		"rules":                     "UteamupITManagementRulesList",
		"rule-get":                  "UteamupITManagementRuleGet",
		"rule-data-status":          "UteamupITManagementRuleDataStatus",
		"rule-create":               "UteamupITManagementRuleCreate",
		"rule-update":               "UteamupITManagementRuleUpdate",
		"rule-test":                 "UteamupITManagementRuleSimulate",
		"rule-enable":               "UteamupITManagementRuleSetActive",
		"rule-disable":              "UteamupITManagementRuleSetActive",
		"rule-delete":               "UteamupITManagementRuleDelete",
		"connections":               "UteamupITManagementConnectionsList",
		"connections-quota":         "UteamupITManagementConnectionsQuota",
		"resources":                 "UteamupITManagementResourcesList",
		"resource-children":         "UteamupITManagementResourceChildren",
		"resource-proposals":        "UteamupITManagementResourceProposals",
		"servicemap":                "UteamupITManagementServiceMapSummary",
		"flows":                     "UteamupITManagementFlowsSummary",
		"activity":                  "UteamupITManagementActivityLog",
	}
	for _, action := range domain.Actions {
		if tool, ok := expected[action.Name]; ok {
			if action.ToolName != tool {
				t.Errorf("action %q maps to %q, want %q", action.Name, action.ToolName, tool)
			}
			delete(expected, action.Name)
		}
	}
	for missing := range expected {
		t.Errorf("missing itmanagement action %q", missing)
	}
	for _, alias := range []string{"it", "it-management"} {
		found := false
		for _, a := range domain.Aliases {
			if a == alias {
				found = true
			}
		}
		if !found {
			t.Errorf("alias %q should be declared on the itmanagement domain", alias)
		}
	}
}

func TestITManagementChangesKeepsTheAlertInTheQuery(t *testing.T) {
	action := itManagementAction(t, "changes")
	if action.ToolName != "UteamupITManagementChanges" || action.MCPOnly {
		t.Fatalf("unexpected changes tool or transport: %s, MCP only: %t", action.ToolName, action.MCPOnly)
	}
	path, consumed := buildRESTPath(findDomain("itmanagement"), action, map[string]any{
		"alertGuid": "11111111-2222-4333-8444-555555555555",
	})
	if path != "/api/itmanagement/changes" || len(consumed) != 0 {
		t.Errorf("changes path = %q, consumed = %v, want alertGuid left for the query", path, consumed)
	}
}

// Every action must land on a real controller route. The released 2.26.0 derived
// GET /api/itmanagement for all of them, which is not a route, so each command returned 404.
func TestITManagementActionsRouteToTheBackendControllers(t *testing.T) {
	domain := findDomain("itmanagement")
	const guid = "11111111-2222-3333-4444-555555555555"
	cases := []struct {
		action string
		method string
		path   string
		args   map[string]any
	}{
		{"dashboard", "GET", "/api/itmanagement/dashboard", map[string]any{}},
		{"changes", "GET", "/api/itmanagement/changes", map[string]any{"resourceName": "LAUN-01", "windowHours": 24}},
		{"alerts", "GET", "/api/itmanagement/alerts", map[string]any{"state": "open"}},
		{"alert", "GET", "/api/itmanagement/alerts/" + guid, map[string]any{"alertGuid": guid}},
		{"alert-ack", "POST", "/api/itmanagement/alerts/" + guid + "/acknowledge", map[string]any{"alertGuid": guid, "reasonCode": "fixed"}},
		{"alert-resolve", "POST", "/api/itmanagement/alerts/" + guid + "/resolve", map[string]any{"alertGuid": guid, "reasonCode": "fixed"}},
		{"rules", "GET", "/api/itmanagement/rules", map[string]any{}},
		{"rule-get", "GET", "/api/itmanagement/rules/" + guid, map[string]any{"ruleGuid": guid}},
		{"rule-data-status", "GET", "/api/itmanagement/rules/data-status", map[string]any{}},
		{"rule-create", "POST", "/api/itmanagement/rules", map[string]any{"name": "Heartbeat"}},
		{"rule-update", "PUT", "/api/itmanagement/rules/" + guid, map[string]any{"ruleGuid": guid, "name": "Heartbeat"}},
		{"rule-test", "POST", "/api/itmanagement/rules/simulate", map[string]any{"rule": map[string]any{"name": "Heartbeat"}}},
		{"rule-enable", "PUT", "/api/itmanagement/rules/" + guid + "/active", map[string]any{"ruleGuid": guid}},
		{"rule-disable", "PUT", "/api/itmanagement/rules/" + guid + "/active", map[string]any{"ruleGuid": guid}},
		{"rule-delete", "DELETE", "/api/itmanagement/rules/" + guid, map[string]any{"ruleGuid": guid}},
		{"connections", "GET", "/api/itmanagement/connections", map[string]any{}},
		{"connections-quota", "GET", "/api/itmanagement/connections/quota", map[string]any{}},
		{"resources", "GET", "/api/itmanagement/resources", map[string]any{"mapped": false}},
		{"servicemap", "GET", "/api/itmanagement/servicemap", map[string]any{"windowHours": 24}},
		{"flows", "GET", "/api/itmanagement/network/flows", map[string]any{"windowHours": 24}},
		{"activity", "GET", "/api/itmanagement/logs/activity", map[string]any{"failedOnly": true, "rowLimit": 200}},
	}
	for _, tc := range cases {
		t.Run(tc.action, func(t *testing.T) {
			action := itManagementAction(t, tc.action)
			if action.HTTPMethod != tc.method {
				t.Errorf("method = %q, want %q", action.HTTPMethod, tc.method)
			}
			path, consumed := buildRESTPath(domain, action, tc.args)
			if path != tc.path {
				t.Errorf("path = %q, want %q", path, tc.path)
			}
			if _, usesGuid := tc.args["alertGuid"]; usesGuid && (len(consumed) != 1 || consumed[0] != "alertGuid") {
				t.Errorf("consumed = %v, want the alert GUID removed from the body", consumed)
			}
			if _, usesGuid := tc.args["ruleGuid"]; usesGuid && (len(consumed) != 1 || consumed[0] != "ruleGuid") {
				t.Errorf("consumed = %v, want the rule GUID removed from the body", consumed)
			}
		})
	}
}

func TestITManagementQueryFlagsUseTheBackendParameterNames(t *testing.T) {
	want := map[string]map[string]string{
		"alerts":    {"severity": "minimumSeverity", "asset-guid": "assetGuid", "rule-guid": "ruleGuid", "limit": "pageSize"},
		"resources": {"include-stale": "includeStale", "type": "resourceType", "asset-guid": "assetGuid", "limit": "pageSize"},
		"flows":     {"asset-guid": "assetGuid", "window-hours": "windowHours", "denied-only": "deniedOnly", "limit": "pageSize"},
		"activity":  {"from": "fromUtc", "to": "toUtc", "failed-only": "failedOnly", "search": "textContains", "resource-group": "resourceGroup", "subscription-id": "subscriptionId", "limit": "rowLimit"},
		"changes":   {"alert-guid": "alertGuid", "resource-guid": "resourceGuid", "name": "resourceName", "to": "failedAtUtc", "window-hours": "windowHours", "include-dependencies": "includeDependencies", "include-window-counts": "includeWindowCounts", "limit": "maxEntries"},
	}
	for actionName, flags := range want {
		action := itManagementAction(t, actionName)
		byName := map[string]FlagDef{}
		for _, flag := range action.Flags {
			byName[flag.Name] = flag
			if flag.Name == "id" || flag.BodyName == "id" {
				t.Errorf("%s exposes an integer id flag", actionName)
			}
		}
		for flag, body := range flags {
			if byName[flag].BodyName != body {
				t.Errorf("%s --%s sends %q, backend binds %q", actionName, flag, byName[flag].BodyName, body)
			}
		}
	}
	if flag := itManagementAction(t, "alerts").Flags; flag[len(flag)-2].Default != 50 {
		t.Errorf("alerts --limit must default to 50")
	}
	activity := itManagementAction(t, "activity")
	if activity.MCPOnly {
		t.Errorf("activity must use the REST logs/activity route like the other IT actions")
	}
	if flag := activity.Flags; len(flag) != 7 {
		t.Errorf("activity flags = %+v, want the seven ITActivityLogQuery filters", flag)
	} else if limit, isInt := flag[6].Default.(int); flag[6].Name != "limit" || !isInt || limit != 200 {
		t.Errorf("activity --limit must default to int 200, got %+v", flag[6])
	}
}

func TestITManagementAlertActionsTakeAValidatedAlertGuid(t *testing.T) {
	for _, name := range []string{"alert", "alert-ack", "alert-resolve"} {
		action := itManagementAction(t, name)
		if len(action.Args) != 1 {
			t.Fatalf("%s args = %+v, want one alert GUID", name, action.Args)
		}
		arg := action.Args[0]
		if arg.Name != "alert-guid" || arg.BodyName != "alertGuid" || arg.Type != "non-empty-uuid" || !arg.Required {
			t.Errorf("%s alert selector = %+v, want a required non-empty GUID mapped to alertGuid", name, arg)
		}
	}
}

func TestITManagementRuleActionsTakeAValidatedRuleGuid(t *testing.T) {
	for _, name := range []string{"rule-get", "rule-update", "rule-enable", "rule-disable", "rule-delete"} {
		action := itManagementAction(t, name)
		if len(action.Args) != 1 {
			t.Fatalf("%s args = %+v, want one rule GUID", name, action.Args)
		}
		arg := action.Args[0]
		if arg.Name != "rule-guid" || arg.BodyName != "ruleGuid" || arg.Type != "non-empty-uuid" || !arg.Required {
			t.Errorf("%s rule selector = %+v, want a required non-empty GUID mapped to ruleGuid", name, arg)
		}
	}
}

// The asset page asks which Azure resource an asset is linked to: the GUID is a query filter, never a path segment.
func TestITManagementResourcesAssetGuidIsAQueryFilter(t *testing.T) {
	domain := findDomain("itmanagement")
	action := itManagementAction(t, "resources")
	const guid = "11111111-2222-3333-4444-555555555555"
	for _, flag := range action.Flags {
		if flag.Name == "asset-guid" && flag.Type != "string" {
			t.Errorf("--asset-guid type = %q, want string like the alerts flag", flag.Type)
		}
	}
	path, consumed := buildRESTPath(domain, action, map[string]any{"assetGuid": guid})
	if path != "/api/itmanagement/resources" || len(consumed) != 0 {
		t.Errorf("path = %q, consumed = %v, want the asset GUID left for the query string", path, consumed)
	}
}

func TestITManagementResourceGraphActions(t *testing.T) {
	children := itManagementAction(t, "resource-children")
	if children.RESTPath != "resources/{resourceGuid}/children" {
		t.Errorf("resource-children REST path is %q", children.RESTPath)
	}
	if children.HTTPMethod != "GET" {
		t.Errorf("resource-children should be a read, got %q", children.HTTPMethod)
	}
	var guid *FlagDef
	for i := range children.Flags {
		if children.Flags[i].Name == "resource-guid" {
			guid = &children.Flags[i]
		}
	}
	if guid == nil {
		t.Fatal("resource-children must take --resource-guid")
	}
	if !guid.Required {
		t.Error("--resource-guid must be required; there is no sensible default parent")
	}
	if guid.BodyName != "resourceGuid" {
		t.Errorf("--resource-guid maps to %q, want resourceGuid", guid.BodyName)
	}

	proposals := itManagementAction(t, "resource-proposals")
	if proposals.RESTPath != "resources/proposals" {
		t.Errorf("resource-proposals REST path is %q", proposals.RESTPath)
	}
	if proposals.HTTPMethod != "GET" {
		t.Errorf("reading a verdict must not mutate; got %q", proposals.HTTPMethod)
	}
	// Deciding a proposal creates an asset, so it is deliberately not exposed as a CLI action.
	for _, action := range findDomain("itmanagement").Actions {
		if action.Name == "resource-proposal-decide" {
			t.Error("deciding a proposal is a human review step, not a CLI action")
		}
	}
}

// The service map is BUILT from its scope server-side, before the node cap, so the CLI has to be able
// to send each scope as a repeatable flag rather than a single joined value.
func TestITManagementServiceMapScopeFlags(t *testing.T) {
	action := itManagementAction(t, "servicemap")
	want := map[string]string{
		"subscription-id": "subscriptionIds",
		"resource-group":  "resourceGroups",
		"location":        "locations",
		"resource-guid":   "resourceGuids",
	}
	found := map[string]bool{}
	for _, flag := range action.Flags {
		body, ok := want[flag.Name]
		if !ok {
			continue
		}
		if flag.BodyName != body {
			t.Errorf("flag %q sends %q, want %q", flag.Name, flag.BodyName, body)
		}
		if flag.Type != "stringSlice" {
			t.Errorf("flag %q is %q, want stringSlice so it can be repeated", flag.Name, flag.Type)
		}
		found[flag.Name] = true
	}
	for name := range want {
		if !found[name] {
			t.Errorf("servicemap is missing the %q scope flag", name)
		}
	}
}

// Every field of ITAlertRuleUpsertModel. PUT replaces the whole rule, so a field without a flag would be
// reset by every update and the caller could not prevent it.
func TestITManagementRuleFlagsCoverTheWholeUpsertModel(t *testing.T) {
	want := []string{
		"name", "description", "connectionGuid", "kind", "condition", "sources", "minimumSeverity", "titlePattern",
		"resourceTypes", "resourceGroup", "assetScopeGuids", "assetTypeGuid", "windowMinutes", "thresholdValue",
		"autoResolveAfterMinutes", "reopenGraceMinutes", "breachCount", "recoveryCount", "severity", "cooldownMinutes",
		"maximumActionsPerDay", "suppressDuringMaintenance", "automationGuid", "workorderTemplateGuid",
		"workorderActionMode", "workorderAfterMinutes", "workorderOnAutomationFailure", "isSimulationOnly", "isActive", "priority", "stopAfterMatch", "actorUserGuid", "onResolve",
	}
	for _, name := range []string{"rule-create", "rule-update"} {
		action := itManagementAction(t, name)
		sent := map[string]FlagDef{}
		for _, flag := range action.Flags {
			body := flag.BodyName
			if body == "" {
				body = toCamelCase(flag.Name)
			}
			sent[body] = flag
			if flag.Default != nil {
				t.Errorf("%s --%s sends the default %v; the API owns the defaults", name, flag.Name, flag.Default)
			}
			if flag.Required != (body == "name") {
				t.Errorf("%s --%s required = %v; the API requires only the name", name, flag.Name, flag.Required)
			}
		}
		for _, field := range want {
			if _, ok := sent[field]; !ok {
				t.Errorf("%s has no flag for %q", name, field)
			}
		}
		if len(action.Flags) != len(want) {
			t.Errorf("%s has %d flags, the model has %d fields", name, len(action.Flags), len(want))
		}
		if err := validateActionDefinition(action); err != nil {
			t.Errorf("%s definition: %v", name, err)
		}
		for _, condition := range sent["condition"].AllowedValues {
			if condition == "defenderAlert" || condition == "defenderRecommendation" {
				t.Errorf("%s offers %q, which can never fire", name, condition)
			}
		}
	}
	help := itManagementAction(t, "rule-update").Description
	for _, phrase := range []string{"Replace", "every field you want to keep", "turns on", "test mode"} {
		if !strings.Contains(help, phrase) {
			t.Errorf("rule-update help %q must say %q", help, phrase)
		}
	}
}

func TestITManagementRuleCreateSendsOnlyWhatTheCallerGave(t *testing.T) {
	request, err := runCodingCommand(t, "itmanagement", "rule-create",
		"--name", "Disk almost full", "--kind", "stateCondition", "--condition", "diskSpaceLow", "--threshold", "7.5",
		"--severity", "error", "--asset-guid", codingTestGUID, "--source", "syslog", "--source", "webhook",
		"--simulation-only=false", "--workorder-template-guid", stakeholderNoticeTestItemGUID)
	if err != nil {
		t.Fatalf("rule-create: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/itmanagement/rules" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	want := map[string]any{
		"name": "Disk almost full", "kind": "stateCondition", "condition": "diskSpaceLow", "thresholdValue": 7.5,
		"severity": "error", "assetScopeGuids": []any{codingTestGUID}, "sources": []any{"syslog", "webhook"},
		"isSimulationOnly": false, "workorderTemplateGuid": stakeholderNoticeTestItemGUID,
	}
	if !reflect.DeepEqual(request.body, want) {
		t.Errorf("body = %#v, want %#v", request.body, want)
	}
}

func TestITManagementRuleUpdateReplacesTheRuleAtItsGuid(t *testing.T) {
	request, err := runCodingCommand(t, "itmanagement", "rule-update", codingTestGUID, "--name", "Heartbeat", "--active=false")
	if err != nil {
		t.Fatalf("rule-update: %v", err)
	}
	if request.method != http.MethodPut || request.path != "/api/itmanagement/rules/"+codingTestGUID {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if want := map[string]any{"name": "Heartbeat", "isActive": false}; !reflect.DeepEqual(request.body, want) {
		t.Errorf("body = %#v, want %#v", request.body, want)
	}
}

func TestITManagementRuleEnableAndDisableSendOnlyTheSwitch(t *testing.T) {
	for name, active := range map[string]bool{"rule-enable": true, "rule-disable": false} {
		request, err := runCodingCommand(t, "itmanagement", name, codingTestGUID)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if request.method != http.MethodPut || request.path != "/api/itmanagement/rules/"+codingTestGUID+"/active" {
			t.Errorf("%s request = %s %s", name, request.method, request.path)
		}
		if want := map[string]any{"isActive": active}; !reflect.DeepEqual(request.body, want) {
			t.Errorf("%s body = %#v, want %#v", name, request.body, want)
		}
	}
}

// The simulate route tests an unsaved rule, so the rule travels under "rule" and no rule GUID is involved.
func TestITManagementRuleTestWrapsTheRuleFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rule.json")
	content := `{"ruleGuid":"` + codingTestGUID + `","name":"Heartbeat","kind":"stateCondition","condition":"heartbeatMissing","dataState":"ready"}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write rule: %v", err)
	}
	request, err := runCodingCommand(t, "itmanagement", "rule-test", "--rule-file", path, "--alert-guid", stakeholderNoticeTestItemGUID)
	if err != nil {
		t.Fatalf("rule-test: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/itmanagement/rules/simulate" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	want := map[string]any{
		"rule": map[string]any{
			"ruleGuid": codingTestGUID, "name": "Heartbeat", "kind": "stateCondition", "condition": "heartbeatMissing", "dataState": "ready",
		},
		"sampleAlertGuids": []any{stakeholderNoticeTestItemGUID},
	}
	if !reflect.DeepEqual(request.body, want) {
		t.Errorf("body = %#v, want %#v", request.body, want)
	}
}

func TestITManagementRuleDataStatusFiltersByConnectionOnTheQuery(t *testing.T) {
	request, err := runCodingCommand(t, "itmanagement", "rule-data-status", "--connection-guid", codingTestGUID)
	if err != nil {
		t.Fatalf("rule-data-status: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/itmanagement/rules/data-status" ||
		request.query.Get("connectionGuid") != codingTestGUID {
		t.Errorf("request = %s %s %v", request.method, request.path, request.query)
	}
}

func TestITManagementRuleDeleteKeepsTheConfirmationLocal(t *testing.T) {
	request, err := runCodingCommand(t, "itmanagement", "rule-delete", codingTestGUID, "--confirm")
	if err != nil {
		t.Fatalf("rule-delete: %v", err)
	}
	if request.method != http.MethodDelete || request.path != "/api/itmanagement/rules/"+codingTestGUID {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if len(request.query) != 0 || len(request.body) != 0 {
		t.Errorf("delete sent query %v and body %#v", request.query, request.body)
	}
}

func TestITManagementRuleActionsRejectInvalidInputBeforeSending(t *testing.T) {
	cases := [][]string{
		{"rule-get", "not-a-guid"},
		{"rule-get", emptyUUIDValue},
		{"rule-data-status", "--connection-guid", "nope"},
		{"rule-create"},
		{"rule-create", "--name", " "},
		{"rule-create", "--name", "x", "--kind", "event"},
		{"rule-create", "--name", "x", "--condition", "defenderAlert"},
		{"rule-create", "--name", "x", "--severity", "Warning"},
		{"rule-create", "--name", "x", "--threshold", "ten"},
		{"rule-create", "--name", "x", "--workorder-template-guid", "nope"},
		{"rule-update", codingTestGUID},
		{"rule-update", "not-a-guid", "--name", "x"},
		{"rule-test"},
		{"rule-enable"},
		{"rule-disable", "not-a-guid"},
		{"rule-delete", codingTestGUID},
		{"rule-delete", codingTestGUID, "--confirm=false"},
		{"rule-delete", "not-a-guid", "--confirm"},
		{"rule-create", "--name", "x", "--workorder-after-minutes", "soon"},
		{"alerts", "--workorder-guid", "nope"},
		{"alert-to-workorder"},
		{"alert-to-workorder", "not-a-guid"},
		{"alert-to-workorder", codingTestGUID, "--existing-workorder-guid", "nope"},
		{"alert-to-workorder", codingTestGUID, "--additional-alert-guid", strings.Repeat(codingTestGUID+",", 200) + codingTestGUID},
		{"alert-workorder-preview", emptyUUIDValue},
		{"problem-to-workorder", "not-a-guid"},
		{"problem-to-workorder", codingTestGUID, "--workorder-template-guid", emptyUUIDValue},
		{"problem-workorder-preview", "not-a-guid"},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "itmanagement", args...)
		if err == nil {
			t.Errorf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Errorf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}

func TestITChannelCommands(t *testing.T) {
	domain := findDomain("itmanagement")
	format := "json"
	cmd := buildDomainCommand(domain, nil, nil, &format, &ExportConfig{})
	for name, want := range map[string]string{"list": "channels", "show": "channels/{serverGuid}", "coverage": "channels/coverage"} {
		action, _, err := cmd.Find([]string{"channel", name})
		if err != nil || action.Name() != name || action.Parent().Name() != "channel" {
			t.Fatalf("missing channel %s: %v", name, err)
		}
		found := false
		for _, a := range domain.Actions {
			if a.Group == "channel" && a.Name == name {
				found = a.HTTPMethod == http.MethodGet && a.RESTPath == want
				if name == "show" && (len(a.Args) != 1 || !a.Args[0].Required || a.Args[0].Type != "non-empty-uuid") {
					t.Fatal("show must require a GUID")
				}
			}
		}
		if !found {
			t.Errorf("wrong route for %s", name)
		}
	}
}

func TestITManagementWorkorderActions(t *testing.T) {
	t.Run("alert-to-workorder", func(t *testing.T) {
		request, err := runCodingCommand(t, "itmanagement",
			"alert-to-workorder", codingTestGUID,
			"--workorder-template-guid", codingTestGUID,
			"--knowledge-article-guid", codingTestGUID,
			"--additional-alert-guid", codingTestGUID,
			"--attempted-steps", "Restarted service",
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if request.method != http.MethodPost || request.path != "/api/itmanagement/alerts/"+codingTestGUID+"/create-workorder" {
			t.Fatalf("request = %s %s", request.method, request.path)
		}
		if request.body["workorderTemplateGuid"] != codingTestGUID {
			t.Errorf("workorderTemplateGuid = %v, want %s", request.body["workorderTemplateGuid"], codingTestGUID)
		}
		if request.body["knowledgeArticleGuid"] != codingTestGUID {
			t.Errorf("knowledgeArticleGuid = %v, want %s", request.body["knowledgeArticleGuid"], codingTestGUID)
		}
		if alerts, ok := request.body["additionalAlertGuids"].([]any); !ok || len(alerts) != 1 || alerts[0] != codingTestGUID {
			t.Errorf("additionalAlertGuids = %v, want [%s]", request.body["additionalAlertGuids"], codingTestGUID)
		}
		if request.body["attemptedSteps"] != "Restarted service" {
			t.Errorf("attemptedSteps = %v, want Restarted service", request.body["attemptedSteps"])
		}
	})

	for _, kind := range []string{"alert", "problem"} {
		t.Run(kind+" direct sends no options", func(t *testing.T) {
			request, err := runCodingCommand(t, "itmanagement", kind+"-to-workorder", codingTestGUID)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if request.path != "/api/itmanagement/"+kind+"s/"+codingTestGUID+"/create-workorder" || len(request.body) != 0 {
				t.Errorf("request = %s %#v, want an empty body", request.path, request.body)
			}
		})
		t.Run(kind+" links an existing work order", func(t *testing.T) {
			request, err := runCodingCommand(t, "itmanagement", kind+"-to-workorder", codingTestGUID, "--existing-workorder-guid", codingTestGUID)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(request.body) != 1 || request.body["existingWorkorderGuid"] != codingTestGUID {
				t.Errorf("body = %#v, want only existingWorkorderGuid", request.body)
			}
		})
	}

	t.Run("problem-to-workorder request-only", func(t *testing.T) {
		request, err := runCodingCommand(t, "itmanagement",
			"problem-to-workorder", codingTestGUID,
			"--request-only",
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if request.method != http.MethodPost || request.path != "/api/itmanagement/problems/"+codingTestGUID+"/create-workorder" {
			t.Fatalf("request = %s %s", request.method, request.path)
		}
		if request.body["requestOnly"] != true {
			t.Errorf("requestOnly = %v, want true", request.body["requestOnly"])
		}
	})

	t.Run("alert-workorder-preview", func(t *testing.T) {
		request, err := runCodingCommand(t, "itmanagement", "alert-workorder-preview", codingTestGUID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if request.method != http.MethodGet || request.path != "/api/itmanagement/alerts/"+codingTestGUID+"/workorder-preview" {
			t.Fatalf("request = %s %s", request.method, request.path)
		}
	})

	t.Run("problem-workorder-preview", func(t *testing.T) {
		request, err := runCodingCommand(t, "itmanagement", "problem-workorder-preview", codingTestGUID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if request.method != http.MethodGet || request.path != "/api/itmanagement/problems/"+codingTestGUID+"/workorder-preview" {
			t.Fatalf("request = %s %s", request.method, request.path)
		}
	})

	t.Run("alerts reverse list", func(t *testing.T) {
		request, err := runCodingCommand(t, "itmanagement", "alerts", "--workorder-guid", codingTestGUID, "--include-detected")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if request.method != http.MethodGet || request.path != "/api/itmanagement/alerts" {
			t.Fatalf("request = %s %s", request.method, request.path)
		}
		if request.query.Get("workorderGuid") != codingTestGUID {
			t.Errorf("workorderGuid = %q, want %s", request.query.Get("workorderGuid"), codingTestGUID)
		}
		if request.query.Get("includeDetected") != "true" {
			t.Errorf("includeDetected = %q, want true", request.query.Get("includeDetected"))
		}
	})

	t.Run("rule-create new workorder fields", func(t *testing.T) {
		request, err := runCodingCommand(t, "itmanagement",
			"rule-create",
			"--name", "Auto WO rule",
			"--workorder-after-minutes", "30",
			"--workorder-on-automation-failure",
			"--automation-guid", codingTestGUID,
		)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if request.method != http.MethodPost || request.path != "/api/itmanagement/rules" {
			t.Fatalf("request = %s %s", request.method, request.path)
		}
		if request.body["workorderAfterMinutes"] != float64(30) {
			t.Errorf("workorderAfterMinutes = %v, want 30", request.body["workorderAfterMinutes"])
		}
		if request.body["workorderOnAutomationFailure"] != true {
			t.Errorf("workorderOnAutomationFailure = %v, want true", request.body["workorderOnAutomationFailure"])
		}
	})
}

// The server group reads only. A name is resolved, and an ambiguous one refused, by the
// backend inside the key's tenant, so the CLI must pass it on unchanged.
func TestITManagementServerGroupIsReadOnly(t *testing.T) {
	want := map[string]string{
		"list":     "UteamupITManagementServersList",
		"show":     "UteamupITManagementServerHealth",
		"disks":    "UteamupITManagementServerDisks",
		"services": "UteamupITManagementServerServices",
	}
	domain := findDomain("itmanagement")
	for _, action := range domain.Actions {
		if action.Group != "server" {
			continue
		}
		if action.ToolName != want[action.Name] {
			t.Errorf("server %s maps to %q, want %q", action.Name, action.ToolName, want[action.Name])
		}
		delete(want, action.Name)
		if action.Name == "list" {
			if path, _ := buildRESTPath(domain, action, map[string]any{}); path != "/api/itmanagement/servers" || action.HTTPMethod != "GET" {
				t.Errorf("server list = %s %s", action.HTTPMethod, path)
			}
			continue
		}
		if !action.MCPOnly || len(action.Args) != 1 || action.Args[0].Name != "name" || action.Args[0].Required ||
			len(action.Flags) != 1 || action.Flags[0].BodyName != "resourceGuid" || action.Flags[0].Type != "non-empty-uuid" {
			t.Errorf("server %s must take an optional name or --resource-guid through MCP", action.Name)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing server commands: %v", want)
	}
}
