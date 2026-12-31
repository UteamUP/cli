package registry

import (
	"slices"
	"testing"
)

const contractorInvoiceTestGUID = "3f2a9c1e-5b7d-4e8f-9a0b-1c2d3e4f5a6b"

func TestContractorInvoiceReadsUseTheContractRoutes(t *testing.T) {
	list, err := runCodingCommand(t, "invoice", "list", "--status", "Disputed", "--workorder", contractorInvoiceTestGUID,
		"--vendor", contractorInvoiceTestGUID, "--page", "2")
	if err != nil {
		t.Fatal(err)
	}
	if list.method != "GET" || list.path != "/api/contractor-invoices" {
		t.Fatalf("list request = %s %s", list.method, list.path)
	}
	for name, want := range map[string]string{"status": "Disputed", "workorderGuid": contractorInvoiceTestGUID,
		"vendorGuid": contractorInvoiceTestGUID, "page": "2", "pageSize": "50"} {
		if got := list.query.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	get, err := runCodingCommand(t, "invoice", "get", contractorInvoiceTestGUID)
	if err != nil {
		t.Fatal(err)
	}
	if get.method != "GET" || get.path != "/api/contractor-invoices/"+contractorInvoiceTestGUID {
		t.Fatalf("get request = %s %s", get.method, get.path)
	}

	for _, args := range [][]string{{"list", "--status", "Paid"}, {"list", "--workorder", "12"}, {"get", "12"}} {
		if request, err := runCodingCommand(t, "invoice", args...); err == nil || request != nil {
			t.Errorf("%v must be refused before a request", args)
		}
	}
}

// Accepting and disputing belong to a signed-in person, so no command may exist for it.
func TestContractorInvoiceHasOnlyReadActions(t *testing.T) {
	domain := findDomain("invoice")
	if domain == nil {
		t.Fatal("invoice domain is not registered")
	}
	var names []string
	for _, action := range domain.Actions {
		names = append(names, action.Name)
	}
	if !slices.Equal(names, []string{"list", "get"}) {
		t.Fatalf("invoice actions = %v", names)
	}
}

func TestContractCancelBySendsOnlyTheFiltersThatWereGiven(t *testing.T) {
	all, err := runCodingCommand(t, "contract", "cancel-by")
	if err != nil {
		t.Fatal(err)
	}
	if all.method != "GET" || all.path != "/api/contracts/cancel-by" || all.query.Has("withinDays") {
		t.Fatalf("request = %s %s %v", all.method, all.path, all.query)
	}
	soon, err := runCodingCommand(t, "contract", "cancel-by", "--within-days", "0", "--page-size", "10")
	if err != nil {
		t.Fatal(err)
	}
	if soon.query.Get("withinDays") != "0" || soon.query.Get("pageSize") != "10" || soon.query.Get("page") != "1" {
		t.Fatalf("query = %v", soon.query)
	}
}
