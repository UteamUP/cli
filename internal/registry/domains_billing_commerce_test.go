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
		"missing":       {"UteamupServiceBillingMissing", "{runGuid}/missing"},
		"missing-notes": {"UteamupServiceBillingMissingNotes", "{runGuid}/missing/notes"},
		"context":       {"UteamupBillingContextGet", "context"},
		"profile":       {"UteamupBillingProfileGet", "profile"},
		"catalog":       {"UteamupBillingCatalogList", "catalog"},
		"order":         {"UteamupBillingOrderGet", "orders/{orderGuid}"},
		"agreements":    {"UteamupBillingAgreementsList", "agreements"},
		"invoices":      {"UteamupBillingInvoicesList", "invoices"},
		"invoice":       {"UteamupBillingInvoiceGet", "invoices/{invoiceGuid}"},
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
		method := "GET"
		if action.Name == "missing-notes" {
			method = "POST"
		}
		if action.HTTPMethod != method {
			t.Fatalf("%s method = %q, want %s", action.Name, action.HTTPMethod, method)
		}
	}
}

func TestBillingCommerceDomainUsesOnlyPublicGuidArguments(t *testing.T) {
	domain := findDomainByName(t, "billing")

	for _, action := range domain.Actions {
		for _, argument := range action.Args {
			want := "uuid"
			draft := action.Name == "missing" || action.Name == "missing-notes"
			if draft {
				want = "non-empty-uuid"
			}
			if argument.Type != want {
				t.Fatalf("%s argument %s type = %q, want %s",
					action.Name, argument.Name, argument.Type, want)
			}
			if argument.Name != "orderGuid" && argument.Name != "invoiceGuid" && !(draft && argument.Name == "runGuid") {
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

func TestBillingMissingNotesShowsThePriceBeforeAnythingIsAccepted(t *testing.T) {
	const run = "3a7cb41a-9a0f-4bcb-88ec-3a63f8c6f74f"
	const path = "/api/service-billing-runs/" + run + "/missing/notes"
	req, err := runRegisteredDomainCommand(t, "billing", "missing-notes", run)
	if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != path {
		t.Fatal("expected one price request", err)
	}
	if _, sent := req[0].body["acceptedCredits"]; sent {
		t.Fatal("a price was accepted without the person saying so")
	}
	req, err = runRegisteredDomainCommand(t, "billing", "missing-notes", run, "--accepted-credits", "3")
	if err != nil || len(req) != 1 || req[0].path != path || req[0].body["acceptedCredits"] != float64(3) {
		t.Fatal("expected the accepted price to be sent", err)
	}
	for _, args := range [][]string{{}, {"12"}, {emptyUUIDValue}, {run, run}, {run, "--accepted-credits", "many"}} {
		req, err := runRegisteredDomainCommand(t, "billing", append([]string{"missing-notes"}, args...)...)
		if err == nil || len(req) != 0 {
			t.Error("invalid draft selection or price reached the server")
		}
	}
}
