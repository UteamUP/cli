package registry

import (
	"net/http"
	"strings"
	"testing"
)

func TestITManagementSecurityClockActionsRegistered(t *testing.T) {
	domain := findDomain("itmanagement")
	if domain == nil {
		t.Fatal("expected itmanagement domain to be registered")
	}

	guid := "11111111-1111-1111-1111-111111111111"
	req, err := runCodingCommand(t, "itmanagement", "clocks")
	if err != nil {
		t.Fatalf("itmanagement clocks failed: %v", err)
	}
	if req.method != http.MethodGet || req.path != "/api/itmanagement/security/clocks" {
		t.Fatalf("clocks = %s %s, want GET /api/itmanagement/security/clocks", req.method, req.path)
	}

	req, err = runCodingCommand(t, "itmanagement", "incident-clock", guid)
	if err != nil {
		t.Fatalf("itmanagement incident-clock failed: %v", err)
	}
	if req.method != http.MethodGet || req.path != "/api/itmanagement/security/incidents/"+guid+"/clock" {
		t.Fatalf("incident-clock = %s %s, want GET /api/itmanagement/security/incidents/%s/clock", req.method, req.path, guid)
	}

	if _, err := runCodingCommand(t, "itmanagement", "incident-clock", "not-a-guid"); err == nil {
		t.Fatal("expected error for invalid incidentGuid")
	}
}

func TestSBOMAffectedAction(t *testing.T) {
	domain := findDomain("sbom")
	if domain == nil {
		t.Fatal("expected sbom domain to be registered")
	}

	req, err := runCodingCommand(t, "sbom", "affected", "--cve-id", "CVE-2024-1234", "--page", "2", "--page-size", "25")
	if err != nil {
		t.Fatalf("sbom affected --cve-id failed: %v", err)
	}
	if req.method != http.MethodGet || req.path != "/api/itmanagement/security/affected" {
		t.Fatalf("sbom affected = %s %s, want GET /api/itmanagement/security/affected", req.method, req.path)
	}
	if req.query.Get("cveId") != "CVE-2024-1234" || req.query.Get("page") != "2" || req.query.Get("pageSize") != "25" {
		t.Fatalf("unexpected query params: %v", req.query)
	}

	guid := "22222222-2222-2222-2222-222222222222"
	req, err = runCodingCommand(t, "sbom", "affected", "--part-guid", guid)
	if err != nil {
		t.Fatalf("sbom affected --part-guid failed: %v", err)
	}
	if req.query.Get("partGuid") != guid {
		t.Fatalf("partGuid = %q, want %q", req.query.Get("partGuid"), guid)
	}
}

func TestSBOMAffectedPositionalTargetAndExclusiveInput(t *testing.T) {
	guid := "22222222-2222-2222-2222-222222222222"
	for target, field := range map[string]string{"cve-2024-1234": "cveId", guid: "partGuid"} {
		req, err := runCodingCommand(t, "sbom", "affected", target)
		if err != nil {
			t.Fatalf("sbom affected %s failed: %v", target, err)
		}
		if got := req.query.Get(field); !strings.EqualFold(got, target) {
			t.Fatalf("%s = %q, want %q", field, got, target)
		}
		if req.query.Has("target") || req.query.Has("cveId") == req.query.Has("partGuid") {
			t.Fatalf("query must carry exactly one selector: %v", req.query)
		}
		if req.query.Get("page") != "1" || req.query.Get("pageSize") != "50" {
			t.Fatalf("unexpected default paging: %v", req.query)
		}
	}

	for name, args := range map[string][]string{
		"no selector":      {},
		"both flags":       {"--cve-id", "CVE-2024-1234", "--part-guid", guid},
		"target plus flag": {"CVE-2024-1234", "--part-guid", guid},
		"invalid target":   {"openssl"},
		"invalid cve":      {"--cve-id", "CVE-24-1"},
		"invalid part":     {"--part-guid", "42"},
		"empty part":       {"00000000-0000-0000-0000-000000000000"},
		"page zero":        {"CVE-2024-1234", "--page", "0"},
		"extra argument":   {"CVE-2024-1234", guid},
	} {
		req, err := runCodingCommand(t, "sbom", append([]string{"affected"}, args...)...)
		if err == nil || req != nil {
			t.Errorf("%s: expected an error before any request, got request %v, error %v", name, req, err)
		}
	}
}

func TestITSecurityReadToolsUseTheMCPWireNamesAndNeverWrite(t *testing.T) {
	want := map[string]string{
		"clocks":         "uteamup_it_management_incident_clocks_list",
		"incident-clock": "uteamup_it_management_incident_clock_get",
		"affected":       "uteamup_it_management_security_affected",
	}
	for _, name := range []string{"itmanagement", "sbom"} {
		for _, action := range findDomain(name).Actions {
			tool, ok := want[action.Name]
			if !ok {
				if strings.Contains(action.RESTPath, "clock") {
					t.Errorf("unexpected clock action %s", action.Name)
				}
				continue
			}
			if action.ToolName != tool || action.HTTPMethod != http.MethodGet {
				t.Errorf("%s = %s %s, want GET %s", action.Name, action.HTTPMethod, action.ToolName, tool)
			}
			delete(want, action.Name)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing actions: %v", want)
	}
}
