package registry

import "testing"

func TestBillingCommerceDomainMirrorsProviderNeutralReadTools(t *testing.T) {
	domain := findDomainByName(t, "billing")

	if domain.APIPath != "/api/billing" {
		t.Fatalf("APIPath = %q, want /api/billing", domain.APIPath)
	}
	want := map[string]struct {
		tool string
		path string
	}{
		"missing":    {"UteamupServiceBillingMissing", "{runGuid}/missing"},
		"context":    {"UteamupBillingContextGet", "context"},
		"profile":    {"UteamupBillingProfileGet", "profile"},
		"catalog":    {"UteamupBillingCatalogList", "catalog"},
		"order":      {"UteamupBillingOrderGet", "orders/{orderGuid}"},
		"agreements": {"UteamupBillingAgreementsList", "agreements"},
		"invoices":   {"UteamupBillingInvoicesList", "invoices"},
		"invoice":    {"UteamupBillingInvoiceGet", "invoices/{invoiceGuid}"},
	}
	if len(domain.Actions) != len(want) {
		t.Fatalf("actions = %d, want %d", len(domain.Actions), len(want))
	}
	for _, action := range domain.Actions {
		expected, ok := want[action.Name]
		if !ok {
			t.Fatalf("unexpected action %q", action.Name)
		}
		if action.ToolName != expected.tool || action.RESTPath != expected.path {
			t.Fatalf("%s = (%q, %q), want (%q, %q)",
				action.Name, action.ToolName, action.RESTPath, expected.tool, expected.path)
		}
		if action.HTTPMethod != "GET" {
			t.Fatalf("%s method = %q, want GET", action.Name, action.HTTPMethod)
		}
	}
}

func TestBillingCommerceDomainUsesOnlyPublicGuidArguments(t *testing.T) {
	domain := findDomainByName(t, "billing")

	for _, action := range domain.Actions {
		for _, argument := range action.Args {
			want := "uuid"
			if action.Name == "missing" {
				want = "non-empty-uuid"
			}
			if argument.Type != want {
				t.Fatalf("%s argument %s type = %q, want %s",
					action.Name, argument.Name, argument.Type, want)
			}
			if argument.Name != "orderGuid" && argument.Name != "invoiceGuid" && !(action.Name == "missing" && argument.Name == "runGuid") {
				t.Fatalf("%s exposes unsupported identity argument %q", action.Name, argument.Name)
			}
		}
	}
}

func TestBillingMissingOnlyReadsOneOperationalDraft(t *testing.T) {
	const run = "3a7cb41a-9a0f-4bcb-88ec-3a63f8c6f74f"
	req, err := runRegisteredDomainCommand(t, "billing", "missing", run)
	if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/service-billing-runs/"+run+"/missing" ||
		len(req[0].body) != 0 || len(req[0].query) != 0 {
		t.Fatal("expected one service draft review and no change", err)
	}
	for _, args := range [][]string{{}, {"12"}, {emptyUUIDValue}, {run, run}, {run, "--approve"}} {
		req, err := runRegisteredDomainCommand(t, "billing", append([]string{"missing"}, args...)...)
		if err == nil || len(req) != 0 {
			t.Error("invalid draft selection or mutation reached the server")
		}
	}
}
