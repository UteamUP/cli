package registry

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func maintenancePlanAction(t *testing.T, name string) (*Domain, Action) {
	t.Helper()
	domain := findDomain("asset-maintenance-plan")
	if domain == nil {
		t.Fatal("asset-maintenance-plan domain is not registered")
	}

	for _, action := range domain.Actions {
		if action.Name == name {
			return domain, action
		}
	}

	t.Fatalf("asset-maintenance-plan action %q is not registered", name)
	return nil, Action{}
}

func TestAssetMaintenancePlanRoutesAreGuidOnly(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		name string
		args map[string]any
		path string
	}{
		{name: "get", args: map[string]any{"planExternalGuid": "plan-guid"}, path: "/api/v1/maintenanceplans/plan-guid"},
		{name: "create", args: map[string]any{"assetExternalGuid": "asset-guid"}, path: "/api/v1/maintenanceplans/asset/asset-guid"},
		{name: "update", args: map[string]any{"planExternalGuid": "plan-guid"}, path: "/api/v1/maintenanceplans/plan-guid"},
		{name: "delete", args: map[string]any{"planExternalGuid": "plan-guid"}, path: "/api/v1/maintenanceplans/plan-guid"},
		{name: "items", args: map[string]any{"planExternalGuid": "plan-guid"}, path: "/api/v1/maintenanceplans/plan-guid/items"},
		{name: "item-add", args: map[string]any{"planExternalGuid": "plan-guid"}, path: "/api/v1/maintenanceplans/plan-guid/items"},
		{name: "item-update", args: map[string]any{"itemExternalGuid": "item-guid"}, path: "/api/v1/maintenanceplans/items/item-guid"},
		{name: "item-delete", args: map[string]any{"itemExternalGuid": "item-guid"}, path: "/api/v1/maintenanceplans/items/item-guid"},
		{name: "template-get", args: map[string]any{"templateExternalGuid": "template-guid"}, path: "/api/v1/maintenanceplans/templates/template-guid"},
		{name: "template-version", args: map[string]any{"templateExternalGuid": "template-guid"}, path: "/api/v1/maintenanceplans/templates/template-guid/versions"},
		{name: "due-projection", args: map[string]any{"planExternalGuid": "plan-guid"}, path: "/api/v1/maintenanceplans/plan-guid/due-projection"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			domain, action := maintenancePlanAction(t, testCase.name)
			path, consumed := buildRESTPath(domain, action, testCase.args)
			if path != testCase.path {
				t.Fatalf("path = %q, want %q", path, testCase.path)
			}
			if len(consumed) != 1 {
				t.Fatalf("consumed args = %v, want exactly one GUID argument", consumed)
			}
			if strings.Contains(action.RESTPath, "{id}") {
				t.Fatalf("RESTPath exposes an integer identity: %q", action.RESTPath)
			}
			for _, arg := range action.Args {
				if arg.Type != "uuid" || strings.EqualFold(arg.Name, "id") {
					t.Fatalf("public identity arg is not GUID-only: %+v", arg)
				}
			}
		})
	}
}

func TestAssetMaintenancePlanCoverageChecksOneAssetWithoutMutation(t *testing.T) {
	const asset = "11111111-1111-4111-8111-111111111111"
	const template = "22222222-2222-4222-8222-222222222222"
	_, action := maintenancePlanAction(t, "coverage")
	if action.ToolName != "UteamupAssetMaintenancePlanCoverage" || !action.RejectExtraArgs {
		t.Fatalf("unexpected coverage contract: %+v", action)
	}
	logged, _ := redactSensitiveActionValues(action, map[string]any{"serviceName": "Filter"}, nil)
	if logged["serviceName"] != "[REDACTED]" {
		t.Fatal("diagnostics must redact the service name")
	}
	requests, err := runRegisteredDomainCommand(t, "asset-maintenance-plan", "coverage", asset,
		"--service-name", "Filter", "--workorder-template-guid", template, "--calendar-interval-days", "30")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"serviceName": "Filter", "workorderTemplateGuid": template, "calendarIntervalDays": float64(30)}
	if len(requests) != 1 || requests[0].method != "POST" ||
		requests[0].path != "/api/v1/maintenanceplans/asset/"+asset+"/coverage" ||
		len(requests[0].query) > 0 || !reflect.DeepEqual(requests[0].body, want) {
		t.Fatalf("unexpected coverage request: %+v", requests)
	}
}

func TestMaintenanceCoverageRejectsInvalidGuidsBeforeSending(t *testing.T) {
	const asset = "11111111-1111-4111-8111-111111111111"
	for _, args := range [][]string{
		{"coverage", "42"},
		{"coverage", "00000000-0000-0000-0000-000000000000"},
		{"coverage", asset, "--workorder-template-guid", "42"},
		{"coverage", asset, "unexpected"},
	} {
		requests, err := runRegisteredDomainCommand(t, "asset-maintenance-plan", args...)
		if err == nil || len(requests) != 0 {
			t.Fatalf("coverage %v reached transport or did not fail: %+v", args, requests)
		}
	}
}

