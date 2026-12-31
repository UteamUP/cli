package registry

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestWorkorderGuidAndLookupRoutes(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}

	tests := []struct {
		action string
		args   map[string]any
		want   string
		used   []string
	}{
		{
			action: "get",
			args:   map[string]any{"workorderGuid": "11111111-1111-4111-8111-111111111111"},
			want:   "/api/workorder/11111111-1111-4111-8111-111111111111",
			used:   []string{"workorderGuid"},
		},
		{
			action: "update",
			args:   map[string]any{"workorderGuid": "22222222-2222-4222-8222-222222222222"},
			want:   "/api/workorder/by-guid/22222222-2222-4222-8222-222222222222",
			used:   []string{"workorderGuid"},
		},
		{
			action: "delete",
			args:   map[string]any{"workorderGuid": "33333333-3333-4333-8333-333333333333"},
			want:   "/api/workorder/by-guid/33333333-3333-4333-8333-333333333333",
			used:   []string{"workorderGuid"},
		},
		{
			action: "complete",
			args:   map[string]any{"workorderGuid": "11111111-1111-4111-8111-111111111111"},
			want:   "/api/workorder/by-guid/11111111-1111-4111-8111-111111111111/complete",
			used:   []string{"workorderGuid"},
		},
		{
			action: "search",
			args:   map[string]any{"query": "pump"},
			want:   "/api/workorder/search",
		},
		{
			action: "by-code",
			args:   map[string]any{"codeBranch": "1-HLA"},
			want:   "/api/workorder/by-code/1-HLA",
			used:   []string{"codeBranch"},
		},
	}

	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			var action *Action
			for index := range d.Actions {
				if d.Actions[index].Name == test.action {
					action = &d.Actions[index]
					break
				}
			}
			if action == nil {
				t.Fatalf("expected %s action", test.action)
			}

			path, consumed := buildRESTPath(d, *action, test.args)
			if path != test.want {
				t.Fatalf("path = %q, want %q", path, test.want)
			}
			if !reflect.DeepEqual(consumed, test.used) {
				t.Fatalf("consumed = %v, want %v", consumed, test.used)
			}
		})
	}
}

func TestWorkorderGetUpdateDeleteMatchMCPGuidContracts(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}

	expectedTools := map[string]string{
		"get":    "UteamupWorkorderGet",
		"update": "UteamupWorkorderUpdate",
		"delete": "UteamupWorkorderDelete",
	}

	for actionName, toolName := range expectedTools {
		var action *Action
		for i := range d.Actions {
			if d.Actions[i].Name == actionName {
				action = &d.Actions[i]
				break
			}
		}
		if action == nil {
			t.Fatalf("expected %s action", actionName)
		}
		if action.ToolName != toolName {
			t.Errorf("%s tool = %q, want %q", actionName, action.ToolName, toolName)
		}
		wantPath := "by-guid/{workorderGuid}"
		if actionName == "get" {
			wantPath = "{workorderGuid}"
		}
		if action.RESTPath != wantPath {
			t.Errorf("%s REST path = %q, want %q", actionName, action.RESTPath, wantPath)
		}
		if len(action.Args) != 1 || action.Args[0].Name != "workorderGuid" || action.Args[0].Type != "uuid" {
			t.Errorf("%s args = %+v, want one workorderGuid uuid", actionName, action.Args)
		}
	}
}

// The API ignores unknown keys: --title (sent as "title") never renamed anything, and
// --from-json sent its file path as a "fromJson" field instead of the file contents.
func TestWorkorderUpdateFlagsReachTheModel(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}
	for _, action := range d.Actions {
		if action.Name != "update" {
			continue
		}
		seen := map[string]bool{}
		for _, f := range action.Flags {
			switch f.Name {
			case "title":
				if f.BodyName != "name" {
					t.Errorf("title BodyName = %q, want name", f.BodyName)
				}
			case "from-json":
				// Without this the file path itself was sent as a "fromJson" body field.
				if !f.RootJSONObjectFile || f.BodyName != "" {
					t.Errorf("from-json = %+v, want a root JSON object file", f)
				}
			}
			seen[f.Name] = true
		}
		if !seen["title"] || !seen["from-json"] {
			t.Fatalf("update flags = %v, want title and from-json", seen)
		}
		return
	}
	t.Fatal("expected update action")
}

