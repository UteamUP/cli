package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func findStockDomain(t *testing.T) *Domain {
	t.Helper()
	for _, dom := range DefaultRegistry.Domains() {
		if dom.Name == "stock" {
			return dom
		}
	}
	t.Fatal("expected stock domain to be registered")
	return nil
}

func findStockAction(t *testing.T, name string) *Action {
	t.Helper()
	d := findStockDomain(t)
	for i := range d.Actions {
		if d.Actions[i].Name == name {
			return &d.Actions[i]
		}
	}
	t.Fatalf("expected `%s` action on stock domain", name)
	return nil
}

func TestStockDomainRegistered(t *testing.T) {
	d := findStockDomain(t)
	if len(d.Aliases) != 1 || d.Aliases[0] != "stocks" {
		t.Errorf("stock domain aliases = %+v, want [stocks]", d.Aliases)
	}
}

func TestStockAlertInboxRoutesAndAcknowledgementFilter(t *testing.T) {
	action := findStockAction(t, "tenant-alerts")
	path, consumed := buildRESTPath(findStockDomain(t), *action, map[string]any{"acknowledged": false})
	if path != "/api/stock/alerts" || len(consumed) != 0 {
		t.Fatalf("stock alert inbox route = %q, consumed = %v", path, consumed)
	}
	for _, flag := range action.Flags {
		if flag.Name == "acknowledged" {
			if flag.Type != "bool" || flag.Required || flag.Default != nil {
				t.Fatalf("acknowledged must be an optional explicit boolean: %+v", flag)
			}
			return
		}
	}
	t.Fatal("stock alert inbox must expose the acknowledgement-state filter")
}

func TestStockReservationExposesTheBodyRetryKey(t *testing.T) {
	action := findStockAction(t, "reserve")
	for _, flag := range action.Flags {
		if flag.Name != "idempotency-key" {
			continue
		}
		if flag.Type != "uuid" || flag.HeaderName != "" || flag.Required {
			t.Fatalf("reservation retry key must be an optional body GUID: %+v", flag)
		}
		if flag.BodyName != "" && flag.BodyName != "idempotencyKey" {
			t.Fatalf("reservation key body name = %q", flag.BodyName)
		}
		return
	}
	t.Fatal("stock reserve must expose the existing server retry-key contract")
}

func TestStockCrudActionsAreGuidFirstAndLocationScoped(t *testing.T) {
	expected := map[string]struct {
		method  string
		path    string
		hasGuid bool
	}{
		"list":   {path: "locations"},
		"get":    {path: "locations/{guid}", hasGuid: true},
		"create": {method: "POST", path: "locations"},
		"update": {method: "PUT", path: "locations/{guid}", hasGuid: true},
		"delete": {method: "DELETE", path: "locations/{guid}", hasGuid: true},
	}

	for name, want := range expected {
		action := findStockAction(t, name)
		if action.HTTPMethod != want.method || action.RESTPath != want.path {
			t.Errorf("stock %s route = %q %q, want %q %q", name, action.HTTPMethod, action.RESTPath, want.method, want.path)
		}
		if !want.hasGuid {
			if len(action.Args) != 0 {
				t.Errorf("stock %s expected no identifier argument, got %+v", name, action.Args)
			}
			continue
		}
		if len(action.Args) != 1 || action.Args[0].Name != "guid" || action.Args[0].Type != "uuid" || !action.Args[0].Required {
			t.Errorf("stock %s must expose one required GUID argument, got %+v", name, action.Args)
		}
	}
}

func findChemicalAction(t *testing.T, name string) *Action {
	t.Helper()
	for _, dom := range DefaultRegistry.Domains() {
		if dom.Name != "chemical" {
			continue
		}
		for i := range dom.Actions {
			if dom.Actions[i].Name == name {
				return &dom.Actions[i]
			}
		}
		t.Fatalf("expected `%s` action on chemical domain", name)
	}
	t.Fatal("expected chemical domain to be registered")
	return nil
}

// Chemical is GUID-first. crudActions() would give it the legacy integer `id` arg and route to the
// now-[Obsolete] /api/chemical/{id}. And because Chemical's GUID routes are prefixed `by-guid/`, each
// identified action MUST declare an explicit RESTPath — without it buildRESTPath falls back to
// /api/chemical/{guid}, a route Chemical does not expose (codes does, chemical doesn't).
func TestChemicalDomainIsGuidFirst(t *testing.T) {
	for _, name := range []string{"get", "update", "delete"} {
		action := findChemicalAction(t, name)

		if len(action.Args) != 1 || action.Args[0].Name != "externalGuid" {
			t.Errorf("chemical %s args = %+v, want a single externalGuid positional (GUIDs-in rule)", name, action.Args)
		}
		if action.Args[0].Type != "uuid" {
			t.Errorf("chemical %s arg type = %q, want string (a GUID, never an int id)", name, action.Args[0].Type)
		}
		if action.RESTPath != "by-guid/{externalGuid}" {
			t.Errorf("chemical %s RESTPath = %q, want %q (backend exposes by-guid/, not /{guid})", name, action.RESTPath, "by-guid/{externalGuid}")
		}
	}

	// list/create take no identifier, so they must not have picked up a positional arg.
	for _, name := range []string{"list", "create"} {
		if action := findChemicalAction(t, name); len(action.Args) != 0 {
			t.Errorf("chemical %s expected no positional args, got %+v", name, action.Args)
		}
	}
}

func TestStockSearchActionWired(t *testing.T) {
	action := findStockAction(t, "search")

	if action.ToolName != "UteamupStockSearchItems" {
		t.Errorf("search ToolName = %q, want %q", action.ToolName, "UteamupStockSearchItems")
	}
	if action.RESTPath != "items/search" {
		t.Errorf("search RESTPath = %q, want %q (the backend route is items/search)", action.RESTPath, "items/search")
	}
	if len(action.Args) != 0 {
		t.Errorf("search expected no positional args (q is an optional flag), got %+v", action.Args)
	}

	expectedFlags := map[string]string{
		"q":                 "string",
		"type":              "string",
		"stock-guid":        "string",
		"same-item-as-guid": "string",
		"stock-status":      "string",
		"sort-by":           "string",
		"sort-direction":    "string",
		"sheet":             "string",
		"page":              "int",
		"page-size":         "int",
	}
	gotFlags := make(map[string]string)
	for _, f := range action.Flags {
		gotFlags[f.Name] = f.Type
	}
	for name, ty := range expectedFlags {
		got, ok := gotFlags[name]
		if !ok {
			t.Errorf("search action missing expected flag %q", name)
			continue
		}
		if got != ty {
			t.Errorf("search action flag %q type = %q, want %q", name, got, ty)
		}
	}
}

func TestStockSearchLevelSortAndSheetFlagsAreAllowListed(t *testing.T) {
	domain := findStockDomain(t)
	action := findStockAction(t, "search")

	for name, want := range map[string]string{
		"stock-status":   "low,out,available,issuable,healthy,unavailable,quarantined,near,over,attention",
		"sort-by":        "name,sku,type,location,category,onhand,min,max,value,level,lastmovement",
		"sort-direction": "asc,desc",
		"sheet":          "all,attention,out,over",
	} {
		flag := actionFlagByName(t, action, name)
		if flag.Required || flag.Type != "string" || flag.Default != nil {
			t.Errorf("flag %q must be an optional string without a default, got %+v", name, *flag)
		}
		if got := strings.Join(flag.AllowedValues, ","); got != want {
			t.Errorf("flag %q AllowedValues = %q, want %q", name, got, want)
		}
	}

	command := buildActionCommand(domain, *action, nil, nil, nil, nil)
	if err := command.Flags().Set("sort-by", "price"); err != nil {
		t.Fatalf("set sort-by: %v", err)
	}
	if err := validateActionInput(command, nil, *action); err == nil || !strings.Contains(err.Error(), "--sort-by") {
		t.Fatalf("unknown sort column accepted: %v", err)
	}
	if err := command.Flags().Set("sort-by", "level"); err != nil {
		t.Fatalf("set sort-by: %v", err)
	}
	if err := validateActionInput(command, nil, *action); err != nil {
		t.Fatalf("level sort rejected: %v", err)
	}

	url, consumed := buildRESTPath(domain, *action, map[string]any{
		"stockStatus": "attention", "sortBy": "level", "sortDirection": "desc", "sheet": "attention",
	})
	if url != "/api/stock/items/search" || len(consumed) != 0 {
		t.Errorf("search URL = %q consumed=%v, want /api/stock/items/search with every flag left for the query", url, consumed)
	}
}

func TestStockActivityActionWired(t *testing.T) {
	action := findStockAction(t, "activity")

	if action.ToolName != "UteamupStockGetActivity" {
		t.Errorf("activity ToolName = %q, want %q", action.ToolName, "UteamupStockGetActivity")
	}
	if action.RESTPath != "activity" {
		t.Errorf("activity RESTPath = %q, want %q (the backend route is GET /api/stock/activity)", action.RESTPath, "activity")
	}
	if len(action.Args) != 0 {
		t.Errorf("activity expected no positional args (all filters are optional flags), got %+v", action.Args)
	}

	expectedFlags := map[string]string{
		"event-types": "stringSlice",
		"stock-guid":  "string",
		"item-guid":   "string",
		"from":        "string",
		"to":          "string",
		"search":      "string",
		"page":        "int",
		"page-size":   "int",
	}
	gotFlags := make(map[string]string)
	for _, f := range action.Flags {
		gotFlags[f.Name] = f.Type
	}
	for name, ty := range expectedFlags {
		got, ok := gotFlags[name]
		if !ok {
			t.Errorf("activity action missing expected flag %q", name)
			continue
		}
		if got != ty {
			t.Errorf("activity action flag %q type = %q, want %q", name, got, ty)
		}
	}
}

func TestStockRemoveMirrorsRetryKeyAndRequiresObservedVersion(t *testing.T) {
	action := findStockAction(t, "remove")
	if action.ToolName != "UteamupStockRemove" ||
		action.HTTPMethod != "POST" ||
		action.RESTPath != "transactions/remove" {
		t.Fatalf(
			"remove action = %s %s (%s), want POST transactions/remove through UteamupStockRemove",
			action.HTTPMethod,
			action.RESTPath,
			action.ToolName,
		)
	}

	flags := make(map[string]FlagDef, len(action.Flags))
	for _, flag := range action.Flags {
		flags[flag.Name] = flag
	}
	for _, name := range []string{
		"stock-guid",
		"stock-item-guid",
		"quantity",
		"reason",
		"expected-updated-at",
		"idempotency-key",
	} {
		if !flags[name].Required {
			t.Errorf("--%s must be required", name)
		}
	}

	idempotency := flags["idempotency-key"]
	if idempotency.HeaderName != "Idempotency-Key" ||
		!idempotency.MirrorHeaderInBody ||
		idempotency.BodyName != "idempotencyKey" {
		t.Errorf("idempotency flag = %+v, want identical header/body delivery", idempotency)
	}
}

func TestStockAlertsActionWired(t *testing.T) {
	action := findStockAction(t, "alerts")

	if action.ToolName != "UteamupStockListAlerts" {
		t.Errorf("alerts ToolName = %q, want %q", action.ToolName, "UteamupStockListAlerts")
	}
	if action.RESTPath != "locations/{stockGuid}/alerts" {
		t.Errorf("alerts RESTPath = %q, want %q", action.RESTPath, "locations/{stockGuid}/alerts")
	}

	// stockGuid arrives via a required flag whose camelCase body name feeds the
	// {stockGuid} path placeholder.
	var stockGUID *FlagDef
	for i := range action.Flags {
		if action.Flags[i].Name == "stock-guid" {
			stockGUID = &action.Flags[i]
			break
		}
	}
	if stockGUID == nil {
		t.Fatal("alerts action must expose a `stock-guid` flag")
	}
	if !stockGUID.Required {
		t.Error("stock-guid flag must be Required (it fills the path placeholder)")
	}
	if stockGUID.Type != "string" {
		t.Errorf("stock-guid flag type = %q, want string (Guids are strings)", stockGUID.Type)
	}
}