func TestAssetMaintenancePlanFlagsMirrorBackendModels(t *testing.T) {
	t.Parallel()

	_, list := maintenancePlanAction(t, "list")
	if len(list.Flags) != 2 || list.Flags[0].BodyName != "assetExternalGuid" || list.Flags[1].QueryName != "isActive" {
		t.Fatalf("list flags = %+v, want assetExternalGuid and the isActive filter", list.Flags)
	}

	for _, actionName := range []string{"create", "update"} {
		_, action := maintenancePlanAction(t, actionName)
		assertMaintenanceFlag(t, action, "name", "name", "string", true)
		assertMaintenanceFlag(t, action, "is-active", "isActive", "bool", false)
		assertMaintenanceFlag(t, action, "template-external-guid", "templateExternalGuid", "string", false)
		assertMaintenanceFlag(t, action, "effective-date", "effectiveDate", "string", false)
		assertMaintenanceFlag(t, action, "baseline-meter-value", "baselineMeterValue", "float", false)
		assertMaintenanceFlag(t, action, "baseline-meter-attribute-external-guid", "baselineMeterAttributeExternalGuid", "string", false)
		assertMaintenanceFlag(t, action, "consolidation-window-days", "consolidationWindowDays", "int", false)
		assertMaintenanceFlag(t, action, "due-trigger-policy", "dueTriggerPolicy", "int", false)
		assertMaintenanceFlag(t, action, "nesting-policy", "nestingPolicy", "int", false)
		assertMaintenanceFlag(t, action, "scheduling-horizon-days", "schedulingHorizonDays", "int", false)
		assertMaintenanceFlag(t, action, "cycle-start-offset", "cycleStartOffset", "int", false)
	}

	for _, actionName := range []string{"item-add", "item-update"} {
		_, action := maintenancePlanAction(t, actionName)
		assertMaintenanceFlag(t, action, "trigger-type", "triggerType", "int", false)
		assertMaintenanceFlag(t, action, "calendar-interval-days", "calendarIntervalDays", "int", false)
		assertMaintenanceFlag(t, action, "frequency-preset", "frequencyPreset", "int", false)
		assertMaintenanceFlag(t, action, "parent-item-external-guid", "parentItemExternalGuid", "string", false)
		assertMaintenanceFlag(t, action, "meter-interval-value", "meterIntervalValue", "float", false)
		assertMaintenanceFlag(t, action, "meter-attribute-definition-external-guid", "meterAttributeDefinitionExternalGuid", "string", false)
		assertMaintenanceFlag(t, action, "workorder-template-external-guid", "workorderTemplateExternalGuid", "string", false)
		assertMaintenanceFlag(t, action, "required-for-warranty", "isRequiredForWarranty", "bool", false)
		assertMaintenanceFlag(t, action, "required-for-certification", "isRequiredForCertification", "bool", false)
	}

	for _, actionName := range []string{"template-create", "template-version"} {
		_, action := maintenancePlanAction(t, actionName)
		assertMaintenanceFlag(t, action, "name", "name", "string", true)
		assertMaintenanceFlag(t, action, "consolidation-window-days", "consolidationWindowDays", "int", false)
		assertMaintenanceFlag(t, action, "nesting-policy", "nestingPolicy", "int", false)
	}

	_, templateList := maintenancePlanAction(t, "template-list")
	assertMaintenanceFlag(t, templateList, "include-history", "includeHistory", "bool", false)
	_, dueProjection := maintenancePlanAction(t, "due-projection")
	assertMaintenanceFlag(t, dueProjection, "as-of", "asOf", "string", false)
}

func TestAssetMaintenancePlanNestRouteUsesTwoGuids(t *testing.T) {
	t.Parallel()
	domain, action := maintenancePlanAction(t, "item-nest")
	path, consumed := buildRESTPath(domain, action, map[string]any{
		"planExternalGuid": "plan-guid",
		"itemExternalGuid": "item-guid",
	})
	if path != "/api/v1/maintenanceplans/plan-guid/items/item-guid/nest" {
		t.Fatalf("path = %q", path)
	}
	if len(consumed) != 2 {
		t.Fatalf("consumed args = %v, want two GUID arguments", consumed)
	}
	assertMaintenanceFlag(t, action, "parent-item-external-guid", "parentItemExternalGuid", "string", true)
}

