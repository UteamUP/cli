package registry

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRepairOptionsUsesTheAssetAndExplicitInputOnly(t *testing.T) {
	raw := `[{"option":"Repair","cost":"Repairs","source":"History"},{"option":"Overhaul","cost":"Energy","source":"Estimate","currency":"ISK","amount":0.125},{"option":"Replace","cost":"Initial","source":"Plan","planGuid":"55e3c64e-0ea6-420f-ad3e-a5a2d8cfe622"}]`
	path := writeRegistryJSONFixture(t, raw)
	req, err := runRegisteredDomainCommand(t, "asset", "repair-options", recoveryAssetGUID, "--rows-file", path)
	if err != nil {
		t.Fatal(err)
	}
	if len(req) != 1 || req[0].method != "POST" || len(req[0].query) != 0 || req[0].path != "/api/asset/"+recoveryAssetGUID+"/repair-options" {
		t.Fatal("expected exactly one calculation on this asset")
	}
	var rows []any
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(req[0].body, map[string]any{"years": float64(5), "rows": rows}) {
		t.Fatal("request changed the estimates or included unexpected fields")
	}
}

func TestRepairOptionsStopsAmbiguousInputBeforeTransport(t *testing.T) {
	row := `{"option":"Repair","cost":"Repairs","source":"History"}`
	for _, raw := range []string{
		`{}`, `[null]`, "[" + row + "," + row + "]",
		`[{"option":"Repair","cost":"Initial","source":"History"}]`,
		`[{"option":"Replace","cost":"Initial","source":"Plan","planGuid":"0"}]`,
		`[{"option":"Replace","cost":"Initial","source":"Estimate","amount":0}]`,
		`[{"option":"Replace","cost":"Initial","source":"Estimate","currency":"ISK","amount":-1}]`,
		`[{"option":"Repair","cost":"Disposal","source":"Estimate","currency":"USD","amount":0}]`,
		`[{"option":"Overhaul","cost":"Initial","source":"Estimate","currency":"USD","amount":0.00123}]`,
		`[{"option":"Overhaul","cost":"Initial","source":"Estimate","currency":"USD","amount":50,"approved":true}]`,
	} {
		file := writeRegistryJSONFixture(t, raw)
		if req, err := runRegisteredDomainCommand(t, "asset", "repair-options", recoveryAssetGUID, "--rows-file", file); err == nil || len(req) != 0 {
			t.Fatal("invalid scenario input reached the API")
		}
	}
	for _, args := range [][]string{{"--years", "0"}, {"--years", "11"}, {"--confirm"}, {"extra"}} {
		command := []string{"repair-options", recoveryAssetGUID, "--rows-file", writeRegistryJSONFixture(t, "[]")}
		if req, err := runRegisteredDomainCommand(t, "asset", append(command, args...)...); err == nil || len(req) != 0 {
			t.Fatal("invalid scenario options reached the API")
		}
	}
}
