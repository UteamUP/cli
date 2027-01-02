package registry

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	clierrors "github.com/uteamup/cli/internal/errors"
)

const (
	packTestOrder = "ca9cc908-c97f-4cdc-99e5-46c1be759e8d"
	packTestStock = "6b0f6f0e-9a3e-4b55-9a53-0c4a1f0c7f11"
	packTestItem  = "f2b7a2de-6f0c-4c4a-8c39-5a5a2f4b9d10"
	packTestUnit  = "0d9a5c1e-4a55-4a53-8f0e-2f6b7c1d3e21"
)

func packTakeArgs(extra ...string) []string {
	return append([]string{"workorder-take", packTestOrder, "--stock-item-guid", packTestStock, "--item-guid", packTestItem}, extra...)
}

func packReturnArgs(extra ...string) []string {
	return append([]string{"workorder-return", packTestOrder, "--stock-take-item-guid", packTestItem, "--stock-item-guid", packTestStock}, extra...)
}

func TestWorkorderPackUsesContract(t *testing.T) {
	stockPath := "/api/stock/workorder/" + packTestOrder
	for _, test := range []struct {
		domain       string
		args         []string
		method, path string
		query        map[string][]string
		body         map[string]any
	}{
		{"workorder", []string{"pack", packTestOrder}, "GET", "/api/workorder/" + packTestOrder + "/pack", nil, nil},
		{"workorder", []string{"readiness"}, "GET", "/api/workorder/readiness", map[string][]string{"page": {"1"}, "pageSize": {"25"}}, nil},
		{"workorder", []string{"readiness", "--reason", "part", "--from-utc", "2027-01-04T00:00:00Z", "--to-utc", "2027-01-11T00:00:00Z", "--page", "2", "--page-size", "100"},
			"GET", "/api/workorder/readiness", map[string][]string{"reason": {"part"}, "fromUtc": {"2027-01-04T00:00:00Z"}, "toUtc": {"2027-01-11T00:00:00Z"}, "page": {"2"}, "pageSize": {"100"}}, nil},
		{"stock", packTakeArgs("--item-type", "Part", "--quantity", "2.5", "--reason", "Pump seal"), "POST", stockPath + "/take-stock", nil,
			map[string]any{"stockItemGuid": packTestStock, "itemGuid": packTestItem, "itemType": "Part", "quantity": 2.5, "reason": "Pump seal"}},
		{"stock", packTakeArgs("--item-type", "Tool", "--quantity", "1", "--unit-guid", packTestUnit, "--reason", "Torque"), "POST", stockPath + "/take-stock", nil,
			map[string]any{"stockItemGuid": packTestStock, "itemGuid": packTestItem, "itemType": "Tool", "quantity": 1.0, "unitGuid": packTestUnit, "reason": "Torque"}},
		{"stock", packReturnArgs("--quantity", "0.5", "--reason", "Unused"), "POST", stockPath + "/return-stock", nil,
			map[string]any{"stockTakeItemGuid": packTestItem, "stockItemGuid": packTestStock, "quantity": 0.5, "reason": "Unused"}},
	} {
		requests, err := runRegisteredDomainCommand(t, test.domain, test.args...)
		if err != nil || len(requests) != 1 {
			t.Errorf("%v: %d requests, error %v", test.args, len(requests), err)
			continue
		}
		got := requests[0]
		if got.method != test.method || !strings.EqualFold(got.path, test.path) || !reflect.DeepEqual(got.body, test.body) ||
			(len(got.query) != 0 || len(test.query) != 0) && !reflect.DeepEqual(map[string][]string(got.query), test.query) {
			t.Errorf("%v sent %s %s query=%v body=%v", test.args, got.method, got.path, got.query, got.body)
		}
	}
}