func TestWorkorderCompleteUsesGuidOnlyStatusFreeContract(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}

	for i := range d.Actions {
		action := d.Actions[i]
		if action.Name != "complete" {
			continue
		}
		if action.ToolName != "UteamupWorkorderComplete" {
			t.Fatalf("complete tool = %q", action.ToolName)
		}
		if action.HTTPMethod != "POST" {
			t.Fatalf("complete method = %q, want POST", action.HTTPMethod)
		}
		if len(action.Args) != 1 || action.Args[0].Name != "workorderGuid" || action.Args[0].Type != "uuid" {
			t.Fatalf("complete args = %+v, want one workorderGuid uuid", action.Args)
		}
		if len(action.Flags) != 5 {
			t.Fatalf("complete flags = %+v, want exactly idempotency-key, completed-at, report-json, resolve-linked-alert and from-json", action.Flags)
		}
		for _, flag := range action.Flags {
			if flag.Name == "status" || flag.BodyName == "status" || flag.QueryName != "" {
				t.Fatalf("complete must not expose a caller-selected status or query flag: %+v", flag)
			}
			if flag.Required {
				t.Fatalf("complete flag --%s must stay optional so a bare complete is unchanged", flag.Name)
			}
			switch flag.Name {
			case "idempotency-key":
				if flag.HeaderName != "Idempotency-Key" || flag.Type != "non-empty-uuid" || flag.MirrorHeaderInBody {
					t.Fatalf("idempotency-key = %+v, want header-only non-empty GUID", flag)
				}
			case "completed-at":
				if flag.BodyName != "completedAt" || flag.Type != "string" || flag.HeaderName != "" {
					t.Fatalf("completed-at = %+v, want the independent actual completion body field", flag)
				}
			case "report-json":
				if !flag.JSONFile || flag.Type != "string" || flag.BodyName != "report" || flag.HeaderName != "" {
					t.Fatalf("report-json = %+v, want a JSON file sent as the report body field", flag)
				}
			case "resolve-linked-alert":
				if flag.BodyName != "resolveLinkedAlert" || flag.Type != "bool" || flag.Default != nil {
					t.Fatalf("resolve-linked-alert = %+v, want an opt-in body field that is absent by default", flag)
				}
			case "from-json":
				if !flag.RootJSONObjectFile || flag.Type != "string" || flag.BodyName != "" || flag.HeaderName != "" {
					t.Fatalf("from-json = %+v, want a root JSON object file carrying report and failure", flag)
				}
			default:
				t.Fatalf("unexpected complete flag --%s", flag.Name)
			}
		}
		return
	}

	t.Fatal("expected complete action")
}

func TestWorkorderCreateUsesOneGuidSafeIdempotentMCPContract(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}

	var create *Action
	for i := range d.Actions {
		action := &d.Actions[i]
		if action.Name == "create-by-guid" {
			t.Fatal("create-by-guid alias must be removed in favor of the canonical create action")
		}
		if action.Name == "create" {
			if create != nil {
				t.Fatal("expected exactly one create action")
			}
			create = action
		}
	}
	if create == nil {
		t.Fatal("expected create action")
	}
	if create.ToolName != "UteamupWorkorderCreate" {
		t.Fatalf("create tool = %q, want UteamupWorkorderCreate", create.ToolName)
	}
	if !create.MCPOnly {
		t.Fatal("create must call the scalar MCP contract instead of the multipart REST model")
	}
	if len(create.Args) != 0 {
		t.Fatalf("create args = %+v, want scalar named flags only", create.Args)
	}

	flags := make(map[string]FlagDef, len(create.Flags))
	for _, flag := range create.Flags {
		flags[flag.Name] = flag
	}
	for _, name := range []string{"title", "description", "entry-review", "idempotency-key"} {
		flag, ok := flags[name]
		if !ok || !flag.Required {
			t.Errorf("create flag --%s must exist and be required", name)
		}
	}
	for _, name := range []string{"asset-guid", "primary-assignee-guid"} {
		flag, ok := flags[name]
		if !ok || flag.Type != "uuid" || flag.Required {
			t.Errorf("create flag --%s = %+v, want optional uuid", name, flag)
		}
	}
	for _, legacy := range []string{"asset-id", "assigned-to", "from-json"} {
		if _, ok := flags[legacy]; ok {
			t.Errorf("legacy integer/model flag --%s must not be public", legacy)
		}
	}
	if priority := flags["priority"]; priority.Type != "int" || priority.Default != nil || priority.Required {
		t.Errorf("priority = %+v, want optional int with no client default", priority)
	}
}

