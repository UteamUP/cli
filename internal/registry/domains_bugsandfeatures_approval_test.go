package registry

import "testing"

// TestBugsAndFeaturesApprovalActions locks in the approve / deny / reset-approval /
// approval-history surface so a future refactor can't silently regress the route, method,
// body constants or the --auto flag mapping. The CLI must stay in lockstep with the
// backend `PATCH /api/bugsandfeatures/{guid}/approval` contract from UTE-2689 §3.
func TestBugsAndFeaturesApprovalActions(t *testing.T) {
	domain := findDomain("bugsandfeatures")
	if domain == nil {
		t.Fatal("bugsandfeatures domain not registered")
	}

	actions := map[string]*Action{}
	for i := range domain.Actions {
		actions[domain.Actions[i].Name] = &domain.Actions[i]
	}

	// approve → PATCH {externalGuid}/approval with approvalStatus=approved, manual.
	approve := actions["approve"]
	if approve == nil {
		t.Fatal("approve action not registered")
	}
	if approve.HTTPMethod != "PATCH" {
		t.Errorf("approve HTTPMethod = %q, want PATCH", approve.HTTPMethod)
	}
	if approve.RESTPath != "{externalGuid}/approval" {
		t.Errorf("approve RESTPath = %q, want {externalGuid}/approval", approve.RESTPath)
	}
	if approve.FixedBody["approvalStatus"] != "approved" {
		t.Errorf("approve approvalStatus = %v, want approved", approve.FixedBody["approvalStatus"])
	}
	if approve.FixedBody["isAutomatic"] != false {
		t.Errorf("approve isAutomatic = %v, want false", approve.FixedBody["isAutomatic"])
	}
	if len(approve.Args) != 1 || approve.Args[0].Name != "externalGuid" || !approve.Args[0].Required {
		t.Errorf("approve must take a required externalGuid arg: %+v", approve.Args)
	}

	// deny → PATCH {externalGuid}/approval, approvalStatus=denied, --reason required, --auto→isAutomatic.
	deny := actions["deny"]
	if deny == nil {
		t.Fatal("deny action not registered")
	}
	if deny.HTTPMethod != "PATCH" || deny.RESTPath != "{externalGuid}/approval" {
		t.Errorf("deny route = %s %s, want PATCH {externalGuid}/approval", deny.HTTPMethod, deny.RESTPath)
	}
	if deny.FixedBody["approvalStatus"] != "denied" {
		t.Errorf("deny approvalStatus = %v, want denied", deny.FixedBody["approvalStatus"])
	}
	var reason, auto *FlagDef
	for i := range deny.Flags {
		switch deny.Flags[i].Name {
		case "reason":
			reason = &deny.Flags[i]
		case "auto":
			auto = &deny.Flags[i]
		}
	}
	if reason == nil || !reason.Required || reason.Type != "string" {
		t.Errorf("deny --reason must be a required string flag: %+v", reason)
	}
	if auto == nil || auto.BodyName != "isAutomatic" || auto.Type != "bool" {
		t.Errorf("deny --auto must map to body field isAutomatic (bool): %+v", auto)
	}

	// reset-approval → PATCH {externalGuid}/approval with approvalStatus null.
	reset := actions["reset-approval"]
	if reset == nil {
		t.Fatal("reset-approval action not registered")
	}
	if reset.HTTPMethod != "PATCH" || reset.RESTPath != "{externalGuid}/approval" {
		t.Errorf("reset-approval route = %s %s, want PATCH {externalGuid}/approval", reset.HTTPMethod, reset.RESTPath)
	}
	if status, ok := reset.FixedBody["approvalStatus"]; !ok || status != nil {
		t.Errorf("reset-approval approvalStatus = %v, want nil (JSON null)", reset.FixedBody["approvalStatus"])
	}

	// approval-history → GET {externalGuid}/approval-history.
	history := actions["approval-history"]
	if history == nil {
		t.Fatal("approval-history action not registered")
	}
	if history.HTTPMethod != "GET" || history.RESTPath != "{externalGuid}/approval-history" {
		t.Errorf("approval-history route = %s %s, want GET {externalGuid}/approval-history", history.HTTPMethod, history.RESTPath)
	}

	// list must expose --approval (query approvalStatus, constrained values).
	list := actions["list"]
	if list == nil {
		t.Fatal("list action not registered")
	}
	var approval *FlagDef
	for i := range list.Flags {
		if list.Flags[i].Name == "approval" {
			approval = &list.Flags[i]
			break
		}
	}
	if approval == nil {
		t.Fatal("list --approval flag not declared")
	}
	if approval.QueryName != "approvalStatus" {
		t.Errorf("list --approval QueryName = %q, want approvalStatus", approval.QueryName)
	}
	want := []string{"pending", "approved", "autoApproved", "denied"}
	if len(approval.AllowedValues) != len(want) {
		t.Errorf("list --approval AllowedValues = %v, want %v", approval.AllowedValues, want)
	}
}
