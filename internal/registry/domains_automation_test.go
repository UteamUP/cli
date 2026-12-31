package registry

import "testing"

func TestAutomationDomainTargetsRealControllers(t *testing.T) {
	t.Parallel()
	domain := findDomain("automation")
	if domain == nil {
		t.Fatal("automation domain is not registered")
	}
	if domain.APIPath != "/api/automation" {
		t.Fatalf("API path = %q, want /api/automation", domain.APIPath)
	}

	cases := []struct {
		action string
		method string
		args   map[string]any
		path   string
	}{
		{"list", "POST", nil, "/api/automation/search"},
		{"get", "GET", map[string]any{"externalGuid": "a1"}, "/api/automation/by-guid/a1"},
		{"workflow-publish", "POST", map[string]any{"externalGuid": "a1", "note": "v2"}, "/api/automation/by-guid/a1/publish"},
		{"workflow-validate", "POST", map[string]any{"externalGuid": "a1"}, "/api/automation/by-guid/a1/validate"},
		{"trigger", "POST", map[string]any{"externalGuid": "a1"}, "/api/automation/by-guid/a1/trigger"},
		{"runs", "POST", nil, "/api/automation/runs/search"},
		{"run-get", "GET", map[string]any{"runGuid": "r1"}, "/api/automation/runs/r1"},
		{"run-cancel", "POST", map[string]any{"runGuid": "r1"}, "/api/automation/runs/r1/cancel"},
		{"workflow-price", "GET", nil, "/api/automation/generate/price"},
		{"workflow-apply", "POST", map[string]any{"generationGuid": "g1"}, "/api/automation/from-generation/g1"},
		{"run-rerun", "POST", map[string]any{"runGuid": "r1", "stepGuid": "s1"}, "/api/automation/runs/r1/steps/s1/rerun"},
		{"workflow-diagnose", "GET", map[string]any{"externalGuid": "a1"}, "/api/automation/by-guid/a1/recovery"},
		{"workflow-approve-repair", "POST", map[string]any{"externalGuid": "a1", "recoveryGuid": "r1"}, "/api/automation/by-guid/a1/recovery/approve"},
		{"workflow-rollback-repair", "POST", map[string]any{"externalGuid": "a1", "recoveryGuid": "r1"}, "/api/automation/by-guid/a1/recovery/rollback"},
		{"run-stats", "GET", nil, "/api/automation/runs/stats"},
		{"catalog", "GET", nil, "/api/automation/catalog"},
		{"api-services", "GET", nil, "/api/automation/api-services"},
		{"http-step-test", "POST", nil, "/api/automation/http-step/test"},
		{"http-step-values", "POST", nil, "/api/automation/http-step/suggest-values"},
		{"pause", "POST", nil, "/api/automation/settings/pause"},
		{"approvals", "GET", nil, "/api/automation/approvals"},
		{"approval-get", "GET", map[string]any{"requestGuid": "x1"}, "/api/automation/approvals/x1"},
		{"approval-decide", "POST", map[string]any{"requestGuid": "x1", "approve": true}, "/api/automation/approvals/x1/decide"},
	}
	for _, tc := range cases {
		action := findAction(domain, tc.action)
		if action == nil {
			t.Fatalf("action %q is not registered", tc.action)
		}
		if action.HTTPMethod != tc.method {
			t.Fatalf("%s: method = %q, want %q", tc.action, action.HTTPMethod, tc.method)
		}
		path, _ := buildRESTPath(domain, *action, tc.args)
		if path != tc.path {
			t.Fatalf("%s: path = %q, want %q", tc.action, path, tc.path)
		}
	}
}

func TestAutomationDomainExposesNoIntegerIdentifiers(t *testing.T) {
	t.Parallel()
	domain := findDomain("automation")
	if domain == nil {
		t.Fatal("automation domain is not registered")
	}
	for _, action := range domain.Actions {
		for _, arg := range action.Args {
			if arg.Name == "id" || arg.Name == "automationId" || arg.Name == "runId" {
				t.Fatalf("%s exposes integer identifier %q", action.Name, arg.Name)
			}
		}
	}
}

func TestAutomationApprovalGetUsesOneRequestGuid(t *testing.T) {
	action := findDomainAction(t, "automation", "approval-get")
	if action.ToolName != "UteamupAutomationApprovalGet" || !action.RejectExtraArgs ||
		len(action.Args) != 1 || action.Args[0].Name != "requestGuid" ||
		action.Args[0].Type != "non-empty-uuid" || !action.Args[0].Required {
		t.Fatalf("approval-get must take one request GUID, got %+v", action)
	}
}

func TestAutomationHTTPStepActionsMatchTheMCPTools(t *testing.T) {
	fields := map[string]map[string]string{
		"api-services":     {},
		"http-step-test":   {"config-file": "config", "inputs-file": "inputs"},
		"http-step-values": {"sample-response": ""},
	}
	tools := map[string]string{"api-services": "UteamupAutomationApiServicesList",
		"http-step-test": "UteamupAutomationHttpStepTest", "http-step-values": "UteamupAutomationHttpStepValues"}
	for name, flags := range fields {
		action := findDomainAction(t, "automation", name)
		if action.ToolName != tools[name] || !action.RejectExtraArgs || len(action.Args) != 0 || len(action.Flags) != len(flags) {
			t.Fatalf("%s: got %+v", name, action)
		}
		for _, flag := range action.Flags {
			// No flag may confirm a real send or carry a service key.
			if body, known := flags[flag.Name]; !known || flag.BodyName != body {
				t.Errorf("%s: unexpected flag %+v", name, flag)
			}
		}
	}
}
