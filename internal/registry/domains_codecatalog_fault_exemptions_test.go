package registry

import (
	"net/http"
	"testing"
)

func TestCodecatalogFaultExemptionActionsMirrorTheBackendRoutes(t *testing.T) {
	domain := findDomain("codecatalog")
	if domain == nil {
		t.Fatal("expected codecatalog domain to be registered")
	}
	tests := []struct {
		action, tool, method, path string
		args                       map[string]any
	}{
		{"fault-exemption-list", "UteamupCodecatalogFaultExemptionList", "GET", "/api/codecatalog/fault-exemptions", nil},
		{"fault-exemption-add", "UteamupCodecatalogFaultExemptionAdd", "POST", "/api/codecatalog/fault-exemptions", nil},
		{"fault-exemption-remove", "UteamupCodecatalogFaultExemptionRemove", "DELETE", "/api/codecatalog/fault-exemptions/" + codingTestGUID,
			map[string]any{"exemptionGuid": codingTestGUID}},
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on codecatalog", test.action)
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

func TestCodecatalogFaultExemptionListSendsTheFiltersAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "codecatalog", "fault-exemption-list",
		"--coding-system-guid", timelineTestEventGUID, "--code-guid", codingTestGUID)
	if err != nil {
		t.Fatalf("fault-exemption-list: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/codecatalog/fault-exemptions" {
		t.Fatalf("request = %s %s, want GET /api/codecatalog/fault-exemptions", request.method, request.path)
	}
	if request.query.Get("codingSystemGuid") != timelineTestEventGUID || request.query.Get("codeGuid") != codingTestGUID {
		t.Errorf("query = %v, want codingSystemGuid and codeGuid", request.query)
	}
}

func TestCodecatalogFaultExemptionListWithoutFiltersSendsNoQuery(t *testing.T) {
	request, err := runCodingCommand(t, "codecatalog", "fault-exemption-list")
	if err != nil {
		t.Fatalf("fault-exemption-list: %v", err)
	}
	if len(request.query) != 0 {
		t.Errorf("query = %v, want none", request.query)
	}
}

func TestCodecatalogFaultExemptionAddSendsEveryFaultKind(t *testing.T) {
	for _, kind := range []string{"duplicate", "invalidFormat", "misplaced", "provisional"} {
		t.Run(kind, func(t *testing.T) {
			request, err := runCodingCommand(t, "codecatalog", "fault-exemption-add",
				"--code-guid", codingTestGUID, "--fault-kind", kind, "--reason", "Gamall kóði frá Landsvirkjun")
			if err != nil {
				t.Fatalf("fault-exemption-add: %v", err)
			}
			if request.method != http.MethodPost || request.path != "/api/codecatalog/fault-exemptions" {
				t.Fatalf("request = %s %s, want POST /api/codecatalog/fault-exemptions", request.method, request.path)
			}
			want := map[string]any{"codeGuid": codingTestGUID, "faultKind": kind, "reason": "Gamall kóði frá Landsvirkjun"}
			for key, value := range want {
				if request.body[key] != value {
					t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
				}
			}
		})
	}
}

func TestCodecatalogFaultExemptionRemoveSendsTheGuidInTheRouteOnly(t *testing.T) {
	request, err := runCodingCommand(t, "codecatalog", "fault-exemption-remove", "--guid", codingTestGUID)
	if err != nil {
		t.Fatalf("fault-exemption-remove: %v", err)
	}
	wantPath := "/api/codecatalog/fault-exemptions/" + codingTestGUID
	if request.method != http.MethodDelete || request.path != wantPath {
		t.Fatalf("request = %s %s, want DELETE %s", request.method, request.path, wantPath)
	}
	if len(request.body) != 0 || len(request.query) != 0 {
		t.Errorf("body = %#v query = %v, want neither", request.body, request.query)
	}
}

func TestCodecatalogFaultExemptionsRejectInvalidInputBeforeSending(t *testing.T) {
	cases := [][]string{
		{"fault-exemption-list", "--code-guid", "nope"},
		{"fault-exemption-list", "--coding-system-guid", "nope"},
		{"fault-exemption-add", "--fault-kind", "duplicate", "--reason", "x"},
		{"fault-exemption-add", "--code-guid", codingTestGUID, "--reason", "x"},
		{"fault-exemption-add", "--code-guid", codingTestGUID, "--fault-kind", "duplicate"},
		{"fault-exemption-add", "--code-guid", codingTestGUID, "--fault-kind", "duplicate", "--reason", " "},
		{"fault-exemption-add", "--code-guid", codingTestGUID, "--fault-kind", "Duplicate", "--reason", "x"},
		{"fault-exemption-add", "--code-guid", codingTestGUID, "--fault-kind", "orphan", "--reason", "x"},
		{"fault-exemption-add", "--code-guid", "00000000-0000-0000-0000-000000000000", "--fault-kind", "duplicate", "--reason", "x"},
		{"fault-exemption-remove"},
		{"fault-exemption-remove", "--guid", "nope"},
		{"fault-exemption-remove", "--guid", "../" + codingTestGUID},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "codecatalog", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}
