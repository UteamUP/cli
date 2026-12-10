package registry

import (
	"net/http"
	"testing"
)

func TestCodingGlossaryDomainMirrorsTheBackendTools(t *testing.T) {
	domain := findDomain("codingglossary")
	if domain == nil {
		t.Fatal("expected codingglossary domain to be registered")
	}
	if domain.APIPath != "/api/codingglossary" {
		t.Errorf("APIPath = %q, want /api/codingglossary", domain.APIPath)
	}
	if len(domain.Aliases) != 1 || domain.Aliases[0] != "glossary" {
		t.Errorf("Aliases = %v, want [glossary]", domain.Aliases)
	}
	tools := map[string]string{
		"list":   "UteamupCodingglossaryList",
		"create": "UteamupCodingglossaryCreate",
		"update": "UteamupCodingglossaryUpdate",
		"remove": "UteamupCodingglossaryRemove",
	}
	for name, tool := range tools {
		action := findAction(domain, name)
		if action == nil {
			t.Errorf("expected %q action on codingglossary", name)
			continue
		}
		if action.ToolName != tool {
			t.Errorf("%s ToolName = %q, want %q", name, action.ToolName, tool)
		}
		for _, arg := range action.Args {
			if arg.Type != "non-empty-uuid" {
				t.Errorf("%s arg %q type = %q, want non-empty-uuid (GUIDs only)", name, arg.Name, arg.Type)
			}
		}
	}
}

func TestCodingGlossaryListSendsTheSearchAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "codingglossary", "list", "--query", "pump")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/codingglossary" {
		t.Fatalf("request = %s %s, want GET /api/codingglossary", request.method, request.path)
	}
	if request.query.Get("query") != "pump" {
		t.Errorf("query = %v, want query=pump", request.query)
	}
}

func TestCodingGlossaryCreatePostsTermAndDefinition(t *testing.T) {
	request, err := runCodingCommand(t, "codingglossary", "create", "--term", "LAC", "--definition", "Feedwater pump system")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/codingglossary" {
		t.Fatalf("request = %s %s, want POST /api/codingglossary", request.method, request.path)
	}
	if request.body["term"] != "LAC" || request.body["definition"] != "Feedwater pump system" {
		t.Errorf("body = %v, want term LAC and its definition", request.body)
	}
}

func TestCodingGlossaryCreateRequiresTermAndDefinition(t *testing.T) {
	for _, args := range [][]string{
		{"create", "--term", "LAC"},
		{"create", "--definition", "Feedwater pump system"},
		{"create", "--term", " ", "--definition", "Feedwater pump system"},
	} {
		request, err := runCodingCommand(t, "codingglossary", args...)
		if err == nil {
			t.Fatalf("%v: expected a required-flag error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s without a term and definition", args, request.method, request.path)
		}
	}
}

func TestCodingGlossaryUpdatePutsToTheTermGuid(t *testing.T) {
	request, err := runCodingCommand(t, "codingglossary", "update", codingTestGUID,
		"--term", "LAC", "--definition", "Feedwater pumps")
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	want := "/api/codingglossary/" + codingTestGUID
	if request.method != http.MethodPut || request.path != want {
		t.Fatalf("request = %s %s, want PUT %s", request.method, request.path, want)
	}
	if _, leaked := request.body["externalGuid"]; leaked {
		t.Errorf("the route GUID must not be repeated in the body: %v", request.body)
	}
	if request.body["definition"] != "Feedwater pumps" {
		t.Errorf("body = %v, want the new definition", request.body)
	}
}

func TestCodingGlossaryRemoveDeletesTheTermGuid(t *testing.T) {
	request, err := runCodingCommand(t, "codingglossary", "remove", codingTestGUID)
	if err != nil {
		t.Fatalf("remove: %v", err)
	}
	want := "/api/codingglossary/" + codingTestGUID
	if request.method != http.MethodDelete || request.path != want {
		t.Fatalf("request = %s %s, want DELETE %s", request.method, request.path, want)
	}
	if len(request.query) != 0 {
		t.Errorf("remove leaked arguments into the query: %v", request.query)
	}
}

func TestCodingGlossaryRejectsANonGuidTerm(t *testing.T) {
	for _, args := range [][]string{
		{"remove", "12"},
		{"remove", "00000000-0000-0000-0000-000000000000"},
		{"update", "../../codecatalog", "--term", "LAC", "--definition", "x"},
	} {
		request, err := runCodingCommand(t, "codingglossary", args...)
		if err == nil {
			t.Fatalf("%v: expected a GUID validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s despite the invalid GUID", args, request.method, request.path)
		}
	}
}