func assertMaintenanceFlag(
	t *testing.T,
	action Action,
	name string,
	bodyName string,
	flagType string,
	required bool,
) {
	t.Helper()
	for _, flag := range action.Flags {
		if flag.Name != name {
			continue
		}

		actualBodyName := flag.BodyName
		if actualBodyName == "" {
			actualBodyName = toCamelCase(flag.Name)
		}
		if actualBodyName != bodyName || flag.Type != flagType || flag.Required != required {
			t.Fatalf("%s flag = %+v, want body=%q type=%q required=%t", name, flag, bodyName, flagType, required)
		}
		return
	}

	t.Fatalf("action %q is missing flag %q", action.Name, name)
}

func TestMaintenancePlanItemWritesSendTheManualReference(t *testing.T) {
	const documentGUID = "44444444-4444-4444-8444-444444444444"
	tests := []struct {
		args     []string
		method   string
		wantPath string
	}{
		{[]string{"item-add", codingTestGUID}, "POST", "/api/v1/maintenanceplans/" + codingTestGUID + "/items"},
		{[]string{"item-update", codingTestGUID}, "PUT", "/api/v1/maintenanceplans/items/" + codingTestGUID},
	}
	for _, test := range tests {
		t.Run(test.args[0], func(t *testing.T) {
			args := append(test.args, "--name", "Oil change", "--manual-document-guid", documentGUID, "--manual-page-number", "42")
			request, err := runCodingCommand(t, "asset-maintenance-plan", args...)
			if err != nil {
				t.Fatalf("%s: %v", test.args[0], err)
			}
			if request.method != test.method || request.path != test.wantPath {
				t.Fatalf("request = %s %s, want %s %s", request.method, request.path, test.method, test.wantPath)
			}
			if request.body["manualDocumentGuid"] != documentGUID {
				t.Errorf("manualDocumentGuid = %#v, want %s", request.body["manualDocumentGuid"], documentGUID)
			}
			if request.body["manualPageNumber"] != float64(42) {
				t.Errorf("manualPageNumber = %#v, want 42", request.body["manualPageNumber"])
			}
		})
	}
}

func TestMaintenancePlanItemRejectsAnInvalidManualDocumentGuid(t *testing.T) {
	request, err := runCodingCommand(t, "asset-maintenance-plan", "item-add", codingTestGUID,
		"--name", "Oil change", "--manual-document-guid", "nope")
	if err == nil {
		t.Fatal("expected a GUID validation error")
	}
	if request != nil {
		t.Fatalf("sent %s %s despite the invalid GUID", request.method, request.path)
	}
}

func TestCalendarMoveHonoursExplicitScope(t *testing.T) {
	const asset = "11111111-1111-4111-8111-111111111111"
	const item = "22222222-2222-4222-8222-222222222222"
	const operation = "33333333-3333-4333-8333-333333333333"
	file := filepath.Join(t.TempDir(), "reason")
	if err := os.WriteFile(file, []byte("Service window"), 0600); err != nil {
		t.Fatal(err)
	}
	flags := []string{"coverage-move", asset, "--item", item, "--operation", operation, "--revision", strings.Repeat("a", 64), "--service-name", "Oil", "--start-at", "2031-01-25T00:00:00Z", "--reason-file", file}
	if calls, err := runRegisteredDomainCommand(t, "asset-maintenance-plan", flags...); err == nil || len(calls) != 0 {
		t.Fatal("unconfirmed change")
	}
	calls, err := runRegisteredDomainCommand(t, "asset-maintenance-plan", append(flags, "--confirm")...)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].method != "POST" || calls[0].path != "/api/v1/maintenanceplans/asset/"+asset+"/coverage/move" {
		t.Fatal("wrong calendar endpoint")
	}
	body := calls[0].body
	if body["assetGuid"] != asset || body["itemGuid"] != item || body["operationGuid"] != operation || body["reason"] != "Service window" || body["confirmed"] != true || body["assetExternalGuid"] != nil {
		t.Fatal("wrong confirmed decision")
	}
	_, action := maintenancePlanAction(t, "coverage-move")
	logged, _ := redactSensitiveActionValues(action, body, nil)
	for _, k := range []string{"revision", "reason", "serviceName", "operationGuid"} {
		if logged[k] != "[REDACTED]" {
			t.Fatal("exposed private request details")
		}
	}
}
func TestCalendarMoveRejectsChangedEvidence(t *testing.T) {
	_, action := maintenancePlanAction(t, "coverage-move")
	for k, v := range map[string]any{"confirmed": false, "reason": "  ", "serviceName": "a\nb", "revision": "bad", "startAt": "2030-01-02"} {
		body := map[string]any{"assetExternalGuid": "11111111-1111-4111-8111-111111111111", "confirmed": true, "revision": strings.Repeat("a", 64), "startAt": "2031-01-25T00:00:00Z", "serviceName": "Oil", "reason": "Why"}
		body[k] = v
		if prepareCalendarMove(action, body) == nil {
			t.Fatal("accepted invalid " + k)
		}
	}
}
