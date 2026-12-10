package registry

import (
	"net/http"
	"testing"
)

func findLabourRateDomain(t *testing.T) *Domain {
	t.Helper()
	for _, domain := range DefaultRegistry.Domains() {
		if domain.Name == "labour-rate" {
			return domain
		}
	}
	t.Fatal("labour-rate domain is not registered")
	return nil
}

func TestLabourRateDomainUsesGuidFirstRoutes(t *testing.T) {
	domain := findLabourRateDomain(t)
	if domain.APIPath != "/api/labourrate" {
		t.Fatalf("APIPath = %q, want /api/labourrate", domain.APIPath)
	}

	expected := map[string]struct {
		method   string
		path     string
		guidName string
	}{
		"list-rules":      {method: "GET", path: "rules"},
		"create-rule":     {method: "POST", path: "rules"},
		"update-rule":     {method: "PUT", path: "rules/{ruleGuid}", guidName: "ruleGuid"},
		"delete-rule":     {method: "DELETE", path: "rules/{ruleGuid}", guidName: "ruleGuid"},
		"list-modifiers":  {method: "GET", path: "modifiers"},
		"create-modifier": {method: "POST", path: "modifiers"},
		"update-modifier": {
			method: "PUT", path: "modifiers/{modifierGuid}", guidName: "modifierGuid",
		},
		"delete-modifier": {
			method: "DELETE", path: "modifiers/{modifierGuid}", guidName: "modifierGuid",
		},
	}

	if len(domain.Actions) != len(expected) {
		t.Fatalf("action count = %d, want %d", len(domain.Actions), len(expected))
	}

	for _, action := range domain.Actions {
		want, ok := expected[action.Name]
		if !ok {
			t.Fatalf("unexpected labour-rate action %q", action.Name)
		}
		if action.HTTPMethod != want.method || action.RESTPath != want.path {
			t.Errorf(
				"%s route = %s %s, want %s %s",
				action.Name,
				action.HTTPMethod,
				action.RESTPath,
				want.method,
				want.path,
			)
		}
		if want.guidName == "" {
			continue
		}
		if len(action.Args) != 1 {
			t.Fatalf("%s args = %+v, want one GUID arg", action.Name, action.Args)
		}
		arg := action.Args[0]
		if arg.Name != want.guidName || arg.Type != "string" || !arg.Required {
			t.Errorf("%s GUID arg = %+v", action.Name, arg)
		}
	}
}

func TestLabourRateDomainDoesNotExposeIntegerIdArguments(t *testing.T) {
	domain := findLabourRateDomain(t)

	for _, action := range domain.Actions {
		for _, arg := range action.Args {
			if arg.Name == "id" || arg.Type == "int" {
				t.Errorf("%s exposes legacy integer argument %+v", action.Name, arg)
			}
		}
	}
}

// Bug 1cdcc88e: neither domain declared an APIPath, so buildRESTPath derived the SINGULAR
// "/api/contract" and "/api/warranty" from the domain name. The backing controllers are
// [Route("api/[controller]")] on ContractsController / WarrantiesController, i.e. the PLURAL
// "/api/contracts" and "/api/warranties", so every command on both domains returned 404.
func TestContractAndWarrantyDomainsUsePluralControllerPaths(t *testing.T) {
	want := map[string]string{
		"contract": "/api/contracts",
		"warranty": "/api/warranties",
	}

	for name, wantPath := range want {
		var domain *Domain
		for _, d := range DefaultRegistry.Domains() {
			if d.Name == name {
				domain = d
				break
			}
		}
		if domain == nil {
			t.Fatalf("expected %q domain to be registered", name)
		}
		if domain.APIPath != wantPath {
			t.Errorf("%s APIPath = %q, want %q (an empty APIPath derives the singular path and 404s)",
				name, domain.APIPath, wantPath)
		}

		var listForEntity *Action
		for i := range domain.Actions {
			if domain.Actions[i].Name == "list-for-entity" {
				listForEntity = &domain.Actions[i]
				break
			}
		}
		if listForEntity == nil {
			t.Fatalf("%s is missing list-for-entity", name)
		}
		if listForEntity.RESTPath != "{entityType}/by-guid/{entityGuid}" || listForEntity.HTTPMethod != "GET" {
			t.Errorf("%s list-for-entity = %s %s", name, listForEntity.HTTPMethod, listForEntity.RESTPath)
		}
	}
}

