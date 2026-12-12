package registry

import (
	"net/http"
	"testing"
)

// Phase 3 industry coding: journal measurement suggestions, email intake, the cost baseline,
// stock item used-on codes and the maintenance book by code.

func TestIndustryCodingPhase3ActionsMirrorTheBackendTools(t *testing.T) {
	tests := []struct {
		domain, action, tool, method, path string
		args                               map[string]any
	}{
		{"journal", "measurement-suggestions", "UteamupJournalMeasurementSuggestionsList", "GET", "/api/journal/measurement-suggestions", nil},
		{"journal", "measurement-suggestion-confirm", "UteamupJournalMeasurementSuggestionConfirm", "POST",
			"/api/journal/measurement-suggestions/" + codingTestGUID + "/confirm", map[string]any{"suggestionGuid": codingTestGUID}},
		{"journal", "measurement-suggestion-reject", "UteamupJournalMeasurementSuggestionReject", "POST",
			"/api/journal/measurement-suggestions/" + codingTestGUID + "/reject", map[string]any{"suggestionGuid": codingTestGUID}},
		{"document-import", "email-inbox", "UteamupDocumentimportEmailInbox", "GET", "/api/documentimport/email/inbox", nil},
		{"document-import", "email-take-in", "UteamupDocumentimportEmailTakeIn", "POST",
			"/api/documentimport/email/" + codingTestGUID + "/take-in", map[string]any{"documentGuid": codingTestGUID}},
		{"cost-baseline", "list", "UteamupCostbaselineList", "GET", "/api/costbaseline", nil},
		{"cost-baseline", "get", "UteamupCostbaselineGet", "GET", "/api/costbaseline/" + codingTestGUID, map[string]any{"observationGuid": codingTestGUID}},
		{"cost-baseline", "create", "UteamupCostbaselineCreate", "POST", "/api/costbaseline", nil},
		{"cost-baseline", "update", "UteamupCostbaselineUpdate", "PUT", "/api/costbaseline/" + codingTestGUID, map[string]any{"observationGuid": codingTestGUID}},
		{"cost-baseline", "archive", "UteamupCostbaselineArchive", "POST",
			"/api/costbaseline/" + codingTestGUID + "/archive", map[string]any{"observationGuid": codingTestGUID}},
		{"cost-baseline", "restore", "UteamupCostbaselineRestore", "POST",
			"/api/costbaseline/" + codingTestGUID + "/restore", map[string]any{"observationGuid": codingTestGUID}},
		{"stock", "item-used-on-codes", "UteamupStockItemUsedOnCodes", "GET",
			"/api/stock/items/" + codingTestGUID + "/used-on-codes", map[string]any{"stockItemGuid": codingTestGUID}},
		{"asset-maintenance-plan", "book", "UteamupMaintenanceplanBook", "GET",
			"/api/v1/maintenanceplans/by-code/" + codingTestGUID + "/book", map[string]any{"codeGuid": codingTestGUID}},
	}
	for _, test := range tests {
		t.Run(test.domain+"/"+test.action, func(t *testing.T) {
			domain := findDomain(test.domain)
			if domain == nil {
				t.Fatalf("expected %s domain to be registered", test.domain)
			}
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on %s", test.action, test.domain)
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
		})
	}
}