func TestWorkorderPackRejectsInvalidInputBeforeRequest(t *testing.T) {
	for _, test := range []struct {
		domain string
		args   []string
	}{
		{"workorder", []string{"pack"}},
		{"workorder", []string{"pack", "42"}},
		{"workorder", []string{"pack", emptyUUIDValue}},
		{"workorder", []string{"readiness", "extra"}},
		{"workorder", []string{"readiness", "--reason", "closed"}},
		{"workorder", []string{"readiness", "--reason", "sparePart"}},
		{"workorder", []string{"readiness", "--page", "0"}},
		{"workorder", []string{"readiness", "--page-size", "101"}},
		{"workorder", []string{"readiness", "--from-utc", "2027-01-04"}},
		{"workorder", []string{"readiness", "--to-utc", "2027-01-04T00:00:00+02:00"}},
		{"workorder", []string{"readiness", "--from-utc", "2027-01-04T00:00:00Z", "--to-utc", "2027-01-04T00:00:00Z"}},
		{"stock", packTakeArgs("--item-type", "part", "--quantity", "1", "--reason", "x")},
		{"stock", packTakeArgs("--item-type", "Part", "--quantity", "0", "--reason", "x")},
		{"stock", packTakeArgs("--item-type", "Part", "--quantity", "1")},
		{"stock", packTakeArgs("--item-type", "Part", "--quantity", "1", "--reason", strings.Repeat("a", 1001))},
		{"stock", packTakeArgs("--item-type", "Tool", "--quantity", "2", "--unit-guid", packTestUnit, "--reason", "x")},
		{"stock", packReturnArgs()},
		{"stock", packReturnArgs("--quantity", "-1")},
	} {
		requests, err := runRegisteredDomainCommand(t, test.domain, test.args...)
		if err == nil || len(requests) != 0 {
			t.Errorf("%v: %d requests, error %v", test.args, len(requests), err)
		}
	}
}

func TestWorkorderReadinessLeavesWaitingToItsOwnGroup(t *testing.T) {
	for _, action := range findDomain("workorder").Actions {
		if action.Group == "" && action.Name == "waiting" {
			t.Fatal("waiting belongs to the waiting list, set and resolve group")
		}
	}
}

func TestReadinessErrorNeverReadsAsReady(t *testing.T) {
	action := workorderReadiness()
	refreshing := clierrors.NewAPIError(503, "503 Service Unavailable", `{"code":"readiness_refreshing"}`)
	got := explainReadinessError(action, refreshing)
	if !strings.Contains(got.Error(), "no work order is confirmed ready") || !errors.Is(got, refreshing) {
		t.Fatalf("unclear refreshing error: %v", got)
	}
	denied := clierrors.NewAPIError(403, "403 Forbidden", "")
	if got := explainReadinessError(action, denied); got != error(denied) {
		t.Fatalf("denial changed: %v", got)
	}
	if got := explainReadinessError(workorderPack(), refreshing); got != error(refreshing) {
		t.Fatalf("other action changed: %v", got)
	}
}

const packTestJSON = `{"workorderGuid":"` + packTestOrder + `","name":"Replace\u001b[31m seal","startDate":"2027-01-04T08:00:00Z","state":"missing","readyFromUtc":null,
"version":"v1","boxCode":"` + packTestOrder + `","reasons":[
{"reason":"part","owner":"inventory","nextStep":"receiveOrder","sourceGuid":"` + packTestUnit + `","expectedAtUtc":"2027-01-05T00:00:00Z","missingQuantity":2.50,"itemName":"Seal"},
{"reason":"future","owner":"robot","nextStep":"askRobot","sourceGuid":null,"expectedAtUtc":null,"missingQuantity":null},
{"reason":"hold","owner":"","nextStep":""}],
"pickList":[{"stockGuid":"` + packTestUnit + `","stockItemGuid":"` + packTestStock + `","name":"Wrench","binCode":"A-12","quantity":1,"kind":"tool","itemGuid":"` + packTestItem + `","trackingMode":"Serialized","unitGuid":"` + packTestUnit + `"},
{"stockGuid":"` + packTestUnit + `","stockItemGuid":"` + packTestStock + `","name":"Grease","binCode":null,"quantity":0.25,"kind":"chemical","itemGuid":"` + packTestItem + `","trackingMode":"Quantity"}]}`