func TestWorkorderSearchUsesBackendQueryParameter(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}

	for _, action := range d.Actions {
		if action.Name != "search" {
			continue
		}
		if len(action.Args) != 1 || action.Args[0].QueryName != "query" {
			t.Fatalf("search query mapping = %+v, want positional query -> query string field query", action.Args)
		}
		return
	}

	t.Fatal("expected workorder search action")
}

// --- Workorder Quick Close action ---

func TestWorkorderDomainHasQuickCloseAction(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}
	var a *Action
	for i := range d.Actions {
		if d.Actions[i].Name == "quick-close" {
			a = &d.Actions[i]
			break
		}
	}
	if a == nil {
		t.Fatal("expected quick-close action on the workorder domain")
	}
	if a.ToolName != "UteamupWorkorderQuickClose" {
		t.Errorf("quick-close: expected tool UteamupWorkorderQuickClose, got %q", a.ToolName)
	}
}

// The list action must expose the asset-guid filter (kebab → camelCase assetGuid)
// so `ut workorder list --asset-guid <guid>` scopes to one asset's work orders —
// the watch NFC → asset → its workorders flow.
func TestWorkorderListHasAssetGuidFlag(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}
	var list *Action
	for i := range d.Actions {
		if d.Actions[i].Name == "list" {
			list = &d.Actions[i]
			break
		}
	}
	if list == nil {
		t.Fatal("expected list action on the workorder domain")
	}

	var f *FlagDef
	for i := range list.Flags {
		if list.Flags[i].Name == "asset-guid" {
			f = &list.Flags[i]
			break
		}
	}
	if f == nil {
		t.Fatal("expected list action to carry the asset-guid flag")
	}
	if f.Type != "string" {
		t.Errorf("asset-guid: expected type string, got %q", f.Type)
	}
	if f.Required {
		t.Error("asset-guid must be optional (filter), not required")
	}
}

// Quick Close must carry ONE tenant-scoped target (template + asset) plus the
// resolution note. Losing any of these three required flags would ship a
// command that always errors server-side — test the contract.
func TestWorkorderQuickCloseRequiredFlags(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}
	var qc *Action
	for i := range d.Actions {
		if d.Actions[i].Name == "quick-close" {
			qc = &d.Actions[i]
			break
		}
	}
	if qc == nil {
		t.Fatal("expected quick-close action")
	}

	// Required flag names per the backend contract.
	required := map[string]bool{
		"template": false,
		"asset":    false,
		"note":     false,
	}
	for _, f := range qc.Flags {
		if _, ok := required[f.Name]; ok {
			if !f.Required {
				t.Errorf("flag --%s must be marked Required", f.Name)
			}
			required[f.Name] = true
		}
	}
	for name, seen := range required {
		if !seen {
			t.Errorf("missing required flag --%s", name)
		}
	}
}

// The idempotency-key, industry-code and performed-at flags are all optional
// by design. If they become required the CLI would force callers to generate
// a GUID themselves — which defeats the usability of the command.
func TestWorkorderQuickCloseOptionalFlagsAreNotRequired(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}
	var qc *Action
	for i := range d.Actions {
		if d.Actions[i].Name == "quick-close" {
			qc = &d.Actions[i]
			break
		}
	}
	if qc == nil {
		t.Fatal("expected quick-close action")
	}

	mustBeOptional := map[string]bool{
		"idempotency-key": true,
		"industry-code":   true,
		"performed-at":    true,
	}
	for _, f := range qc.Flags {
		if mustBeOptional[f.Name] && f.Required {
			t.Errorf("flag --%s must be optional", f.Name)
		}
	}
}

// Quick Close must never accept positional args — every identifier is a GUID
// and would be painful to position-order. If positional args are introduced
// later the help text and UX break.
func TestWorkorderQuickCloseHasNoPositionalArgs(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("expected workorder domain to be registered")
	}
	for _, a := range d.Actions {
		if a.Name != "quick-close" {
			continue
		}
		if len(a.Args) != 0 {
			t.Errorf("quick-close should take no positional args, got %d", len(a.Args))
		}
		return
	}
	t.Fatal("expected quick-close action on the workorder domain")
}