func TestStockAckAlertActionWired(t *testing.T) {
	action := findStockAction(t, "ack-alert")

	if action.ToolName != "UteamupStockAcknowledgeAlert" {
		t.Errorf("ack-alert ToolName = %q, want %q", action.ToolName, "UteamupStockAcknowledgeAlert")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("ack-alert HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "alerts/{alertGuid}/acknowledge" {
		t.Errorf("ack-alert RESTPath = %q, want %q", action.RESTPath, "alerts/{alertGuid}/acknowledge")
	}
	if len(action.Args) != 1 || action.Args[0].Name != "alertGuid" {
		t.Fatalf("ack-alert expected single positional arg 'alertGuid', got %+v", action.Args)
	}
	if action.Args[0].Type != "string" || !action.Args[0].Required {
		t.Errorf("alertGuid arg must be a Required string Guid, got %+v", action.Args[0])
	}
}

func TestStockApprovedReadCapabilityRoutes(t *testing.T) {
	tests := []struct {
		name     string
		tool     string
		path     string
		arg      string
		hasPages bool
	}{
		{"locations", "UteamupStockListLocations", "locations", "", true},
		{"location-items", "UteamupStockGetItemsByLocation", "locations/{stockGuid}/items", "stockGuid", true},
		{"item-transactions", "UteamupStockGetTransactions", "items/{stockItemGuid}/transactions", "stockItemGuid", false},
		{"workorder-stock", "UteamupStockGetWorkorderStock", "workorder/{workorderGuid}/stock-take-items", "workorderGuid", false},
		{"alert-summary", "UteamupStockGetTenantAlertSummary", "alerts/summary", "", false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			action := findStockAction(t, test.name)
			if action.ToolName != test.tool {
				t.Errorf("ToolName = %q, want %q", action.ToolName, test.tool)
			}
			if action.RESTPath != test.path {
				t.Errorf("RESTPath = %q, want %q", action.RESTPath, test.path)
			}
			if action.HTTPMethod != "" {
				t.Errorf("HTTPMethod = %q, want derived GET", action.HTTPMethod)
			}
			if test.arg == "" {
				if len(action.Args) != 0 {
					t.Errorf("expected no positional args, got %+v", action.Args)
				}
			} else if len(action.Args) != 1 ||
				action.Args[0].Name != test.arg ||
				action.Args[0].Type != "uuid" ||
				!action.Args[0].Required {
				t.Errorf("expected one required UUID arg %q, got %+v", test.arg, action.Args)
			}
			hasPage := false
			hasPageSize := false
			for _, flag := range action.Flags {
				hasPage = hasPage || flag.Name == "page"
				hasPageSize = hasPageSize || flag.Name == "page-size"
			}
			if hasPage != test.hasPages || hasPageSize != test.hasPages {
				t.Errorf("pagination flags page=%v page-size=%v, want %v", hasPage, hasPageSize, test.hasPages)
			}
		})
	}
}

func TestStockPurchaseOrderActionsWired(t *testing.T) {
	cases := []struct {
		name       string
		toolName   string
		httpMethod string
		restPath   string
		wantGUID   bool
	}{
		{"po-list", "UteamupStockListPurchaseOrders", "", "purchase-orders", false},
		{"po-get", "UteamupStockGetPurchaseOrder", "", "purchase-orders/{guid}", true},
		{"po-submit", "UteamupStockSubmitPurchaseOrder", "POST", "purchase-orders/{guid}/submit", true},
		{"po-approve", "UteamupStockApprovePurchaseOrder", "POST", "purchase-orders/{guid}/approve", true},
		{"po-calendar", "UteamupStockGetPurchaseOrderCalendar", "GET", "purchase-orders/{guid}/calendar.ics", true},
		{"po-cancel", "UteamupStockCancelPurchaseOrder", "POST", "purchase-orders/{guid}/cancel", true},
	}

	for _, tc := range cases {
		action := findStockAction(t, tc.name)
		if action.ToolName != tc.toolName {
			t.Errorf("%s ToolName = %q, want %q", tc.name, action.ToolName, tc.toolName)
		}
		if action.HTTPMethod != tc.httpMethod {
			t.Errorf("%s HTTPMethod = %q, want %q", tc.name, action.HTTPMethod, tc.httpMethod)
		}
		if action.RESTPath != tc.restPath {
			t.Errorf("%s RESTPath = %q, want %q", tc.name, action.RESTPath, tc.restPath)
		}
		if tc.wantGUID {
			if len(action.Args) != 1 || action.Args[0].Name != "guid" || !action.Args[0].Required || action.Args[0].Type != "string" {
				t.Errorf("%s expected single required string positional arg 'guid', got %+v", tc.name, action.Args)
			}
		}
	}
}

func TestStockPoListStatusFlag(t *testing.T) {
	action := findStockAction(t, "po-list")
	gotFlags := make(map[string]string)
	for _, f := range action.Flags {
		gotFlags[f.Name] = f.Type
	}
	for name, ty := range map[string]string{"status": "string", "page": "int", "page-size": "int"} {
		got, ok := gotFlags[name]
		if !ok {
			t.Errorf("po-list missing expected flag %q", name)
			continue
		}
		if got != ty {
			t.Errorf("po-list flag %q type = %q, want %q", name, got, ty)
		}
	}
}

func TestStockPoCancelReasonFlagAlwaysSendsBody(t *testing.T) {
	action := findStockAction(t, "po-cancel")
	var reason *FlagDef
	for i := range action.Flags {
		if action.Flags[i].Name == "reason" {
			reason = &action.Flags[i]
			break
		}
	}
	if reason == nil {
		t.Fatal("po-cancel must expose a `reason` flag")
	}
	// Default "" keeps a JSON body on the POST — the backend binds
	// [FromBody] CancelPurchaseOrderRequestModel and rejects an empty body.
	if reason.Default != "" {
		t.Errorf("reason Default = %v, want \"\" (always send a body)", reason.Default)
	}
}

func TestStockReorderPolicyActionsWired(t *testing.T) {
	get := findStockAction(t, "reorder-policy-get")
	if get.ToolName != "UteamupStockGetReorderPolicy" {
		t.Errorf("reorder-policy-get ToolName = %q, want %q", get.ToolName, "UteamupStockGetReorderPolicy")
	}
	if get.RESTPath != "reorder-policy" {
		t.Errorf("reorder-policy-get RESTPath = %q, want %q", get.RESTPath, "reorder-policy")
	}

	set := findStockAction(t, "reorder-policy-set")
	if set.ToolName != "UteamupStockUpdateReorderPolicy" {
		t.Errorf("reorder-policy-set ToolName = %q, want %q", set.ToolName, "UteamupStockUpdateReorderPolicy")
	}
	if set.HTTPMethod != "PUT" {
		t.Errorf("reorder-policy-set HTTPMethod = %q, want PUT", set.HTTPMethod)
	}
	if set.RESTPath != "reorder-policy" {
		t.Errorf("reorder-policy-set RESTPath = %q, want %q", set.RESTPath, "reorder-policy")
	}

	// Flag → backend DTO field mapping. BodyName carries the divergent names;
	// cron-schedule camelCases to cronSchedule without an override.
	wantBodyNames := map[string]string{
		"enabled":       "isEnabled",
		"auto-submit":   "autoSubmitEnabled",
		"auto-deduct":   "autoDeductOnWorkorderCompletionEnabled",
		"cron-schedule": "",
	}
	gotFlags := make(map[string]*FlagDef)
	for i := range set.Flags {
		gotFlags[set.Flags[i].Name] = &set.Flags[i]
	}
	for name, bodyName := range wantBodyNames {
		f, ok := gotFlags[name]
		if !ok {
			t.Errorf("reorder-policy-set missing expected flag %q", name)
			continue
		}
		if f.BodyName != bodyName {
			t.Errorf("reorder-policy-set flag %q BodyName = %q, want %q", name, f.BodyName, bodyName)
		}
		// Every flag carries a Default so the PUT always sends the full policy
		// payload (deterministic upsert; bools absent from JSON would read false
		// server-side anyway, but an explicit body is self-documenting).
		if f.Default == nil {
			t.Errorf("reorder-policy-set flag %q must declare a Default", name)
		}
	}
	if cron := gotFlags["cron-schedule"]; cron != nil && cron.Default != "0 3 * * *" {
		t.Errorf("cron-schedule Default = %v, want \"0 3 * * *\" (matches backend default)", cron.Default)
	}
}

func stockActionFlag(t *testing.T, actionName, flagName string) *FlagDef {
	t.Helper()
	action := findStockAction(t, actionName)
	for i := range action.Flags {
		if action.Flags[i].Name == flagName {
			return &action.Flags[i]
		}
	}
	t.Fatalf("%s action must expose a `%s` flag", actionName, flagName)
	return nil
}