func TestMeasurementSuggestionsSendsFiltersAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "journal", "measurement-suggestions",
		"--status", "all", "--journal-guid", codingTestGUID, "--page", "2", "--page-size", "25")
	if err != nil {
		t.Fatalf("measurement-suggestions: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/journal/measurement-suggestions" {
		t.Fatalf("request = %s %s, want GET /api/journal/measurement-suggestions", request.method, request.path)
	}
	want := map[string]string{"status": "all", "journalGuid": codingTestGUID, "page": "2", "pageSize": "25"}
	for key, value := range want {
		if got := request.query.Get(key); got != value {
			t.Errorf("query %s = %q, want %q", key, got, value)
		}
	}
}

func TestMeasurementSuggestionsDefaultsToPending(t *testing.T) {
	request, err := runCodingCommand(t, "journal", "measurement-suggestions")
	if err != nil {
		t.Fatalf("measurement-suggestions: %v", err)
	}
	if got := request.query.Get("status"); got != "pending" {
		t.Errorf("status = %q, want pending", got)
	}
}

func TestMeasurementSuggestionsRejectsAnUnknownStatusBeforeSending(t *testing.T) {
	request, err := runCodingCommand(t, "journal", "measurement-suggestions", "--status", "maybe")
	if err == nil {
		t.Fatal("expected a status validation error")
	}
	if request != nil {
		t.Fatalf("sent %s %s despite the unknown status", request.method, request.path)
	}
}

func TestMeasurementSuggestionConfirmSendsTheCorrectedValue(t *testing.T) {
	request, err := runCodingCommand(t, "journal", "measurement-suggestion-confirm", codingTestGUID,
		"--value", "12.75", "--reading-at", "2026-12-01T06:00:00Z")
	if err != nil {
		t.Fatalf("measurement-suggestion-confirm: %v", err)
	}
	wantPath := "/api/journal/measurement-suggestions/" + codingTestGUID + "/confirm"
	if request.method != http.MethodPost || request.path != wantPath {
		t.Fatalf("request = %s %s, want POST %s", request.method, request.path, wantPath)
	}
	if request.body["value"] != 12.75 {
		t.Errorf("value = %#v, want 12.75", request.body["value"])
	}
	if request.body["readingAt"] != "2026-12-01T06:00:00Z" {
		t.Errorf("readingAt = %#v, want 2026-12-01T06:00:00Z", request.body["readingAt"])
	}
	if _, leaked := request.body["suggestionGuid"]; leaked {
		t.Errorf("suggestionGuid leaked into the body: %#v", request.body)
	}
}

func TestMeasurementSuggestionConfirmOmitsAnUnsetValue(t *testing.T) {
	request, err := runCodingCommand(t, "journal", "measurement-suggestion-confirm", codingTestGUID)
	if err != nil {
		t.Fatalf("measurement-suggestion-confirm: %v", err)
	}
	if _, sent := request.body["value"]; sent {
		t.Errorf("value = %#v, want it omitted so the parsed value is kept", request.body["value"])
	}
}

func TestMeasurementSuggestionActionsRequireAGuid(t *testing.T) {
	for _, action := range []string{"measurement-suggestion-confirm", "measurement-suggestion-reject"} {
		request, err := runCodingCommand(t, "journal", action, "not-a-guid")
		if err == nil {
			t.Fatalf("%s: expected a GUID validation error", action)
		}
		if request != nil {
			t.Fatalf("%s: sent %s %s despite the invalid GUID", action, request.method, request.path)
		}
	}
}

func TestEmailInboxSendsTheStatus(t *testing.T) {
	request, err := runCodingCommand(t, "document-import", "email-inbox", "--status", "all")
	if err != nil {
		t.Fatalf("email-inbox: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/documentimport/email/inbox" {
		t.Fatalf("request = %s %s, want GET /api/documentimport/email/inbox", request.method, request.path)
	}
	if got := request.query.Get("status"); got != "all" {
		t.Errorf("status = %q, want all", got)
	}
}

func TestEmailTakeInSendsTheCodes(t *testing.T) {
	const codeB = "77777777-7777-4777-8777-777777777777"

	request, err := runCodingCommand(t, "document-import", "email-take-in", codingTestGUID,
		"--codes", codingTestGUID+","+codeB)
	if err != nil {
		t.Fatalf("email-take-in: %v", err)
	}
	wantPath := "/api/documentimport/email/" + codingTestGUID + "/take-in"
	if request.method != http.MethodPost || request.path != wantPath {
		t.Fatalf("request = %s %s, want POST %s", request.method, request.path, wantPath)
	}
	codes, ok := request.body["codeGuids"].([]any)
	if !ok || len(codes) != 2 || codes[0] != codingTestGUID || codes[1] != codeB {
		t.Errorf("codeGuids = %#v, want [%s %s]", request.body["codeGuids"], codingTestGUID, codeB)
	}
}

func TestEmailTakeInRequiresCodes(t *testing.T) {
	request, err := runCodingCommand(t, "document-import", "email-take-in", codingTestGUID)
	if err == nil {
		t.Fatal("expected a missing --codes error")
	}
	if request != nil {
		t.Fatalf("sent %s %s without codes", request.method, request.path)
	}
}

func TestCostBaselineListSendsFiltersAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "cost-baseline", "list",
		"--code-guid", codingTestGUID, "--include-child-codes=false", "--q", "seal", "--include-archived")
	if err != nil {
		t.Fatalf("cost-baseline list: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/costbaseline" {
		t.Fatalf("request = %s %s, want GET /api/costbaseline", request.method, request.path)
	}
	want := map[string]string{
		"codeGuid": codingTestGUID, "includeChildCodes": "false", "q": "seal", "includeArchived": "true",
		"page": "1", "pageSize": "50",
	}
	for key, value := range want {
		if got := request.query.Get(key); got != value {
			t.Errorf("query %s = %q, want %q", key, got, value)
		}
	}
}

func TestCostBaselineCreateSendsTheObservation(t *testing.T) {
	request, err := runCodingCommand(t, "cost-baseline", "create",
		"--description", "Mechanical seal kit", "--unit-price", "1250.50", "--currency", "EUR", "--unit", "pcs",
		"--part-guid", codingTestGUID, "--vendor-name", "Vendor ehf.", "--code-guid", codingTestGUID,
		"--observed-at", "2026-11-30T00:00:00Z")
	if err != nil {
		t.Fatalf("cost-baseline create: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/costbaseline" {
		t.Fatalf("request = %s %s, want POST /api/costbaseline", request.method, request.path)
	}
	want := map[string]any{
		"description": "Mechanical seal kit", "unitPrice": 1250.5, "currency": "EUR", "unit": "pcs",
		"partGuid": codingTestGUID, "vendorName": "Vendor ehf.", "codeGuid": codingTestGUID,
		"observedAt": "2026-11-30T00:00:00Z",
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	if _, sent := request.body["vendorGuid"]; sent {
		t.Errorf("vendorGuid = %#v, want it omitted", request.body["vendorGuid"])
	}
}

func TestCostBaselineCreateRequiresPriceCurrencyAndUnit(t *testing.T) {
	for _, args := range [][]string{
		{"create", "--description", "Seal", "--currency", "EUR", "--unit", "pcs"},
		{"create", "--description", "Seal", "--unit-price", "1", "--unit", "pcs"},
		{"create", "--description", "Seal", "--unit-price", "1", "--currency", "EUR"},
		{"create", "--description", "Seal", "--unit-price", "abc", "--currency", "EUR", "--unit", "pcs"},
	} {
		request, err := runCodingCommand(t, "cost-baseline", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s despite the invalid input", args, request.method, request.path)
		}
	}
}

func TestCostBaselineUpdateSendsTheGuidInThePath(t *testing.T) {
	request, err := runCodingCommand(t, "cost-baseline", "update", codingTestGUID,
		"--description", "Seal kit", "--unit-price", "1300", "--currency", "EUR", "--unit", "pcs")
	if err != nil {
		t.Fatalf("cost-baseline update: %v", err)
	}
	wantPath := "/api/costbaseline/" + codingTestGUID
	if request.method != http.MethodPut || request.path != wantPath {
		t.Fatalf("request = %s %s, want PUT %s", request.method, request.path, wantPath)
	}
	if request.body["unitPrice"] != 1300.0 {
		t.Errorf("unitPrice = %#v, want 1300", request.body["unitPrice"])
	}
	if _, leaked := request.body["observationGuid"]; leaked {
		t.Errorf("observationGuid leaked into the body: %#v", request.body)
	}
}

func TestCostBaselineArchiveAndRestoreUseTheirRoutes(t *testing.T) {
	for _, action := range []string{"archive", "restore"} {
		request, err := runCodingCommand(t, "cost-baseline", action, codingTestGUID)
		if err != nil {
			t.Fatalf("cost-baseline %s: %v", action, err)
		}
		wantPath := "/api/costbaseline/" + codingTestGUID + "/" + action
		if request.method != http.MethodPost || request.path != wantPath {
			t.Errorf("%s request = %s %s, want POST %s", action, request.method, request.path, wantPath)
		}
	}
}

func TestStockItemUsedOnCodesUsesTheItemRoute(t *testing.T) {
	request, err := runCodingCommand(t, "stock", "item-used-on-codes", codingTestGUID)
	if err != nil {
		t.Fatalf("item-used-on-codes: %v", err)
	}
	wantPath := "/api/stock/items/" + codingTestGUID + "/used-on-codes"
	if request.method != http.MethodGet || request.path != wantPath {
		t.Fatalf("request = %s %s, want GET %s", request.method, request.path, wantPath)
	}
}

func TestMaintenanceBookUsesTheCodeRoute(t *testing.T) {
	request, err := runCodingCommand(t, "asset-maintenance-plan", "book", codingTestGUID)
	if err != nil {
		t.Fatalf("book: %v", err)
	}
	wantPath := "/api/v1/maintenanceplans/by-code/" + codingTestGUID + "/book"
	if request.method != http.MethodGet || request.path != wantPath {
		t.Fatalf("request = %s %s, want GET %s", request.method, request.path, wantPath)
	}
}

func TestPhase3GuidArgsAreValidatedBeforeSending(t *testing.T) {
	for _, command := range []struct {
		domain string
		args   []string
	}{
		{"stock", []string{"item-used-on-codes"}},
		{"asset-maintenance-plan", []string{"book"}},
		{"cost-baseline", []string{"archive"}},
		{"cost-baseline", []string{"get"}},
		{"document-import", []string{"email-take-in", "--codes", codingTestGUID}},
	} {
		args := append([]string{command.args[0], "not-a-guid"}, command.args[1:]...)
		request, err := runCodingCommand(t, command.domain, args...)
		if err == nil {
			t.Fatalf("%s %v: expected a GUID validation error", command.domain, args)
		}
		if request != nil {
			t.Fatalf("%s %v: sent %s %s despite the invalid GUID", command.domain, args, request.method, request.path)
		}
	}
}
