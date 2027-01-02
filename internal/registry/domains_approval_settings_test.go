package registry

import "testing"

func TestStockOwnerExceptionIsReadOnlyInTheCLI(t *testing.T) {
	requests, err := runRegisteredDomainCommand(t, "approval-settings", "stock-owner")
	if err != nil || len(requests) != 1 || requests[0].method != "GET" || requests[0].path != "/api/tenant-approval-settings/stock-owner" {
		t.Fatalf("requests=%+v err=%v", requests, err)
	}
	for _, action := range findDomain("approval-settings").Actions {
		if action.RESTPath == "stock-owner" && action.HTTPMethod != "GET" {
			t.Fatalf("%s can change the owner exception", action.Name)
		}
	}
}