func TestFormatWorkorderPack(t *testing.T) {
	got, err := formatWorkorderPack(json.RawMessage(packTestJSON))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Planning:   Not ready (planning status only; does not authorize safety)", "Safety:     Unconfirmed", "Box code:   " + packTestOrder, "Part: Seal (2.50 missing)", "Next step: Receive the order",
		"Owner:     Inventory", "Expected:  2027-01-05T00:00:00Z", "Source:    " + packTestUnit,
		"- future", "Next step: askRobot", "Owner:     robot", "Next step: Open the work order", "Owner:     Not set",
		"1 x Wrench, bin A-12 (tool, Serialized)", "Unit:       " + packTestUnit, "0.25 x Grease, no bin (chemical, Quantity)",
		"Stock item: " + packTestStock, "ut stock workorder-take",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "\x1b") {
		t.Error("terminal control characters must be escaped")
	}
	if _, err := formatWorkorderPack(json.RawMessage(`{}`)); err == nil {
		t.Error("an empty response must not be formatted as a pack")
	}
}

func TestFormatWorkorderReadiness(t *testing.T) {
	got, err := formatWorkorderReadiness(json.RawMessage(`{"items":[` + packTestJSON + `],"page":2,"pageSize":25,"totalCount":26}`))
	if err != nil || !strings.HasPrefix(got, "26 waiting, page 2 (25 per page)\n") || !strings.Contains(got, "Receive the order") {
		t.Errorf("got %q, error %v", got, err)
	}
	got, err = formatWorkorderReadiness(json.RawMessage(`{"items":[],"page":1,"pageSize":25,"totalCount":0}`))
	if err != nil || !strings.HasPrefix(got, "No open work order") {
		t.Errorf("empty page: %q, error %v", got, err)
	}
	if _, err := formatWorkorderReadiness(json.RawMessage(`{}`)); err == nil {
		t.Error("a response without items must not read as nothing waiting")
	}
}

func TestPackStateOnlyConfirmsReadyWhenTheServerDoes(t *testing.T) {
	for want, pack := range map[string]packView{
		"Ready":                           {State: "ready"},
		"Ready from 2027-01-05T00:00:00Z": {State: "readyFrom", ReadyFromUtc: "2027-01-05T00:00:00Z"},
		"Ready later, time not known":     {State: "readyFrom"},
		"Not ready":                       {State: "missing"},
		"Unknown, not confirmed ready":    {State: "other"},
	} {
		if got := packState(pack); got != want {
			t.Errorf("%q: got %q, want %q", pack.State, got, want)
		}
	}
}

func TestPackSafetyStatus(t *testing.T) {
	for status, want := range map[string]string{
		"confirmed": "Confirmed",
		"missing":   "Missing (not confirmed)",
		"unknown":   "Unconfirmed",
		"":          "Unconfirmed",
		"pending":   "Unconfirmed (pending)",
	} {
		if got := packSafetyStatus(status); got != want {
			t.Errorf("%q: got %q, want %q", status, got, want)
		}
	}

	readyMissing := `{"workorderGuid":"` + packTestOrder + `","name":"Pump","state":"ready","safetyStatus":"missing","boxCode":"` + packTestOrder + `"}`
	got, err := formatWorkorderPack(json.RawMessage(readyMissing))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Planning:   Ready (planning status only; does not authorize safety)",
		"Safety:     Missing (not confirmed)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}

	readinessGot, err := formatWorkorderReadiness(json.RawMessage(`{"items":[` + readyMissing + `],"page":1,"pageSize":25,"totalCount":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readinessGot, "Safety:     Missing (not confirmed)") {
		t.Errorf("readiness missing safety status in\n%s", readinessGot)
	}
}

func TestWorkorderStockIdempotencyKeyOptional(t *testing.T) {
	for _, action := range []Action{stockWorkorderTake(), stockWorkorderReturn()} {
		var found *FlagDef
		for i := range action.Flags {
			if action.Flags[i].Name == "idempotency-key" {
				found = &action.Flags[i]
				break
			}
		}
		if found == nil {
			t.Fatalf("%s: missing idempotency-key flag", action.Name)
		}
		if found.Required || found.HeaderName != "Idempotency-Key" || found.Type != "non-empty-uuid" {
			t.Errorf("%s: unexpected idempotency-key flag %+v", action.Name, *found)
		}
	}
}