func TestStockTransferActionWired(t *testing.T) {
	action := findStockAction(t, "transfer")

	if action.ToolName != "UteamupInventoryTransfer" {
		t.Errorf("transfer ToolName = %q, want %q", action.ToolName, "UteamupInventoryTransfer")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("transfer HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "transfers" {
		t.Errorf("transfer RESTPath = %q, want %q", action.RESTPath, "transfers")
	}

	// GUIDs only at the boundary: every identifier flag is a string Guid.
	for _, name := range []string{"stock-item-guid", "destination-stock-guid"} {
		f := stockActionFlag(t, "transfer", name)
		if !f.Required || f.Type != "uuid" {
			t.Errorf("transfer flag %q must be a Required string Guid, got %+v", name, f)
		}
	}
	if qty := stockActionFlag(t, "transfer", "quantity"); !qty.Required || qty.Type != "decimal" {
		t.Errorf("transfer quantity must be a Required exact decimal flag, got %+v", qty)
	}
	for _, name := range []string{"destination-bin-guid", "reason", "reference"} {
		if f := stockActionFlag(t, "transfer", name); f.Required {
			t.Errorf("transfer flag %q must be optional", name)
		}
	}
}

func TestStockTransfersListActionWired(t *testing.T) {
	action := findStockAction(t, "transfers")

	if action.ToolName != "UteamupStockListTransfers" {
		t.Errorf("transfers ToolName = %q, want %q", action.ToolName, "UteamupStockListTransfers")
	}
	if action.HTTPMethod != "" {
		t.Errorf("transfers HTTPMethod = %q, want \"\" (defaults to GET)", action.HTTPMethod)
	}
	if action.RESTPath != "transfers" {
		t.Errorf("transfers RESTPath = %q, want %q", action.RESTPath, "transfers")
	}

	gotFlags := make(map[string]string)
	for _, f := range action.Flags {
		gotFlags[f.Name] = f.Type
	}
	for name, ty := range map[string]string{"stock-guid": "string", "page": "int", "page-size": "int"} {
		got, ok := gotFlags[name]
		if !ok {
			t.Errorf("transfers missing expected flag %q", name)
			continue
		}
		if got != ty {
			t.Errorf("transfers flag %q type = %q, want %q", name, got, ty)
		}
	}
}

func TestStockPoReceiveActionWired(t *testing.T) {
	action := findStockAction(t, "po-receive")

	if action.ToolName != "UteamupStockReceivePurchaseOrder" {
		t.Errorf("po-receive ToolName = %q, want %q", action.ToolName, "UteamupStockReceivePurchaseOrder")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("po-receive HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "purchase-orders/{guid}/receive" {
		t.Errorf("po-receive RESTPath = %q, want %q", action.RESTPath, "purchase-orders/{guid}/receive")
	}
	if len(action.Args) != 1 || action.Args[0].Name != "guid" || !action.Args[0].Required || action.Args[0].Type != "string" {
		t.Fatalf("po-receive expected single required string positional arg 'guid', got %+v", action.Args)
	}

	file := stockActionFlag(t, "po-receive", "file")
	if !file.Required || !file.JSONFile || file.Short != "f" {
		t.Errorf("po-receive file flag must be Required JSONFile with -f short, got %+v", file)
	}
	if file.BodyName != "receivedItems" {
		t.Errorf("po-receive file BodyName = %q, want receivedItems (backend binds ReceivePurchaseOrderRequestModel.ReceivedItems)", file.BodyName)
	}
}

func TestStockReceiptAndInspectionRequireRetryStableKeys(t *testing.T) {
	for _, name := range []string{"po-receive", "quarantine-release", "quarantine-reject"} {
		flag := stockActionFlag(t, name, "idempotency-key")
		if !flag.Required || flag.Type != "string" || flag.BodyName != "idempotencyKey" {
			t.Errorf("%s must forward a required request GUID, got %+v", name, flag)
		}
	}
}

func TestStockBulkAdjustActionWired(t *testing.T) {
	action := findStockAction(t, "bulk-adjust")

	if action.ToolName != "UteamupStockBulkAdjust" {
		t.Errorf("bulk-adjust ToolName = %q, want %q", action.ToolName, "UteamupStockBulkAdjust")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("bulk-adjust HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "transactions/bulk" {
		t.Errorf("bulk-adjust RESTPath = %q, want %q", action.RESTPath, "transactions/bulk")
	}

	file := stockActionFlag(t, "bulk-adjust", "file")
	if !file.Required || !file.JSONFile || file.Short != "f" {
		t.Errorf("bulk-adjust file flag must be Required JSONFile with -f short, got %+v", file)
	}
	if file.BodyName != "operations" {
		t.Errorf("bulk-adjust file BodyName = %q, want operations (backend binds BulkStockTransactionsRequestModel.Operations)", file.BodyName)
	}
}

func TestStockExportImportActionsWired(t *testing.T) {
	export := findStockAction(t, "export")
	if export.ToolName != "UteamupStockExportItems" {
		t.Errorf("export ToolName = %q, want %q", export.ToolName, "UteamupStockExportItems")
	}
	if export.HTTPMethod != "" {
		t.Errorf("export HTTPMethod = %q, want \"\" (defaults to GET)", export.HTTPMethod)
	}
	if export.RESTPath != "items/export" {
		t.Errorf("export RESTPath = %q, want %q", export.RESTPath, "items/export")
	}

	imp := findStockAction(t, "import")
	if imp.ToolName != "UteamupStockImportItems" {
		t.Errorf("import ToolName = %q, want %q", imp.ToolName, "UteamupStockImportItems")
	}
	if imp.HTTPMethod != "POST" {
		t.Errorf("import HTTPMethod = %q, want POST", imp.HTTPMethod)
	}
	if imp.RESTPath != "items/import" {
		t.Errorf("import RESTPath = %q, want %q", imp.RESTPath, "items/import")
	}

	file := stockActionFlag(t, "import", "file")
	if !file.Required || !file.UploadFile || file.Short != "f" {
		t.Errorf("import file flag must be Required UploadFile with -f short, got %+v", file)
	}

	dryRun := stockActionFlag(t, "import", "dry-run")
	if dryRun.Type != "bool" || dryRun.Default != false {
		t.Errorf("import dry-run must be a bool flag defaulting to false, got %+v", dryRun)
	}
	// The backend binds [FromQuery] bool dryrun (lowercase) — BodyName carries
	// the divergent name onto the query string of the multipart POST.
	if dryRun.BodyName != "dryrun" {
		t.Errorf("import dry-run BodyName = %q, want dryrun", dryRun.BodyName)
	}
}

func TestStockBinsActionsWired(t *testing.T) {
	bins := findStockAction(t, "bins")
	if bins.ToolName != "UteamupStockListBins" {
		t.Errorf("bins ToolName = %q, want %q", bins.ToolName, "UteamupStockListBins")
	}
	if bins.RESTPath != "locations/{stockGuid}/bins" {
		t.Errorf("bins RESTPath = %q, want %q", bins.RESTPath, "locations/{stockGuid}/bins")
	}
	if sg := stockActionFlag(t, "bins", "stock-guid"); !sg.Required || sg.Type != "string" {
		t.Errorf("bins stock-guid flag must be a Required string Guid (fills the path placeholder), got %+v", sg)
	}

	create := findStockAction(t, "bins-create")
	if create.ToolName != "UteamupStockUpsertBin" {
		t.Errorf("bins-create ToolName = %q, want %q", create.ToolName, "UteamupStockUpsertBin")
	}
	if create.HTTPMethod != "POST" {
		t.Errorf("bins-create HTTPMethod = %q, want POST", create.HTTPMethod)
	}
	if create.RESTPath != "bins" {
		t.Errorf("bins-create RESTPath = %q, want %q", create.RESTPath, "bins")
	}
	for _, name := range []string{"stock-guid", "code"} {
		if f := stockActionFlag(t, "bins-create", name); !f.Required || f.Type != "string" {
			t.Errorf("bins-create flag %q must be a Required string, got %+v", name, f)
		}
	}
	if bt := stockActionFlag(t, "bins-create", "bin-type"); bt.Default != "Bin" {
		t.Errorf("bins-create bin-type Default = %v, want \"Bin\" (matches backend default)", bt.Default)
	}
	for _, name := range []string{"name", "parent-bin-guid"} {
		if f := stockActionFlag(t, "bins-create", name); f.Required {
			t.Errorf("bins-create flag %q must be optional", name)
		}
	}
}

func TestStockUnitsActionWired(t *testing.T) {
	action := findStockAction(t, "units")

	if action.ToolName != "UteamupStockListUnits" {
		t.Errorf("units ToolName = %q, want %q", action.ToolName, "UteamupStockListUnits")
	}
	if action.HTTPMethod != "" {
		t.Errorf("units HTTPMethod = %q, want \"\" (defaults to GET)", action.HTTPMethod)
	}
	if action.RESTPath != "items/{itemGuid}/units" {
		t.Errorf("units RESTPath = %q, want %q", action.RESTPath, "items/{itemGuid}/units")
	}

	// itemGuid fills the path placeholder via the required camelCased flag.
	if ig := stockActionFlag(t, "units", "item-guid"); !ig.Required || ig.Type != "string" {
		t.Errorf("units item-guid flag must be a Required string Guid, got %+v", ig)
	}

	gotFlags := make(map[string]string)
	for _, f := range action.Flags {
		gotFlags[f.Name] = f.Type
	}
	for name, ty := range map[string]string{"status": "string", "serial": "string", "page": "int", "page-size": "int"} {
		got, ok := gotFlags[name]
		if !ok {
			t.Errorf("units missing expected flag %q", name)
			continue
		}
		if got != ty {
			t.Errorf("units flag %q type = %q, want %q", name, got, ty)
		}
	}
}

func TestStockUnitsLookupActionWired(t *testing.T) {
	action := findStockAction(t, "units-lookup")

	if action.ToolName != "UteamupStockLookupUnit" {
		t.Errorf("units-lookup ToolName = %q, want %q", action.ToolName, "UteamupStockLookupUnit")
	}
	if action.HTTPMethod != "" {
		t.Errorf("units-lookup HTTPMethod = %q, want \"\" (defaults to GET)", action.HTTPMethod)
	}
	if action.RESTPath != "units/lookup/{serial}" {
		t.Errorf("units-lookup RESTPath = %q, want %q", action.RESTPath, "units/lookup/{serial}")
	}
	if len(action.Args) != 1 || action.Args[0].Name != "serial" || !action.Args[0].Required || action.Args[0].Type != "string" {
		t.Errorf("units-lookup expected single required string positional arg 'serial', got %+v", action.Args)
	}
}

func TestStockUnitTransitionActionWired(t *testing.T) {
	action := findStockAction(t, "unit-transition")

	if action.ToolName != "UteamupStockTransitionUnit" {
		t.Errorf("unit-transition ToolName = %q, want %q", action.ToolName, "UteamupStockTransitionUnit")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("unit-transition HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "units/{unitGuid}/transition" {
		t.Errorf("unit-transition RESTPath = %q, want %q", action.RESTPath, "units/{unitGuid}/transition")
	}
	if len(action.Args) != 1 || action.Args[0].Name != "unitGuid" || !action.Args[0].Required || action.Args[0].Type != "string" {
		t.Fatalf("unit-transition expected single required string positional arg 'unitGuid', got %+v", action.Args)
	}

	if ts := stockActionFlag(t, "unit-transition", "target-status"); !ts.Required || ts.Type != "string" {
		t.Errorf("unit-transition target-status must be a Required string flag, got %+v", ts)
	}
	for _, name := range []string{"asset-guid", "workorder-guid", "reason"} {
		if f := stockActionFlag(t, "unit-transition", name); f.Required || f.Type != "string" {
			t.Errorf("unit-transition flag %q must be an optional string, got %+v", name, f)
		}
	}
}

func TestStockReserveActionWired(t *testing.T) {
	action := findStockAction(t, "reserve")

	if action.ToolName != "UteamupStockCreateReservation" {
		t.Errorf("reserve ToolName = %q, want %q", action.ToolName, "UteamupStockCreateReservation")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("reserve HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "reservations" {
		t.Errorf("reserve RESTPath = %q, want %q", action.RESTPath, "reservations")
	}

	if sig := stockActionFlag(t, "reserve", "stock-item-guid"); !sig.Required || sig.Type != "string" {
		t.Errorf("reserve stock-item-guid must be a Required string Guid, got %+v", sig)
	}
	if qty := stockActionFlag(t, "reserve", "quantity"); !qty.Required || qty.Type != "float" {
		t.Errorf("reserve quantity must be a Required float flag, got %+v", qty)
	}
	for _, name := range []string{"workorder-guid", "project-guid", "unit-guid", "reserved-until"} {
		if f := stockActionFlag(t, "reserve", name); f.Required || f.Type != "string" {
			t.Errorf("reserve flag %q must be an optional string, got %+v", name, f)
		}
	}
}

func TestStockReleaseActionWired(t *testing.T) {
	action := findStockAction(t, "release")

	if action.ToolName != "UteamupStockReleaseReservation" {
		t.Errorf("release ToolName = %q, want %q", action.ToolName, "UteamupStockReleaseReservation")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("release HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "reservations/{reservationGuid}/release" {
		t.Errorf("release RESTPath = %q, want %q", action.RESTPath, "reservations/{reservationGuid}/release")
	}
	if len(action.Args) != 1 || action.Args[0].Name != "reservationGuid" || !action.Args[0].Required || action.Args[0].Type != "string" {
		t.Errorf("release expected single required string positional arg 'reservationGuid', got %+v", action.Args)
	}
}

func TestStockAtpActionWired(t *testing.T) {
	action := findStockAction(t, "atp")

	if action.ToolName != "UteamupStockGetAtp" {
		t.Errorf("atp ToolName = %q, want %q", action.ToolName, "UteamupStockGetAtp")
	}
	if action.HTTPMethod != "" {
		t.Errorf("atp HTTPMethod = %q, want \"\" (defaults to GET)", action.HTTPMethod)
	}
	if action.RESTPath != "items/{itemGuid}/atp" {
		t.Errorf("atp RESTPath = %q, want %q", action.RESTPath, "items/{itemGuid}/atp")
	}
	if len(action.Args) != 1 || action.Args[0].Name != "itemGuid" || !action.Args[0].Required || action.Args[0].Type != "string" {
		t.Errorf("atp expected single required string positional arg 'itemGuid', got %+v", action.Args)
	}
}

func TestStockDuplicateActionWired(t *testing.T) {
	action := findStockAction(t, "duplicate")

	if action.ToolName != "UteamupStockItemDuplicate" {
		t.Errorf("duplicate ToolName = %q, want %q", action.ToolName, "UteamupStockItemDuplicate")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("duplicate HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "items/{itemGuid}/duplicate" {
		t.Errorf("duplicate RESTPath = %q, want %q", action.RESTPath, "items/{itemGuid}/duplicate")
	}

	// Single Guid (string) positional arg feeding the {itemGuid} path placeholder.
	if len(action.Args) != 1 || action.Args[0].Name != "itemGuid" || !action.Args[0].Required || action.Args[0].Type != "string" {
		t.Errorf("duplicate expected single required string positional arg 'itemGuid', got %+v", action.Args)
	}

	// target-stock-guid is a required Guid string → body targetStockGuid.
	target := stockActionFlag(t, "duplicate", "target-stock-guid")
	if !target.Required || target.Type != "string" {
		t.Errorf("target-stock-guid must be a Required string Guid, got %+v", target)
	}
	if target.BodyName != "targetStockGuid" {
		t.Errorf("target-stock-guid BodyName = %q, want targetStockGuid", target.BodyName)
	}

	// name is an optional string → body name.
	name := stockActionFlag(t, "duplicate", "name")
	if name.Required {
		t.Error("name flag must be optional")
	}
	if name.Type != "string" || name.BodyName != "name" {
		t.Errorf("name flag = %+v, want optional string → body name", name)
	}
}

func TestReadJSONFileFlagParsesArray(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ops.json")
	if err := os.WriteFile(path, []byte(`[{"stockItemGuid":"11111111-1111-1111-1111-111111111111","action":"Add","quantity":3}]`), 0o600); err != nil {
		t.Fatal(err)
	}

	parsed, err := readJSONFileFlag(path)
	if err != nil {
		t.Fatalf("readJSONFileFlag returned error: %v", err)
	}
	arr, ok := parsed.([]any)
	if !ok {
		t.Fatalf("parsed value type = %T, want []any", parsed)
	}
	if len(arr) != 1 {
		t.Fatalf("parsed array length = %d, want 1", len(arr))
	}
	op, ok := arr[0].(map[string]any)
	if !ok {
		t.Fatalf("element type = %T, want map[string]any", arr[0])
	}
	if op["action"] != "Add" || op["quantity"] != json.Number("3") {
		t.Errorf("parsed element = %+v, want action=Add quantity=3", op)
	}
}

func TestReadJSONFileFlagRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.json")
	if err := os.WriteFile(path, []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := readJSONFileFlag(path); err == nil {
		t.Error("expected error for invalid JSON content, got nil")
	}
}

func TestReadJSONFileFlagMissingFile(t *testing.T) {
	if _, err := readJSONFileFlag(filepath.Join(t.TempDir(), "absent.json")); err == nil {
		t.Error("expected error for missing file, got nil")
	}
}

func TestStockReservationsListActionWired(t *testing.T) {
	action := findStockAction(t, "reservations")

	if action.ToolName != "UteamupStockListReservations" {
		t.Errorf("reservations ToolName = %q, want %q", action.ToolName, "UteamupStockListReservations")
	}
	if action.RESTPath != "reservations" {
		t.Errorf("reservations RESTPath = %q, want %q", action.RESTPath, "reservations")
	}

	want := map[string]bool{"item-guid": false, "workorder-guid": false, "project-guid": false}
	for _, f := range action.Flags {
		if _, ok := want[f.Name]; ok {
			want[f.Name] = true
			if f.Required {
				t.Errorf("reservations flag %q should be optional", f.Name)
			}
		}
	}
	for name, seen := range want {
		if !seen {
			t.Errorf("reservations missing flag %q", name)
		}
	}
}

func TestStockQuarantineReleaseActionWired(t *testing.T) {
	action := findStockAction(t, "quarantine-release")

	if action.ToolName != "UteamupStockReleaseQuarantine" {
		t.Errorf("quarantine-release ToolName = %q, want %q", action.ToolName, "UteamupStockReleaseQuarantine")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("quarantine-release HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "items/{itemGuid}/quarantine/release" {
		t.Errorf("quarantine-release RESTPath = %q, want %q", action.RESTPath, "items/{itemGuid}/quarantine/release")
	}
	if len(action.Args) != 1 || action.Args[0].Name != "itemGuid" || !action.Args[0].Required || action.Args[0].Type != "string" {
		t.Fatalf("quarantine-release expected single required string positional arg 'itemGuid', got %+v", action.Args)
	}

	if q := stockActionFlag(t, "quarantine-release", "quantity"); !q.Required || q.Type != "float" {
		t.Errorf("quarantine-release quantity must be a Required float flag, got %+v", q)
	}
	if rg := stockActionFlag(t, "quarantine-release", "reason-guid"); rg.Required || rg.Type != "string" {
		t.Errorf("quarantine-release reason-guid must be an optional string flag, got %+v", rg)
	}
	if n := stockActionFlag(t, "quarantine-release", "notes"); n.Required || n.Type != "string" {
		t.Errorf("quarantine-release notes must be an optional string flag, got %+v", n)
	}
	if ug := stockActionFlag(t, "quarantine-release", "unit-guids"); ug.Required || ug.Type != "stringSlice" {
		t.Errorf("quarantine-release unit-guids must be an optional stringSlice flag, got %+v", ug)
	}
}

func TestStockQuarantineRejectActionWired(t *testing.T) {
	action := findStockAction(t, "quarantine-reject")

	if action.ToolName != "UteamupStockRejectQuarantine" {
		t.Errorf("quarantine-reject ToolName = %q, want %q", action.ToolName, "UteamupStockRejectQuarantine")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("quarantine-reject HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "items/{itemGuid}/quarantine/reject" {
		t.Errorf("quarantine-reject RESTPath = %q, want %q", action.RESTPath, "items/{itemGuid}/quarantine/reject")
	}

	if rg := stockActionFlag(t, "quarantine-reject", "reason-guid"); !rg.Required || rg.Type != "string" {
		t.Errorf("quarantine-reject reason-guid must be a Required string flag, got %+v", rg)
	}
	if q := stockActionFlag(t, "quarantine-reject", "quantity"); !q.Required || q.Type != "float" {
		t.Errorf("quarantine-reject quantity must be a Required float flag, got %+v", q)
	}
}

func TestStockAdjustmentReasonsActionWired(t *testing.T) {
	action := findStockAction(t, "reasons")

	if action.ToolName != "UteamupStockListAdjustmentReasons" {
		t.Errorf("reasons ToolName = %q, want %q", action.ToolName, "UteamupStockListAdjustmentReasons")
	}
	if action.HTTPMethod != "" {
		t.Errorf("reasons HTTPMethod = %q, want empty (GET default)", action.HTTPMethod)
	}
	if action.RESTPath != "adjustment-reasons" {
		t.Errorf("reasons RESTPath = %q, want %q", action.RESTPath, "adjustment-reasons")
	}
}

func TestStockApprovalsListActionWired(t *testing.T) {
	action := findStockAction(t, "approvals")

	if action.ToolName != "UteamupStockListApprovals" {
		t.Errorf("approvals ToolName = %q, want %q", action.ToolName, "UteamupStockListApprovals")
	}
	if action.RESTPath != "approvals" {
		t.Errorf("approvals RESTPath = %q, want %q", action.RESTPath, "approvals")
	}
	for _, name := range []string{"page", "page-size"} {
		if f := stockActionFlag(t, "approvals", name); f.Type != "int" {
			t.Errorf("approvals flag %q must be an int pagination flag, got %+v", name, f)
		}
	}
}

func TestStockApproveTransactionActionWired(t *testing.T) {
	action := findStockAction(t, "approve")

	if action.ToolName != "UteamupStockApproveTransaction" {
		t.Errorf("approve ToolName = %q, want %q", action.ToolName, "UteamupStockApproveTransaction")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("approve HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "approvals/{transactionGuid}/approve" {
		t.Errorf("approve RESTPath = %q, want %q", action.RESTPath, "approvals/{transactionGuid}/approve")
	}
	if len(action.Args) != 1 || action.Args[0].Name != "transactionGuid" || !action.Args[0].Required {
		t.Fatalf("approve expected single required positional arg 'transactionGuid', got %+v", action.Args)
	}
}

func TestStockRejectApprovalActionWired(t *testing.T) {
	action := findStockAction(t, "reject-approval")

	if action.ToolName != "UteamupStockRejectTransaction" {
		t.Errorf("reject-approval ToolName = %q, want %q", action.ToolName, "UteamupStockRejectTransaction")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("reject-approval HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "approvals/{transactionGuid}/reject" {
		t.Errorf("reject-approval RESTPath = %q, want %q", action.RESTPath, "approvals/{transactionGuid}/reject")
	}
	// Default "" keeps the JSON body present so [FromBody] binding succeeds.
	if n := stockActionFlag(t, "reject-approval", "notes"); n.Default != "" || n.Type != "string" {
		t.Errorf("reject-approval notes must be a string flag with empty-string default, got %+v", n)
	}
}

func TestStockSettingsActionsWired(t *testing.T) {
	get := findStockAction(t, "settings")
	if get.ToolName != "UteamupStockGetSettings" || get.RESTPath != "settings" || get.HTTPMethod != "" {
		t.Errorf("settings action miswired: %+v", get)
	}

	update := findStockAction(t, "settings-update")
	if update.ToolName != "UteamupStockUpdateSettings" {
		t.Errorf("settings-update ToolName = %q, want %q", update.ToolName, "UteamupStockUpdateSettings")
	}
	if update.HTTPMethod != "PUT" || update.RESTPath != "settings/changes" {
		t.Fatal("a partial update must not reach an older full-replacement endpoint")
	}
	for _, flag := range update.Flags {
		if flag.Default != nil {
			t.Errorf("%q sends a default for an omitted field", flag.Name)
		}
	}
	for name, want := range map[string]string{
		"abc-class-a-days":                   "abcClassACountDays",
		"abc-class-b-days":                   "abcClassBCountDays",
		"abc-class-c-days":                   "abcClassCCountDays",
		"approval-threshold":                 "approvalThresholdQuantity",
		"restrict-ungranted-location-access": "restrictUngrantedLocationAccess",
	} {
		if flag := stockActionFlag(t, "settings-update", name); flag.BodyName != want {
			t.Errorf("%q must map to %q", name, want)
		}
	}
	if stockActionFlag(t, "settings-update", "approval-threshold").Type != "decimal" {
		t.Fatal("preserve exact quantities")
	}
}

func TestStockSettingsChangesOnlyIncludeExplicitFlags(t *testing.T) {
	for _, tc := range []struct {
		flag, key string
		want      any
	}{
		{"--expiry-warning-days=0", "expiryWarningDays", float64(0)},
		{"--abc-class-b-days=15", "abcClassBCountDays", float64(15)},
		{"--approval-threshold=0.000001", "approvalThresholdQuantity", float64(0.000001)},
		{"--restrict-ungranted-location-access=false", "restrictUngrantedLocationAccess", false},
		{"--restrict-ungranted-location-access=true", "restrictUngrantedLocationAccess", true},
	} {
		req, err := runRegisteredDomainCommand(t, "stock", "settings-update", tc.flag)
		if err != nil {
			t.Fatal(err)
		}
		if len(req) != 1 || req[0].method != "PUT" || !strings.HasSuffix(req[0].path, "/settings/changes") || len(req[0].body) != 1 || req[0].body[tc.key] != tc.want {
			t.Fatalf("%s must change only %s", tc.flag, tc.key)
		}
	}
}

func TestStockProtectionNeedsFreshPersonalConfirmation(t *testing.T) {
	file := filepath.Join(t.TempDir(), "grant")
	if err := os.WriteFile(file, []byte("single-use-example"), 0600); err != nil {
		t.Fatal(err)
	}
	reason := filepath.Join(t.TempDir(), "reason")
	if err := os.WriteFile(reason, []byte("Stock count"), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"settings-protection", "--settings-guid", "22222222-2222-4222-8222-222222222222", "--reason-file", reason, "--expected-threshold=10", "--disable-threshold"}
	for _, extra := range [][]string{{}, {"--step-up-file", file}, {"--step-up-file", file, "--confirm=false"}, {"--confirm", "--step-up=value"}} {
		if req, err := runRegisteredDomainCommand(t, "stock", append(args, extra...)...); err == nil || len(req) != 0 {
			t.Fatal("incomplete confirmation sent")
		}
	}
	// Without a value the CLI sends no proof. The server refuses and the client asks the person.
	req, err := runRegisteredDomainCommand(t, "stock", append(args, "--confirm")...)
	if err != nil || len(req) != 1 || req[0].header.Get("X-Credential-Step-Up") != "" {
		t.Fatalf("missing proof must be left to the server: %v", err)
	}
	req, err = runRegisteredDomainCommand(t, "stock", append(args, "--step-up-file", file, "--confirm")...)
	if err != nil {
		t.Fatal(err)
	}
	if len(req) != 1 || req[0].method != "POST" || !strings.HasSuffix(req[0].path, "/settings/protection") ||
		req[0].body["confirmed"] != true || req[0].body["disableThreshold"] != true || req[0].body["stepUp"] != nil || req[0].header.Get("X-Credential-Step-Up") != "single-use-example" || len(req[0].query) != 0 {
		t.Fatal("invalid protection request")
	}
	logged, headers := redactSensitiveActionValues(*findStockAction(t, "settings-protection"), req[0].body, map[string]string{"X-Credential-Step-Up": "single-use-example"})
	if logged["reason"] != "[REDACTED]" || headers["X-Credential-Step-Up"] != "[REDACTED]" {
		t.Fatal("sensitive confirmation material not redacted")
	}
}

func TestStockGrantActionsWired(t *testing.T) {
	list := findStockAction(t, "grants")
	if list.ToolName != "UteamupStockListGrants" || list.RESTPath != "grants" || list.HTTPMethod != "" {
		t.Errorf("grants action miswired: %+v", list)
	}

	upsert := findStockAction(t, "grant-upsert")
	if upsert.ToolName != "UteamupStockUpsertGrant" || upsert.HTTPMethod != "POST" || upsert.RESTPath != "grants" {
		t.Errorf("grant-upsert miswired: %+v", upsert)
	}
	if f := stockActionFlag(t, "grant-upsert", "user-id"); !f.Required || f.Type != "string" {
		t.Errorf("grant-upsert user-id must be a Required string flag, got %+v", f)
	}
	if f := stockActionFlag(t, "grant-upsert", "stock-guid"); !f.Required || f.Type != "string" {
		t.Errorf("grant-upsert stock-guid must be a Required string flag, got %+v", f)
	}
	if f := stockActionFlag(t, "grant-upsert", "can-view"); f.Type != "bool" || f.Default != true {
		t.Errorf("grant-upsert can-view must be a bool flag defaulting to true, got %+v", f)
	}
	if f := stockActionFlag(t, "grant-upsert", "can-mutate"); f.Type != "bool" || f.Default != false {
		t.Errorf("grant-upsert can-mutate must be a bool flag defaulting to false, got %+v", f)
	}

	del := findStockAction(t, "grant-delete")
	if del.ToolName != "UteamupStockDeleteGrant" || del.HTTPMethod != "DELETE" || del.RESTPath != "grants/{grantGuid}" {
		t.Errorf("grant-delete miswired: %+v", del)
	}
	if len(del.Args) != 1 || del.Args[0].Name != "grantGuid" || !del.Args[0].Required {
		t.Fatalf("grant-delete expected single required positional arg 'grantGuid', got %+v", del.Args)
	}
}

func TestStockDueCountsActionWired(t *testing.T) {
	action := findStockAction(t, "due-counts")

	if action.ToolName != "UteamupStockDueCounts" {
		t.Errorf("due-counts ToolName = %q, want %q", action.ToolName, "UteamupStockDueCounts")
	}
	if action.RESTPath != "counts/due" || action.HTTPMethod != "" {
		t.Errorf("due-counts must be GET counts/due, got %s %s", action.HTTPMethod, action.RESTPath)
	}
	for _, name := range []string{"page", "page-size"} {
		if f := stockActionFlag(t, "due-counts", name); f.Type != "int" {
			t.Errorf("due-counts flag %q must be an int pagination flag, got %+v", name, f)
		}
	}
}

func TestStockTakesActionListsEveryLocationInOneCall(t *testing.T) {
	action := findStockAction(t, "takes")

	if action.ToolName != "UteamupStockListTakes" {
		t.Errorf("takes ToolName = %q, want %q", action.ToolName, "UteamupStockListTakes")
	}
	if action.RESTPath != "takes" || action.HTTPMethod != "" {
		t.Errorf("takes must be GET takes (not POST, which creates a take), got %s %s", action.HTTPMethod, action.RESTPath)
	}
	if len(action.Args) != 0 {
		t.Errorf("takes is tenant-wide and takes no location argument, got %+v", action.Args)
	}
	for _, name := range []string{"page", "page-size"} {
		if f := stockActionFlag(t, "takes", name); f.Type != "int" {
			t.Errorf("takes flag %q must be an int pagination flag, got %+v", name, f)
		}
	}
}

func TestStockTakeVarianceActionWired(t *testing.T) {
	action := findStockAction(t, "variance")

	if action.ToolName != "UteamupStockTakeVariance" {
		t.Errorf("variance ToolName = %q, want %q", action.ToolName, "UteamupStockTakeVariance")
	}
	if action.RESTPath != "takes/{takeGuid}/variance" || action.HTTPMethod != "" {
		t.Errorf("variance must be GET takes/{takeGuid}/variance, got %s %s", action.HTTPMethod, action.RESTPath)
	}
	if len(action.Args) != 1 || action.Args[0].Name != "takeGuid" || !action.Args[0].Required {
		t.Fatalf("variance expected single required positional arg 'takeGuid', got %+v", action.Args)
	}
}

func TestStockReportActionsWired(t *testing.T) {
	aging := findStockAction(t, "report-aging")
	if aging.ToolName != "UteamupStockReportAging" || aging.RESTPath != "reports/aging" || aging.HTTPMethod != "" {
		t.Errorf("report-aging miswired: %+v", aging)
	}

	turnover := findStockAction(t, "report-turnover")
	if turnover.ToolName != "UteamupStockReportTurnover" || turnover.RESTPath != "reports/turnover" {
		t.Errorf("report-turnover miswired: %+v", turnover)
	}
	if f := stockActionFlag(t, "report-turnover", "period-days"); f.Type != "int" || f.Default != 365 {
		t.Errorf("report-turnover period-days must be an int flag defaulting to 365, got %+v", f)
	}

	dead := findStockAction(t, "report-dead-stock")
	if dead.ToolName != "UteamupStockReportDeadStock" || dead.RESTPath != "reports/dead-stock" {
		t.Errorf("report-dead-stock miswired: %+v", dead)
	}
	if f := stockActionFlag(t, "report-dead-stock", "since-days"); f.Type != "int" || f.Default != 180 {
		t.Errorf("report-dead-stock since-days must be an int flag defaulting to 180, got %+v", f)
	}
	for _, actionName := range []string{"report-aging", "report-turnover", "report-dead-stock"} {
		for _, name := range []string{"page", "page-size"} {
			if f := stockActionFlag(t, actionName, name); f.Type != "int" {
				t.Errorf("%s flag %q must be an int pagination flag, got %+v", actionName, name, f)
			}
		}
	}
}

func TestStockForecastActionsWired(t *testing.T) {
	forecast := findStockAction(t, "forecast")
	if forecast.ToolName != "UteamupStockGetForecast" || forecast.RESTPath != "items/{itemGuid}/forecast" || forecast.HTTPMethod != "" {
		t.Errorf("forecast must be GET items/{itemGuid}/forecast, got %+v", forecast)
	}
	if len(forecast.Args) != 1 || forecast.Args[0].Name != "itemGuid" || !forecast.Args[0].Required || forecast.Args[0].Type != "string" {
		t.Fatalf("forecast expected single required string positional arg 'itemGuid', got %+v", forecast.Args)
	}

	report := findStockAction(t, "forecast-report")
	if report.ToolName != "UteamupStockReportForecast" || report.RESTPath != "reports/forecast" || report.HTTPMethod != "" {
		t.Errorf("forecast-report must be GET reports/forecast, got %+v", report)
	}
	for _, name := range []string{"page", "page-size"} {
		if f := stockActionFlag(t, "forecast-report", name); f.Type != "int" {
			t.Errorf("forecast-report flag %q must be an int pagination flag, got %+v", name, f)
		}
	}

	apply := findStockAction(t, "forecast-apply")
	if apply.ToolName != "UteamupStockApplyForecast" || apply.HTTPMethod != "POST" || apply.RESTPath != "items/{itemGuid}/forecast/apply" {
		t.Errorf("forecast-apply must be POST items/{itemGuid}/forecast/apply, got %+v", apply)
	}
	if len(apply.Args) != 1 || apply.Args[0].Name != "itemGuid" || !apply.Args[0].Required {
		t.Fatalf("forecast-apply expected single required positional arg 'itemGuid', got %+v", apply.Args)
	}
	if f := stockActionFlag(t, "forecast-apply", "fields"); !f.Required || f.Type != "stringSlice" {
		t.Errorf("forecast-apply fields flag must be a required stringSlice (backend binds ApplyForecastSuggestionRequestModel.Fields), got %+v", f)
	}
}

func TestStockPoFromReceiptActionWired(t *testing.T) {
	action := findStockAction(t, "po-from-receipt")

	if action.ToolName != "UteamupStockCreatePoFromReceipt" {
		t.Errorf("po-from-receipt ToolName = %q, want %q", action.ToolName, "UteamupStockCreatePoFromReceipt")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("po-from-receipt HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "purchase-orders/from-receipt" {
		t.Errorf("po-from-receipt RESTPath = %q, want %q", action.RESTPath, "purchase-orders/from-receipt")
	}
	if len(action.Args) != 0 {
		t.Errorf("po-from-receipt should take no positional args, got %+v", action.Args)
	}

	file := stockActionFlag(t, "po-from-receipt", "file")
	if !file.Required || !file.JSONFile || file.Short != "f" {
		t.Errorf("po-from-receipt file flag must be Required JSONFile with -f short, got %+v", file)
	}
	if file.BodyName != "lines" {
		t.Errorf("po-from-receipt file BodyName = %q, want lines (backend binds CreatePurchaseOrderFromReceiptRequestModel.Lines)", file.BodyName)
	}
	if !strings.Contains(file.Description, "unitOfMeasure") {
		t.Error("receipt line file documentation must require the reviewed purchase unit")
	}

	for _, name := range []string{"vendor-guid", "currency-guid"} {
		if f := stockActionFlag(t, "po-from-receipt", name); f.Required || f.Type != "string" {
			t.Errorf("po-from-receipt flag %q must be an optional string, got %+v", name, f)
		}
	}
}

func TestStockCountFromPhotoActionWired(t *testing.T) {
	action := findStockAction(t, "count-from-photo")

	if action.ToolName != "UteamupStockCountFromPhoto" {
		t.Errorf("count-from-photo ToolName = %q, want %q", action.ToolName, "UteamupStockCountFromPhoto")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("count-from-photo HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "count-from-photo" {
		t.Errorf("count-from-photo RESTPath = %q, want %q (the backend route is POST api/stock/count-from-photo)", action.RESTPath, "count-from-photo")
	}
	if len(action.Args) != 0 {
		t.Errorf("count-from-photo should take no positional args, got %+v", action.Args)
	}

	// The photo is sent as a multipart IFormFile (matches the backend's [FromForm] IFormFile file).
	file := stockActionFlag(t, "count-from-photo", "file")
	if !file.Required || !file.UploadFile || file.Short != "f" {
		t.Errorf("count-from-photo file flag must be Required UploadFile with -f short, got %+v", file)
	}

	// GUIDs at the boundary: the optional stock item is a string Guid, never an int id.
	if sig := stockActionFlag(t, "count-from-photo", "stock-item-guid"); sig.Required || sig.Type != "string" {
		t.Errorf("count-from-photo stock-item-guid must be an optional string Guid, got %+v", sig)
	}
	if c := stockActionFlag(t, "count-from-photo", "context"); c.Required || c.Type != "string" {
		t.Errorf("count-from-photo context must be an optional string flag, got %+v", c)
	}
}

func TestStockOpsBatchActionWired(t *testing.T) {
	action := findStockAction(t, "ops-batch")

	if action.ToolName != "UteamupStockOpsBatch" {
		t.Errorf("ops-batch ToolName = %q, want %q", action.ToolName, "UteamupStockOpsBatch")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("ops-batch HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "ops/batch" {
		t.Errorf("ops-batch RESTPath = %q, want %q (the backend route is POST api/stock/ops/batch)", action.RESTPath, "ops/batch")
	}
	if len(action.Args) != 0 {
		t.Errorf("ops-batch should take no positional args, got %+v", action.Args)
	}

	file := stockActionFlag(t, "ops-batch", "file")
	if !file.Required || !file.JSONFile || file.Short != "f" {
		t.Errorf("ops-batch file flag must be Required JSONFile with -f short, got %+v", file)
	}
	if file.BodyName != "operations" {
		t.Errorf("ops-batch file BodyName = %q, want operations (backend binds StockOpsBatchRequestModel.Operations)", file.BodyName)
	}
}

func findDevicetokenDomain(t *testing.T) *Domain {
	t.Helper()
	for _, dom := range DefaultRegistry.Domains() {
		if dom.Name == "devicetoken" {
			return dom
		}
	}
	t.Fatal("expected devicetoken domain to be registered")
	return nil
}

func TestDevicetokenDomainRegistered(t *testing.T) {
	d := findDevicetokenDomain(t)
	if len(d.Aliases) != 1 || d.Aliases[0] != "devicetokens" {
		t.Errorf("devicetoken domain aliases = %+v, want [devicetokens]", d.Aliases)
	}
	// DeviceTokensController routes at api/devicetokens (plural) — the
	// auto-derived "/api/devicetoken" base would 404.
	if d.APIPath != "/api/devicetokens" {
		t.Errorf("devicetoken APIPath = %q, want %q", d.APIPath, "/api/devicetokens")
	}
}

func TestDevicetokenRegisterActionWired(t *testing.T) {
	d := findDevicetokenDomain(t)
	var action *Action
	for i := range d.Actions {
		if d.Actions[i].Name == "register" {
			action = &d.Actions[i]
			break
		}
	}
	if action == nil {
		t.Fatal("expected `register` action on devicetoken domain")
	}

	if action.ToolName != "UteamupDevicetokenRegister" {
		t.Errorf("register ToolName = %q, want %q", action.ToolName, "UteamupDevicetokenRegister")
	}
	if action.HTTPMethod != "POST" {
		t.Errorf("register HTTPMethod = %q, want POST", action.HTTPMethod)
	}
	if action.RESTPath != "register" {
		t.Errorf("register RESTPath = %q, want %q", action.RESTPath, "register")
	}

	gotFlags := make(map[string]*FlagDef)
	for i := range action.Flags {
		gotFlags[action.Flags[i].Name] = &action.Flags[i]
	}
	for _, name := range []string{"token", "platform"} {
		f, ok := gotFlags[name]
		if !ok {
			t.Errorf("register missing expected flag %q", name)
			continue
		}
		if !f.Required || f.Type != "string" {
			t.Errorf("register flag %q must be a Required string, got %+v", name, f)
		}
		if name == "token" && !f.Sensitive {
			t.Error("register token flag must use protected sensitive input")
		}
	}
}

func TestDevicetokenDeleteActionWired(t *testing.T) {
	d := findDevicetokenDomain(t)
	var action *Action
	for i := range d.Actions {
		if d.Actions[i].Name == "delete" {
			action = &d.Actions[i]
			break
		}
	}
	if action == nil {
		t.Fatal("expected `delete` action on devicetoken domain")
	}

	if action.ToolName != "UteamupDevicetokenDelete" {
		t.Errorf("delete ToolName = %q, want %q", action.ToolName, "UteamupDevicetokenDelete")
	}
	// The action-name HTTPMethod map already routes `delete` as DELETE.
	if action.HTTPMethod != "" {
		t.Errorf("delete HTTPMethod = %q, want \"\" (action name maps to DELETE)", action.HTTPMethod)
	}
	if action.RESTPath != "{token}" {
		t.Errorf("delete RESTPath = %q, want %q (DELETE api/devicetokens/{token})", action.RESTPath, "{token}")
	}
	if len(action.Args) != 0 {
		t.Fatalf("delete must not accept a positional token, got %+v", action.Args)
	}
	if len(action.Flags) != 1 || action.Flags[0].Name != "token" ||
		!action.Flags[0].Required || !action.Flags[0].Sensitive || action.Flags[0].Type != "string" {
		t.Fatalf("delete expected a required sensitive token flag, got %+v", action.Flags)
	}
}

func TestReadJSONFileFlagPreservesNumbersRejectsDuplicateKeysAndBoundsInput(t *testing.T) {
	numberPath := filepath.Join(t.TempDir(), "number.json")
	if err := os.WriteFile(numberPath, []byte(`{"n":9007199254740993}`), 0600); err != nil {
		t.Fatal(err)
	}
	parsed, err := readJSONFileFlag(numberPath)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"n":9007199254740993}` {
		t.Fatalf("JSON numeric precision changed: %s", encoded)
	}

	duplicatePath := filepath.Join(t.TempDir(), "duplicate.json")
	if err := os.WriteFile(duplicatePath, []byte(`{"nested":{"mode":"safe","mode":"unsafe"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readJSONFileFlag(duplicatePath); err == nil || !strings.Contains(err.Error(), `duplicate JSON object field "mode"`) {
		t.Fatalf("duplicate nested field error = %v", err)
	}

	oversizedPath := filepath.Join(t.TempDir(), "oversized.json")
	if err := os.WriteFile(oversizedPath, make([]byte, maximumRegistryJSONFileBytes+1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := readJSONFileFlag(oversizedPath); err == nil {
		t.Fatal("oversized generic JSON input was accepted")
	}
	if _, err := readRootJSONObjectFile(oversizedPath); err == nil {
		t.Fatal("oversized root-object JSON input was accepted")
	}
}

// --- Batch 7: marketplace bridge, warranty, rental, vendor/TCO, lifecycle, unified search ---

func stockFlagByName(action *Action, name string) *FlagDef {
	for i := range action.Flags {
		if action.Flags[i].Name == name {
			return &action.Flags[i]
		}
	}
	return nil
}

func assertStockActionRoute(t *testing.T, name, tool, method, restPath string) *Action {
	t.Helper()
	action := findStockAction(t, name)
	if action.ToolName != tool {
		t.Errorf("%s ToolName = %q, want %q", name, action.ToolName, tool)
	}
	if action.HTTPMethod != method {
		t.Errorf("%s HTTPMethod = %q, want %q", name, action.HTTPMethod, method)
	}
	if action.RESTPath != restPath {
		t.Errorf("%s RESTPath = %q, want %q", name, action.RESTPath, restPath)
	}
	return action
}

func TestStockListOnMarketplaceActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "list-on-marketplace", "UteamupStockListOnMarketplace", "POST", "items/{itemGuid}/marketplace/list")
	if len(action.Args) != 1 || action.Args[0].Name != "itemGuid" || !action.Args[0].Required {
		t.Fatalf("list-on-marketplace expected required itemGuid arg, got %+v", action.Args)
	}
	price := stockFlagByName(action, "price")
	if price == nil || !price.Required || price.Type != "float" || price.BodyName != "price" {
		t.Errorf("price flag must be a required float bound to body `price`, got %+v", price)
	}
	if lt := stockFlagByName(action, "listing-type"); lt == nil || lt.BodyName != "listingType" || lt.Default != "Sale" {
		t.Errorf("listing-type flag must default Sale and bind body `listingType`, got %+v", lt)
	}
	if ug := stockFlagByName(action, "unit-guids"); ug == nil || ug.Type != "stringSlice" || ug.BodyName != "unitGuids" {
		t.Errorf("unit-guids flag must be a stringSlice bound to body `unitGuids`, got %+v", ug)
	}
	for name, body := range map[string]string{
		"publication-guid": "publicationGuid", "condition": "condition", "visibility": "visibility",
		"allow-bidding": "allowBidding", "min-bid-price": "minBidPrice", "bid-end-date": "bidEndDate",
		"requires-escrow": "requiresEscrow", "escrow-days": "escrowDays",
	} {
		if flag := stockFlagByName(action, name); flag == nil || flag.BodyName != body || flag.Required {
			t.Errorf("%s must mirror the optional reviewed listing field %s", name, body)
		}
	}
}

func TestStockDelistActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "delist", "UteamupStockDelistFromMarketplace", "POST", "items/{itemGuid}/marketplace/delist/{marketplaceItemGuid}")
	if len(action.Args) != 2 || action.Args[0].Name != "itemGuid" || action.Args[1].Name != "marketplaceItemGuid" {
		t.Fatalf("delist expected itemGuid + marketplaceItemGuid args, got %+v", action.Args)
	}
}

func TestStockReceiveMarketplacePurchaseActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "receive-marketplace-purchase", "UteamupStockReceiveMarketplacePurchase", "POST", "purchase-orders/marketplace-receive")
	if tx := stockFlagByName(action, "transaction-guid"); tx == nil || !tx.Required || tx.BodyName != "marketplaceTransactionGuid" {
		t.Errorf("transaction-guid must be required and bind body `marketplaceTransactionGuid`, got %+v", tx)
	}
	if sg := stockFlagByName(action, "stock-guid"); sg == nil || !sg.Required || sg.BodyName != "stockGuid" {
		t.Errorf("stock-guid must be required and bind body `stockGuid`, got %+v", sg)
	}
	if cn := stockFlagByName(action, "create-new-item"); cn == nil || cn.Type != "bool" || cn.BodyName != "createNewStockItem" {
		t.Errorf("create-new-item must be a bool bound to body `createNewStockItem`, got %+v", cn)
	}
}

func TestStockWarrantyClaimsActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "warranty-claims", "UteamupStockListWarrantyClaims", "", "warranty-claims")
	if stockFlagByName(action, "status") == nil {
		t.Error("warranty-claims expected a status filter flag")
	}
	if stockFlagByName(action, "page") == nil || stockFlagByName(action, "page-size") == nil {
		t.Error("warranty-claims expected pagination flags")
	}
}

func TestStockWarrantyClaimCreateActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "warranty-claim-create", "UteamupStockCreateWarrantyClaim", "POST", "warranty-claims")
	if uf := stockFlagByName(action, "unit-guid"); uf == nil || !uf.Required || uf.BodyName != "stockItemUnitGuid" {
		t.Errorf("unit-guid must be required and bind body `stockItemUnitGuid`, got %+v", uf)
	}
}

func TestStockWarrantyClaimTransitionActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "warranty-claim-transition", "UteamupStockTransitionWarrantyClaim", "POST", "warranty-claims/{guid}/transition")
	if len(action.Args) != 1 || action.Args[0].Name != "guid" {
		t.Fatalf("warranty-claim-transition expected guid arg, got %+v", action.Args)
	}
	if s := stockFlagByName(action, "status"); s == nil || !s.Required || s.BodyName != "status" {
		t.Errorf("status must be required and bind body `status`, got %+v", s)
	}
}

func TestStockWarrantyCoverageDomainWired(t *testing.T) {
	var dom *Domain
	for _, d := range DefaultRegistry.Domains() {
		if d.Name == "warranty-coverage" {
			dom = d
			break
		}
	}
	if dom == nil {
		t.Fatal("expected warranty-coverage domain to be registered")
	}
	if dom.APIPath != "/api/asset" {
		t.Errorf("warranty-coverage APIPath = %q, want /api/asset (route is ~/api/asset/{guid}/warranty-coverage)", dom.APIPath)
	}
	if len(dom.Aliases) != 1 || dom.Aliases[0] != "warranty" {
		t.Errorf("warranty-coverage aliases = %+v, want [warranty]", dom.Aliases)
	}
	if len(dom.Actions) != 1 {
		t.Fatalf("warranty-coverage expected exactly 1 action, got %d", len(dom.Actions))
	}
	a := dom.Actions[0]
	if a.ToolName != "UteamupStockAssetWarrantyCoverage" || a.RESTPath != "{guid}/warranty-coverage" {
		t.Errorf("warranty-coverage action wired wrong: tool=%q path=%q", a.ToolName, a.RESTPath)
	}
}

func TestStockRentalCheckoutActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "rental-checkout", "UteamupStockRentalCheckout", "POST", "units/{guid}/rental/checkout")
	if len(action.Args) != 1 || action.Args[0].Name != "guid" {
		t.Fatalf("rental-checkout expected guid arg, got %+v", action.Args)
	}
	if d := stockFlagByName(action, "due-at"); d == nil || !d.Required || d.BodyName != "dueAt" {
		t.Errorf("due-at must be required and bind body `dueAt`, got %+v", d)
	}
	if dr := stockFlagByName(action, "daily-rate"); dr == nil || dr.Type != "float" || dr.BodyName != "dailyRate" {
		t.Errorf("daily-rate must be a float bound to body `dailyRate`, got %+v", dr)
	}
}

func TestStockRentalReturnActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "rental-return", "UteamupStockRentalReturn", "POST", "rentals/{guid}/return")
	if len(action.Args) != 1 || action.Args[0].Name != "guid" {
		t.Fatalf("rental-return expected guid arg, got %+v", action.Args)
	}
}

func TestStockRentalsActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "rentals", "UteamupStockListRentals", "", "rentals")
	if stockFlagByName(action, "status") == nil || stockFlagByName(action, "page") == nil {
		t.Error("rentals expected status filter + pagination flags")
	}
}

func TestStockVendorScoreActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "vendor-score", "UteamupStockVendorScore", "", "vendors/{guid}/score")
	if len(action.Args) != 1 || action.Args[0].Name != "guid" {
		t.Fatalf("vendor-score expected guid arg, got %+v", action.Args)
	}
}

func TestStockVendorRankingActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "vendor-ranking", "UteamupStockVendorRanking", "", "reports/vendor-ranking")
	if stockFlagByName(action, "page") == nil {
		t.Error("vendor-ranking expected pagination flags")
	}
}

func TestStockOptimizationProposalActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "optimization-propose", "UteamupStockProposeOptimization", "POST", "optimization/proposals")
	item := stockFlagByName(action, "stock-item-guid")
	if item == nil || !item.Required || item.BodyName != "stockItemGuid" || item.Type != "string" {
		t.Fatalf("optimization-propose stock-item-guid must be required and GUID-first, got %+v", item)
	}
	if quantity := stockFlagByName(action, "required-quantity"); quantity == nil || quantity.Type != "float" || quantity.BodyName != "requiredQuantity" {
		t.Errorf("optimization-propose required-quantity miswired: %+v", quantity)
	}
	if objective := stockFlagByName(action, "objective"); objective == nil || objective.Default != "availability" || objective.BodyName != "objectiveKey" {
		t.Errorf("optimization-propose objective miswired: %+v", objective)
	}
	if substitutes := stockFlagByName(action, "include-substitutes"); substitutes == nil || substitutes.Default != true || substitutes.BodyName != "includeSubstitutes" {
		t.Errorf("optimization-propose include-substitutes miswired: %+v", substitutes)
	}
	for _, flag := range action.Flags {
		if flag.Name == "tenant-id" || flag.Name == "stock-item-id" {
			t.Fatalf("optimization-propose leaked integer boundary flag: %+v", flag)
		}
	}
}

func TestStockOptimizationPrepareActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "optimization-prepare", "UteamupStockPrepareOptimizationRun", "", "")
	item := stockFlagByName(action, "stock-item-guid")
	if item == nil || !item.Required || item.BodyName != "stockItemGuid" || item.Type != "string" {
		t.Fatalf("optimization-prepare stock-item-guid must be required and GUID-first, got %+v", item)
	}
	idempotency := stockFlagByName(action, "idempotency-guid")
	if idempotency == nil || !idempotency.Required || idempotency.BodyName != "idempotencyGuid" {
		t.Fatalf("optimization-prepare idempotency-guid must be required, got %+v", idempotency)
	}
	if objective := stockFlagByName(action, "objective"); objective == nil ||
		objective.Default != "availability" || objective.BodyName != "objectiveKey" {
		t.Errorf("optimization-prepare objective miswired: %+v", objective)
	}
	if action.RESTPath != "" {
		t.Fatalf("optimization-prepare must use the nested MCP contract, got REST path %q", action.RESTPath)
	}
}

func TestStockTcoActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "tco", "UteamupStockItemTco", "", "items/{guid}/tco")
	if len(action.Args) != 1 || action.Args[0].Name != "guid" {
		t.Fatalf("tco expected guid arg, got %+v", action.Args)
	}
}

func TestStockPartEffectivenessActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "part-effectiveness", "UteamupStockPartEffectiveness", "", "reports/part-effectiveness")
	if n := stockFlagByName(action, "name"); n == nil || !n.Required {
		t.Errorf("part-effectiveness expected a required name flag, got %+v", n)
	}
	if stockFlagByName(action, "page") == nil {
		t.Error("part-effectiveness expected pagination flags")
	}
}

func TestStockLifecycleRulesActionWired(t *testing.T) {
	assertStockActionRoute(t, "lifecycle-rules", "UteamupStockListLifecycleRules", "", "lifecycle-rules")
}

func TestStockLifecycleRuleCreateActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "lifecycle-rule-create", "UteamupStockCreateLifecycleRule", "POST", "lifecycle-rules")
	for _, name := range []string{"name", "trigger", "action-type"} {
		f := stockFlagByName(action, name)
		if f == nil || !f.Required {
			t.Errorf("lifecycle-rule-create flag %q must be required, got %+v", name, f)
		}
	}
	if at := stockFlagByName(action, "action-type"); at == nil || at.BodyName != "action" {
		t.Errorf("action-type must bind body field `action`, got %+v", at)
	}
}

func TestStockLifecycleRuleUpdateActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "lifecycle-rule-update", "UteamupStockUpdateLifecycleRule", "PUT", "lifecycle-rules/{guid}")
	if len(action.Args) != 1 || action.Args[0].Name != "guid" {
		t.Fatalf("lifecycle-rule-update expected guid arg, got %+v", action.Args)
	}
}

func TestStockLifecycleRuleDeleteActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "lifecycle-rule-delete", "UteamupStockDeleteLifecycleRule", "DELETE", "lifecycle-rules/{guid}")
	if len(action.Args) != 1 || action.Args[0].Name != "guid" {
		t.Fatalf("lifecycle-rule-delete expected guid arg, got %+v", action.Args)
	}
}

func TestStockLifecycleRuleLogsActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "lifecycle-rule-logs", "UteamupStockGetLifecycleRuleLogs", "", "lifecycle-rules/{guid}/logs")
	if len(action.Args) != 1 || action.Args[0].Name != "guid" {
		t.Fatalf("lifecycle-rule-logs expected guid arg, got %+v", action.Args)
	}
	if stockFlagByName(action, "page") == nil {
		t.Error("lifecycle-rule-logs expected pagination flags")
	}
}

func TestStockUnifiedSearchActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "unified-search", "UteamupStockUnifiedSearch", "", "search/unified")
	if q := stockFlagByName(action, "q"); q == nil || !q.Required {
		t.Errorf("unified-search expected a required q flag, got %+v", q)
	}
}

// --- Seasonal intelligence (stock-ai-seasonal-intelligence §12) ---

func TestStockSeasonalityGetActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "seasonality-get", "UteamupStockGetItemSeasonality", "", "items/{itemGuid}/seasonality")
	if len(action.Args) != 1 || action.Args[0].Name != "itemGuid" || !action.Args[0].Required || action.Args[0].Type != "string" {
		t.Fatalf("seasonality-get expected a single required string itemGuid arg (GUIDs-in rule), got %+v", action.Args)
	}
}

func TestStockSeasonalityReportActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "seasonality-report", "UteamupStockGetSeasonalityReport", "", "reports/seasonality")
	if len(action.Args) != 0 {
		t.Errorf("seasonality-report expected no positional args, got %+v", action.Args)
	}
	if f := stockFlagByName(action, "only-seasonal"); f == nil || f.Type != "bool" || f.BodyName != "onlySeasonal" {
		t.Errorf("only-seasonal flag must be a bool bound to `onlySeasonal`, got %+v", f)
	}
	if stockFlagByName(action, "page") == nil || stockFlagByName(action, "page-size") == nil {
		t.Error("seasonality-report expected pagination flags")
	}
}

func TestStockPeaksActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "peaks", "UteamupStockGetUpcomingPeaks", "", "seasonality/upcoming")
	f := stockFlagByName(action, "horizon-days")
	if f == nil || f.Type != "int" || f.BodyName != "horizonDays" {
		t.Fatalf("horizon-days flag must be an int bound to `horizonDays`, got %+v", f)
	}
	if f.Default != 90 {
		t.Errorf("horizon-days Default = %v, want 90", f.Default)
	}
	if stockFlagByName(action, "page") == nil {
		t.Error("peaks expected pagination flags")
	}
}

func TestStockSeasonWindowsActionsWired(t *testing.T) {
	list := assertStockActionRoute(t, "season-windows-list", "UteamupStockListSeasonWindows", "", "season-windows")
	if len(list.Args) != 0 || len(list.Flags) != 0 {
		t.Errorf("season-windows-list expected no args or flags, got args=%+v flags=%+v", list.Args, list.Flags)
	}

	set := assertStockActionRoute(t, "season-windows-set", "UteamupStockSetSeasonWindows", "PUT", "season-windows")
	f := stockFlagByName(set, "file")
	if f == nil || !f.Required || !f.JSONFile || f.BodyName != "windows" {
		t.Errorf("season-windows-set expected a required JSONFile flag bound to body `windows`, got %+v", f)
	}
}

func TestStockSeasonalityRecomputeActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "seasonality-recompute", "UteamupStockRecomputeSeasonality", "POST", "seasonality/recompute")
	if len(action.Args) != 0 {
		t.Errorf("seasonality-recompute expected no positional args, got %+v", action.Args)
	}
}

func TestStockSeasonalityApplyActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "seasonality-apply", "UteamupStockApplySeasonalSuggestion", "POST", "items/{itemGuid}/seasonality/apply")
	if len(action.Args) != 1 || action.Args[0].Name != "itemGuid" || !action.Args[0].Required {
		t.Fatalf("seasonality-apply expected a required itemGuid arg, got %+v", action.Args)
	}
	if f := stockFlagByName(action, "fields"); f == nil || !f.Required || f.Type != "stringSlice" {
		t.Errorf("fields flag must be a required stringSlice, got %+v", f)
	}
	if f := stockFlagByName(action, "target-month"); f == nil || f.Type != "int" || f.BodyName != "targetMonth" {
		t.Errorf("target-month flag must be an optional int bound to `targetMonth`, got %+v", f)
	}
	// Tamper-proofing: the action must NOT expose numeric override flags — the server recomputes.
	for _, forbidden := range []string{"reorder-point", "minimum-amount"} {
		if stockFlagByName(action, forbidden) != nil {
			t.Errorf("seasonality-apply must not expose a %q flag (client numbers are never accepted)", forbidden)
		}
	}
}

func TestStockSeasonalInsightsActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "seasonal-insights", "UteamupStockGenerateSeasonalInsights", "POST", "seasonality/insights")
	if len(action.Args) != 0 || len(action.Flags) != 0 {
		t.Errorf("seasonal-insights expected no args or flags (identity + tenant come from the token), got args=%+v flags=%+v", action.Args, action.Flags)
	}
}

// --- AI count sessions (stock-ai-seasonal-intelligence §12; review side only) ---

func TestStockAiCountGetActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "ai-count-get", "UteamupStockGetAiCountSession", "", "count-sessions/{sessionGuid}")
	if len(action.Args) != 1 || action.Args[0].Name != "sessionGuid" || !action.Args[0].Required || action.Args[0].Type != "string" {
		t.Fatalf("ai-count-get expected a single required string sessionGuid arg (GUIDs-in rule), got %+v", action.Args)
	}
}

func TestStockAiCountConfirmActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "ai-count-confirm", "UteamupStockConfirmAiCountSession", "POST", "count-sessions/{sessionGuid}/confirm")
	if len(action.Args) != 1 || action.Args[0].Name != "sessionGuid" || !action.Args[0].Required {
		t.Fatalf("ai-count-confirm expected a required sessionGuid arg, got %+v", action.Args)
	}
	if f := stockFlagByName(action, "file"); f == nil || !f.Required || !f.JSONFile || f.BodyName != "lines" {
		t.Errorf("ai-count-confirm expected a required JSONFile flag bound to body `lines` (the accept boolean keys rejection), got %+v", f)
	}
	if f := stockFlagByName(action, "stock-guid"); f == nil || f.BodyName != "stockGuid" || f.Required {
		t.Errorf("stock-guid flag must be an optional string bound to `stockGuid`, got %+v", f)
	}
	if f := stockFlagByName(action, "take-name"); f == nil || f.BodyName != "takeName" || f.Required {
		t.Errorf("take-name flag must be an optional string bound to `takeName`, got %+v", f)
	}
}

func TestStockAiCountCancelActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "ai-count-cancel", "UteamupStockCancelAiCountSession", "POST", "count-sessions/{sessionGuid}/cancel")
	if len(action.Args) != 1 || action.Args[0].Name != "sessionGuid" || !action.Args[0].Required {
		t.Fatalf("ai-count-cancel expected a required sessionGuid arg, got %+v", action.Args)
	}
	if len(action.Flags) != 0 {
		t.Errorf("ai-count-cancel expected no flags, got %+v", action.Flags)
	}
}

// Session CREATE is intentionally absent from the CLI (design Non-Goals): capture is
// camera-bound multipart upload in the mobile/web app. Guard against accidental addition.
func TestStockAiCountCreateActionAbsent(t *testing.T) {
	d := findStockDomain(t)
	for i := range d.Actions {
		if d.Actions[i].Name == "ai-count-create" || d.Actions[i].ToolName == "UteamupStockCreateAiCountSession" {
			t.Fatalf("ai-count session CREATE must not be exposed via CLI/MCP (camera-bound capture; design Non-Goals), found %+v", d.Actions[i].Name)
		}
	}
}

// IND-001 (industry-failures.md): a QA run selected 355 rows across every
// inventory type while the Asset filter was active and destroyed 23
// Parts/Tools/Chemicals. The CLI already exposes single-item deletes with no
// scope check, so the scope-enforced bulk endpoint is the SAFER primitive and
// must stay reachable — and must keep carrying the scope the server checks.
func TestInventoryBulkDeleteActionWired(t *testing.T) {
	var domain *Domain
	for _, d := range DefaultRegistry.Domains() {
		if d.Name == "inventory" {
			domain = d
			break
		}
	}
	if domain == nil {
		t.Fatal("inventory domain not registered")
	}

	var action *Action
	for i := range domain.Actions {
		if domain.Actions[i].Name == "bulk-delete" {
			action = &domain.Actions[i]
			break
		}
	}
	if action == nil {
		t.Fatal("inventory bulk-delete action not registered")
	}

	if action.HTTPMethod != "POST" || action.RESTPath != "bulk-delete" {
		t.Errorf("bulk-delete must POST to bulk-delete, got %s %s", action.HTTPMethod, action.RESTPath)
	}

	flagByName := func(name string) *FlagDef {
		for i := range action.Flags {
			if action.Flags[i].Name == name {
				return &action.Flags[i]
			}
		}
		return nil
	}

	// Scope is what the server checks each row's REAL type against. Without it
	// the request cannot be authorised or bounded, so it must be required.
	if f := flagByName("scope"); f == nil || f.BodyName != "scope" || !f.Required || f.Type != "stringSlice" {
		t.Errorf("scope must be a required stringSlice bound to `scope`, got %+v", f)
	}
	if f := flagByName("guids"); f == nil || f.BodyName != "guids" || !f.Required || f.Type != "stringSlice" {
		t.Errorf("guids must be a required stringSlice bound to `guids`, got %+v", f)
	}
	// Dry run must stay available: it is how an operator (or an agent) confirms
	// the impact before destroying anything.
	if f := flagByName("dry-run"); f == nil || f.BodyName != "dryRun" || f.Type != "bool" {
		t.Errorf("dry-run must be an optional bool bound to `dryRun`, got %+v", f)
	}
}

func TestStockQuarantineReceiptSelection(t *testing.T) {
	action := findStockAction(t, "quarantine-receipts")
	if action.ToolName != "UteamupStockGetQuarantineReceipts" || action.RESTPath != "items/{itemGuid}/quarantine/receipts" || action.HTTPMethod != "GET" {
		t.Fatalf("quarantine receipt lookup mismatch: %+v", action)
	}
	for _, name := range []string{"quarantine-release", "quarantine-reject"} {
		flag := stockActionFlag(t, name, "purchase-order-item-guid")
		if flag.Type != "string" || flag.Required || flag.BodyName != "purchaseOrderItemGuid" {
			t.Errorf("%s receipt GUID mapping mismatch: %+v", name, flag)
		}
	}
}

func TestStockStartCountActionWired(t *testing.T) {
	action := findStockAction(t, "start-count")
	if action.ToolName != "UteamupStockStartStockTake" || action.RESTPath != "takes/{stockTakeGuid}/start" || action.HTTPMethod != "POST" {
		t.Fatalf("start-count must call the GUID start transition, got %+v", action)
	}
	if len(action.Args) != 1 || action.Args[0].Name != "stockTakeGuid" || !action.Args[0].Required || action.Args[0].Type != "string" {
		t.Fatalf("start-count requires one GUID argument, got %+v", action.Args)
	}
}

// Bug 59ad42c5: InventoryController (api/inventory) is an aggregated cross-type view. It
// routes GET api/inventory, POST api/inventory/bulk-delete and the per-type archive and
// restore routes, so the crudActions template's get/create/update/delete always 404ed.
// Catalog GUID operations use MCP; REST actions must each resolve to a route the controller serves.
func TestInventoryDomainExposesOnlyRoutesTheControllerServes(t *testing.T) {
	domain := findDomain("inventory")
	if domain == nil {
		t.Fatal("inventory domain not registered")
	}
	want := map[string]struct{ method, path string }{
		"list":            {"GET", "/api/inventory"},
		"bulk-delete":     {"POST", "/api/inventory/bulk-delete"},
		"archive":         {"POST", "/api/inventory/part/by-guid/g/archive"},
		"restore":         {"POST", "/api/inventory/part/by-guid/g/restore"},
		"context":         {"POST", "/api/inventory/context/search"},
		"context-summary": {"GET", "/api/inventory/part/g/context"},
		"handling-get":    {"GET", "/api/inventory/part/g/handling"},
		"handling-update": {"PUT", "/api/inventory/part/g/handling"},
	}
	wantMCP := map[string]string{"get-by-guid": "GetInventoryItem", "patch-by-guid": "UpdateInventoryItem", "search": "ListInventory"}
	if len(domain.Actions) != len(want)+len(wantMCP) {
		t.Fatalf("inventory actions = %d, want %d REST and %d MCP actions", len(domain.Actions), len(want), len(wantMCP))
	}
	for _, action := range domain.Actions {
		if action.MCPOnly {
			if tool, exists := wantMCP[action.Name]; !exists || action.ToolName != tool || action.RESTPath != "" {
				t.Fatalf("inventory %s must use its exact catalog MCP operation: %+v", action.Name, action)
			}
			continue
		}
		route, ok := want[action.Name]
		if !ok {
			t.Fatalf("inventory %s has no route on InventoryController and would always 404", action.Name)
		}
		method := action.HTTPMethod
		if method == "" {
			method = HTTPMethod[action.Name]
		}
		path, _ := buildRESTPath(domain, action, map[string]any{"id": "1", "externalGuid": "g", "itemType": "part", "itemGuid": "g", "type": "part", "guid": "g"})
		if method != route.method || path != route.path {
			t.Errorf("inventory %s = %s %s, want %s %s", action.Name, method, path, route.method, route.path)
		}
	}
}