func TestCompleteAcceptsFailureInRootJson(t *testing.T) {
	const (
		workorderGUID  = "11111111-1111-4111-8111-111111111111"
		assetGUID      = "4b6d8f0a-2c4e-4a6b-8d0f-1a3c5e7a9b1d"
		idempotencyKey = "9e8d7c6b-5a4f-4e3d-8c2b-1a0f9e8d7c6b"
	)
	action := findDomainAction(t, "workorder", "complete")
	if !strings.Contains(action.Description, "failure") || !strings.Contains(action.Description, "--from-json") {
		t.Errorf("complete help = %q, want it to document failure in --from-json", action.Description)
	}

	payload := writeRegistryJSONFixture(t, `{
		"report": {"description": "Replaced the pump seal", "timeSpent": 2.5},
		"failure": {
			"assetGuids": ["`+assetGUID+`"],
			"failureDescription": "Seal leaked under load",
			"downtimeMinutes": 90,
			"isRepeatFailure": false
		}
	}`)
	requests, err := runRegisteredDomainCommand(t, "workorder",
		"complete", workorderGUID, "--from-json", payload, "--idempotency-key", idempotencyKey,
		"--completed-at", "2026-10-28T13:00:00Z",
	)
	if err != nil {
		t.Fatalf("complete error = %v", err)
	}
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(requests))
	}
	request := requests[0]
	wantPath := "/api/workorder/by-guid/" + workorderGUID + "/complete"
	if request.method != http.MethodPost || request.path != wantPath {
		t.Errorf("route = %s %s, want POST %s", request.method, request.path, wantPath)
	}
	if got := request.header.Get("Idempotency-Key"); got != idempotencyKey {
		t.Errorf("Idempotency-Key = %q, want %q", got, idempotencyKey)
	}
	wantBody := map[string]any{
		"completedAt": "2026-10-28T13:00:00Z",
		"report":      map[string]any{"description": "Replaced the pump seal", "timeSpent": 2.5},
		"failure": map[string]any{
			"assetGuids":         []any{assetGUID},
			"failureDescription": "Seal leaked under load",
			"downtimeMinutes":    float64(90),
			"isRepeatFailure":    false,
		},
	}
	if !reflect.DeepEqual(request.body, wantBody) {
		t.Errorf("body = %#v, want the unwrapped report and failure %#v", request.body, wantBody)
	}

	reportFile := writeRegistryJSONFixture(t, `{"description": "A second report"}`)
	requests, err = runRegisteredDomainCommand(t, "workorder",
		"complete", workorderGUID, "--report-json", reportFile, "--from-json", payload,
	)
	if err == nil || !strings.Contains(err.Error(), "report") || len(requests) != 0 {
		t.Errorf("report in both --report-json and --from-json: requests = %d, error = %v; want a local rejection",
			len(requests), err)
	}
}

func TestWorkorderDateCorrectionUsesTheExistingScopedUpdate(t *testing.T) {
	action := findDomainAction(t, "workorder", "update")
	flags := map[string]FlagDef{}
	for _, flag := range action.Flags {
		flags[flag.Name] = flag
	}
	if flags["completed-at"].BodyName != "completedAt" || flags["completion-correction-reason"].BodyName != "completionCorrectionReason" {
		t.Fatal("date correction must carry both actual instant and reason through the existing update")
	}
}

func TestWorkorderCorrectionFlagsReachTheExistingRESTBody(t *testing.T) {
	const guid = "11111111-1111-4111-8111-111111111111"
	requests, err := runRegisteredDomainCommand(t, "workorder", "update", guid,
		"--completed-at", "2026-10-28T13:00:00Z", "--completion-correction-reason", "Work happened last week")
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].method != http.MethodPut || requests[0].path != "/api/workorder/by-guid/"+guid {
		t.Fatalf("unexpected correction request: %+v", requests)
	}
	want := map[string]any{"completedAt": "2026-10-28T13:00:00Z", "completionCorrectionReason": "Work happened last week"}
	if !reflect.DeepEqual(requests[0].body, want) {
		t.Fatalf("correction body = %v, want %v", requests[0].body, want)
	}
}

// GET /api/workorder reads the search from nameFilter (or search). The flag was sent as
// searchTerm, which no controller parameter binds, so every `ut workorder list
// --search-term X` silently returned the unfiltered first page.
func TestWorkorderListSearchTermBindsToNameFilter(t *testing.T) {
	action := findDomainAction(t, "workorder", "list")
	flag := findFlag(action, "search-term")
	if flag == nil {
		t.Fatal("list must expose the --search-term filter")
	}
	if flag.BodyName != "nameFilter" || flag.Type != "string" || flag.Required || flag.Default != nil {
		t.Errorf("--search-term = %+v, want optional string sent as nameFilter with no default", *flag)
	}
	if action.HTTPMethod != "" || action.RESTPath != "" {
		t.Errorf("list route = method %q path %q, want the plain GET collection route", action.HTTPMethod, action.RESTPath)
	}
}