// The contract get, update and delete commands address a contract by public GUID through the
// by-guid routes, never the obsolete integer routes.
func TestContractDomainAddressesRecordsByPublicGuid(t *testing.T) {
	var domain *Domain
	for _, d := range DefaultRegistry.Domains() {
		if d.Name == "contract" {
			domain = d
			break
		}
	}
	if domain == nil {
		t.Fatal("expected the contract domain to be registered")
	}

	want := map[string]struct{ method, tool string }{
		"get":    {"GET", "UteamupContractGetByGuid"},
		"update": {"PUT", "UteamupContractUpdateByGuid"},
		"delete": {"DELETE", "UteamupContractDeleteByGuid"},
	}
	for _, action := range domain.Actions {
		for _, arg := range action.Args {
			if arg.Name == "id" || arg.Type == "int" {
				t.Errorf("%s exposes legacy integer argument %+v", action.Name, arg)
			}
		}
		expected, ok := want[action.Name]
		if !ok {
			continue
		}
		delete(want, action.Name)
		if action.HTTPMethod != expected.method || action.RESTPath != "by-guid/{contractGuid}" || action.ToolName != expected.tool {
			t.Errorf("%s = %s %s (%s), want %s by-guid/{contractGuid} (%s)",
				action.Name, action.HTTPMethod, action.RESTPath, action.ToolName, expected.method, expected.tool)
		}
		if len(action.Args) != 1 || action.Args[0].Name != "contractGuid" || !action.Args[0].Required {
			t.Errorf("%s args = %+v, want one required contractGuid", action.Name, action.Args)
		}
	}
	for name := range want {
		t.Errorf("contract domain is missing the %s action", name)
	}
}

// ContractsController binds [FromForm] models: a JSON body binds nothing and the API answers
// "Title is required", so create and update must send form fields.
func TestContractCreateAndUpdateSendFormData(t *testing.T) {
	for _, d := range DefaultRegistry.Domains() {
		if d.Name != "contract" {
			continue
		}
		for _, action := range d.Actions {
			wantForm := action.Name == "create" || action.Name == "update"
			if action.FormBody != wantForm {
				t.Errorf("%s FormBody = %v, want %v", action.Name, action.FormBody, wantForm)
			}
		}
		return
	}
	t.Fatal("expected the contract domain to be registered")
}

// A home lists its insurance policies with GET /api/contracts?type=insurance; the type is a fixed
// set so a free value cannot reshape the query, and the tenant comes from the session.
func TestContractListByTypeFiltersOnTheContractsRoot(t *testing.T) {
	d := findDomain("contract")
	if d == nil {
		t.Fatal("expected the contract domain to be registered")
	}
	action := findAction(d, "list-by-type")
	if action == nil {
		t.Fatal("contract domain is missing list-by-type")
	}
	if action.HTTPMethod != "GET" || !action.UseDomainBasePath || action.ToolName != "uteamup_contract_list_by_type" {
		t.Errorf("list-by-type = %s (base %v) via %s", action.HTTPMethod, action.UseDomainBasePath, action.ToolName)
	}
	if path, _ := buildRESTPath(d, *action, map[string]any{}); path != "/api/contracts" {
		t.Errorf("list-by-type path = %q, want /api/contracts", path)
	}
	flags := flagsToMap(action.Flags)
	typeFlag := flags["type"]
	if typeFlag.QueryName != "type" || !typeFlag.Required || !containsExact(typeFlag.AllowedValues, "insurance") {
		t.Errorf("--type must be a required query value that allows insurance, got %+v", typeFlag)
	}
	if containsExact(typeFlag.AllowedValues, "7") {
		t.Error("--type must take names, not enum numbers")
	}
	if flags["archived"].QueryName != "archived" || len(flags) != 2 {
		t.Errorf("list-by-type flags = %+v, want only --type and --archived", flags)
	}
}

func TestContractListByTypeSendsTheTypeAsQuery(t *testing.T) {
	factory, logger := associationTestFactory(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/contracts" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if r.URL.Query().Get("type") != "insurance" || r.URL.Query().Get("archived") != "true" {
			t.Errorf("query = %s, want type=insurance and archived=true", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	})
	format := "json"
	d := findDomain("contract")
	command := buildActionCommand(d, *findAction(d, "list-by-type"), factory, logger, &format, nil)
	command.SetArgs([]string{"--type", "insurance", "--archived"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
}

func TestContractListByTypeRejectsAnUnknownType(t *testing.T) {
	factory, logger := associationTestFactory(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("no request may be sent, got %s %s", r.Method, r.URL.Path)
	})
	format := "json"
	d := findDomain("contract")
	command := buildActionCommand(d, *findAction(d, "list-by-type"), factory, logger, &format, nil)
	command.SilenceUsage = true
	command.SilenceErrors = true
	command.SetArgs([]string{"--type", "policy"})
	if err := command.Execute(); err == nil {
		t.Fatal("expected an unknown type to be refused")
	}
}