// --- Coverage gaps (StockCoverageGapsController, api/stock/coverage-gaps) ---

func TestStockCoverageGapsActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "coverage-gaps", "UteamupStockListCoverageGaps", "", "coverage-gaps")
	if len(action.Args) != 0 {
		t.Errorf("coverage-gaps expected no positional args, got %+v", action.Args)
	}
	if path, _ := buildRESTPath(findStockDomain(t), *action, map[string]any{}); path != "/api/stock/coverage-gaps" {
		t.Errorf("coverage-gaps path = %q, want /api/stock/coverage-gaps", path)
	}
	if f := stockFlagByName(action, "type"); f == nil || f.Type != "string" || strings.Join(f.AllowedValues, ",") != "Part,Tool,Chemical" {
		t.Errorf("type flag must be a string allow-listed to Part|Tool|Chemical, got %+v", f)
	}
	wantReasons := "assetAssignment,kitComponent,workorderTemplate,maintenancePlan,toolConsumable,chemicalConsumable"
	if f := stockFlagByName(action, "reason"); f == nil || f.Type != "string" || strings.Join(f.AllowedValues, ",") != wantReasons {
		t.Errorf("reason flag must be a string allow-listed to the camelCase reason kinds, got %+v", f)
	}
	if f := stockFlagByName(action, "page"); f == nil || f.Type != "int" || f.Default != 1 {
		t.Errorf("page flag must be an int defaulting to 1, got %+v", f)
	}
	if f := stockFlagByName(action, "page-size"); f == nil || f.Type != "int" || f.Default != 50 {
		t.Errorf("page-size flag must be an int defaulting to 50 (binds pageSize), got %+v", f)
	}
}

func TestStockCoverageSummaryActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "coverage-summary", "UteamupStockCoverageGapSummary", "", "coverage-gaps/summary")
	if len(action.Args) != 0 || len(action.Flags) != 0 {
		t.Errorf("coverage-summary expected no args or flags, got args=%+v flags=%+v", action.Args, action.Flags)
	}
}

func TestStockCoverageSuggestCostActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "coverage-suggest-cost", "UteamupStockSuggestCoverage", "", "coverage-gaps/suggest/cost")
	if len(action.Args) != 0 || len(action.Flags) != 0 {
		t.Errorf("coverage-suggest-cost expected no args or flags, got args=%+v flags=%+v", action.Args, action.Flags)
	}
}

func TestStockCoverageSuggestActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "coverage-suggest", "UteamupStockSuggestCoverage", "POST", "coverage-gaps/suggest")
	if len(action.Args) != 0 {
		t.Errorf("coverage-suggest expected no positional args, got %+v", action.Args)
	}
	if f := stockFlagByName(action, "file"); f == nil || !f.Required || !f.JSONFile || f.BodyName != "items" {
		t.Errorf("coverage-suggest expected a required JSONFile flag bound to body `items`, got %+v", f)
	}
	if f := stockFlagByName(action, "focus"); f == nil || f.Required || f.Type != "string" {
		t.Errorf("focus flag must be an optional string, got %+v", f)
	}
}

func TestStockCoverageCreateActionWired(t *testing.T) {
	action := assertStockActionRoute(t, "coverage-create", "UteamupStockCreateFromCoverageGaps", "POST", "coverage-gaps/create")
	if len(action.Args) != 0 {
		t.Errorf("coverage-create expected no positional args, got %+v", action.Args)
	}
	if f := stockFlagByName(action, "file"); f == nil || !f.Required || !f.JSONFile || f.BodyName != "lines" {
		t.Errorf("coverage-create expected a required JSONFile flag bound to body `lines`, got %+v", f)
	}
	f := stockFlagByName(action, "confirm")
	if f == nil || f.Type != "bool" || !f.Required || !f.MustBeTrue || !f.LocalOnly {
		t.Errorf("confirm flag must be a required, must-be-true, local-only bool, got %+v", f)
	}
	if err := validateActionDefinition(*action); err != nil {
		t.Errorf("coverage-create definition invalid: %v", err)
	}
}

// --- Consumables on tools and chemicals ({guid}/consumables) ---

func TestToolAndChemicalConsumableActionsWired(t *testing.T) {
	for _, owner := range []struct{ domain, prefix string }{{"tool", "Tool"}, {"chemical", "Chemical"}} {
		domain := findDomain(owner.domain)
		if domain == nil {
			t.Fatalf("%s domain not registered", owner.domain)
		}
		routes := []struct {
			name, tool, method, restPath, path string
			args                               []string
		}{
			{"consumable-list", "Uteamup" + owner.prefix + "ListConsumables", "", "{guid}/consumables", "/api/" + owner.domain + "/g1/consumables", []string{"guid"}},
			{"consumable-add", "Uteamup" + owner.prefix + "AddConsumable", "POST", "{guid}/consumables", "/api/" + owner.domain + "/g1/consumables", []string{"guid"}},
			{"consumable-remove", "Uteamup" + owner.prefix + "RemoveConsumable", "DELETE", "{guid}/consumables/{requirementGuid}", "/api/" + owner.domain + "/g1/consumables/r1", []string{"guid", "requirementGuid"}},
		}
		for _, want := range routes {
			action := findAction(domain, want.name)
			if action == nil {
				t.Errorf("%s %s not registered", owner.domain, want.name)
				continue
			}
			if action.ToolName != want.tool || action.HTTPMethod != want.method || action.RESTPath != want.restPath {
				t.Errorf("%s %s = %q %q %q, want %q %q %q", owner.domain, want.name,
					action.ToolName, action.HTTPMethod, action.RESTPath, want.tool, want.method, want.restPath)
			}
			if len(action.Args) != len(want.args) {
				t.Errorf("%s %s args = %+v, want %v", owner.domain, want.name, action.Args, want.args)
				continue
			}
			for i, name := range want.args {
				if action.Args[i].Name != name || !action.Args[i].Required || action.Args[i].Type != "string" {
					t.Errorf("%s %s arg %d = %+v, want required string %q", owner.domain, want.name, i, action.Args[i], name)
				}
			}
			path, consumed := buildRESTPath(domain, *action, map[string]any{"guid": "g1", "requirementGuid": "r1"})
			if path != want.path || len(consumed) != len(want.args) {
				t.Errorf("%s %s path = %q (consumed %v), want %q", owner.domain, want.name, path, consumed, want.path)
			}
		}

		add := findAction(domain, "consumable-add")
		if add == nil {
			continue
		}
		bodyNames := map[string]string{"part": "requiredPartGuid", "chemical": "requiredChemicalGuid", "quantity": "quantity", "unit": "unitOfMeasure", "notes": "notes"}
		for flagName, bodyName := range bodyNames {
			if f := stockFlagByName(add, flagName); f == nil || f.BodyName != bodyName || f.Required {
				t.Errorf("%s consumable-add --%s must be optional and bound to `%s`, got %+v", owner.domain, flagName, bodyName, f)
			}
		}
		quantity := stockFlagByName(add, "quantity")
		if quantity == nil || quantity.Type != "float" {
			t.Fatalf("%s consumable-add --quantity must be a float flag, got %+v", owner.domain, quantity)
		}
		if v, ok := quantity.Default.(float64); !ok || v != 1.0 {
			t.Errorf("%s consumable-add --quantity Default = %#v, want float64 1.0 (an int literal panics the registry)", owner.domain, quantity.Default)
		}
	}
}

func TestStockTransferPreparationAndReviewedIntent(t *testing.T) {
	context := findStockAction(t, "transfer-context")
	if context.ToolName != "UteamupInventoryTransferContext" || context.HTTPMethod != "GET" || context.RESTPath != "items/{guid}/transfer-context" {
		t.Fatalf("preparation must use the existing fixed read endpoint: %+v", context)
	}
	if len(context.Args) != 1 || context.Args[0].Name != "guid" || !context.Args[0].Required || context.Args[0].Type != "uuid" {
		t.Fatal("preparation requires a public source GUID")
	}
	dest := stockActionFlag(t, "transfer-context", "destination-stock-guid")
	if !dest.Required || dest.Type != "uuid" || dest.QueryName != "destinationStockGuid" {
		t.Fatal("preparation destination must remain a GUID query")
	}
	for _, name := range []string{"idempotency-key", "expected-updated-at", "expected-source-catalog-sha256", "destination-expectation", "expected-destination-stock-updated-at"} {
		if !stockActionFlag(t, "transfer", name).Required {
			t.Fatalf("reviewed transfer missing required %s", name)
		}
	}
	key := stockActionFlag(t, "transfer", "idempotency-key")
	if key.Type != "uuid" {
		t.Fatal("stable operation identity must be a GUID")
	}
	choice := stockActionFlag(t, "transfer", "destination-expectation")
	if len(choice.AllowedValues) != 2 || choice.AllowedValues[0] != "absent" || choice.AllowedValues[1] != "existing" {
		t.Fatal("destination decision must be closed")
	}
	confirm := stockActionFlag(t, "transfer", "confirm")
	if !confirm.Required || !confirm.MustBeTrue || !confirm.LocalOnly {
		t.Fatal("confirmation must be explicit and never sent as API authority")
	}
	units := stockActionFlag(t, "transfer", "unit-guids-file")
	if !units.JSONFile || units.BodyName != "unitGuids" {
		t.Fatal("serialized units must use the existing JSON array transport")
	}
	selected := stockActionFlag(t, "transfer", "destination-item-guid")
	if selected.Type != "uuid" || selected.Required {
		t.Fatal("selected public GUID applies only to existing destinations")
	}
}

func TestStockLocationWriteActionsAreWired(t *testing.T) {
	d := findDomain("stock")
	if d == nil {
		t.Fatal("stock domain missing")
	}
	want := map[string]struct{ tool, method, path string }{
		"location-create": {"UteamupStockLocationCreate", "POST", "locations"},
		"location-update": {"UteamupStockLocationUpdate", "PUT", "locations/{stockGuid}"},
		"location-delete": {"UteamupStockLocationDelete", "DELETE", "locations/{stockGuid}"},
	}
	for name, w := range want {
		var action *Action
		for i := range d.Actions {
			if d.Actions[i].Name == name {
				action = &d.Actions[i]
			}
		}
		if action == nil {
			t.Fatalf("%s action missing", name)
		}
		if action.ToolName != w.tool || action.HTTPMethod != w.method || action.RESTPath != w.path {
			t.Errorf("%s wired to %s %s %s", name, action.ToolName, action.HTTPMethod, action.RESTPath)
		}
	}
	for _, f := range findAction(d, "location-create").Flags {
		if (f.Name == "name" || f.Name == "location-guid" || f.Name == "category-guid") && !f.Required {
			t.Errorf("location-create: --%s must be required", f.Name)
		}
	}
}

func TestStockInstallationRoutesAndExactQuantity(t *testing.T) {
	item := "11111111-1111-4111-8111-111111111111"
	for _, direction := range []string{"install", "uninstall"} {
		action := findStockAction(t, "item-"+direction)
		path, consumed := buildRESTPath(findStockDomain(t), *action, map[string]any{"itemGuid": item})
		if path != "/api/stock/items/"+item+"/"+direction || action.HTTPMethod != "POST" || len(consumed) != 1 {
			t.Fatalf("wrong installation route: %s %s, consumed=%v", action.HTTPMethod, path, consumed)
		}
		if len(action.Args) != 1 || action.Args[0].Type != "uuid" || !action.Args[0].Required {
			t.Fatal("installation requires a public item GUID")
		}
		flags := map[string]FlagDef{}
		for _, flag := range action.Flags {
			flags[flag.Name] = flag
		}
		if len(flags) != 2 || flags["asset-guid"].Type != "uuid" || !flags["asset-guid"].Required || flags["asset-guid"].BodyName != "assetGuid" || flags["quantity"].Type != "decimal" || !flags["quantity"].Required {
			t.Fatalf("installation must expose only asset GUID and exact decimal quantity: %+v", flags)
		}
	}
}

func TestStockHoldsRemainHumanDecisions(t *testing.T) {
	list := findStockAction(t, "po-list")
	found := false
	for _, flag := range list.Flags {
		if flag.Name == "status" && flag.Type == "string" && strings.Contains(flag.Description, "AwaitingSupplierEmail") {
			found = true
		}
	}
	if !found || !strings.Contains(findStockAction(t, "po-get").Description, "vendorEmailDueAtUtc") {
		t.Fatal("missing read-only supplier hold guidance")
	}
	for _, action := range findStockDomain(t).Actions {
		if strings.Contains(action.RESTPath, "withdraw-approval") {
			t.Fatal("only the person who approved in the app can withdraw")
		}
	}
}
