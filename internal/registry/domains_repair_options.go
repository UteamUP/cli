package registry

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

func assetRepairOptions() Action {
	return Action{
		Name: "repair-options", Description: "Preview: compare prospective repair, overhaul and replacement totals for one asset without recording a decision",
		HTTPMethod: "POST", RESTPath: "{assetGuid}/repair-options", ToolName: "UteamupAssetRepairOptions",
		Args:     []ArgDef{{Name: "asset-guid", BodyName: "assetGuid", Type: "non-empty-uuid", Required: true, Description: "Public asset GUID"}},
		JSONBody: true, RejectExtraArgs: true, DisableResponseExport: true, SensitiveBodyFields: []string{"rows"},
		Flags: []FlagDef{
			{Name: "years", Type: "int", Default: 5, Description: "Same past and future horizon, 1–10 years"},
			{Name: "rows-file", BodyName: "rows", Type: "string", Required: true, JSONFile: true, Description: "JSON array of option, cost and source. Estimate needs amount and currency. Plan needs planGuid. Omit unknown costs"},
		},
	}
}

var repairAmountPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,14})(\.[0-9]{1,4})?$`)
var repairCurrencyPattern = regexp.MustCompile(`^[A-Za-z]{3}$`)

func validateRepairOptionInputs(args map[string]any) error {
	rows, ok := args["rows"].([]any)
	if !ok || len(rows) > 13 {
		return fmt.Errorf("--rows-file must contain a JSON array of up to 13 estimates or references")
	}
	seen := map[[2]string]bool{}
	for index, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok || !validRepairOptionInput(row) {
			return fmt.Errorf("invalid option, cost, source or amount on row %d", index+1)
		}
		key := [2]string{row["option"].(string), row["cost"].(string)}
		if seen[key] {
			return fmt.Errorf("duplicate option cost on row %d", index+1)
		}
		seen[key] = true
	}
	return nil
}

func validRepairOptionInput(row map[string]any) bool {
	choice, _ := row["option"].(string)
	cost, _ := row["cost"].(string)
	if choice != "Repair" && choice != "Overhaul" && choice != "Replace" {
		return false
	}
	if cost != "Initial" && cost != "Repairs" && cost != "Energy" && cost != "Downtime" && !(choice == "Replace" && cost == "Disposal") {
		return false
	}
	switch row["source"] {
	case "Estimate":
		amount, ok := row["amount"].(json.Number)
		currency, _ := row["currency"].(string)
		return len(row) == 5 && ok && repairAmountPattern.MatchString(string(amount)) &&
			repairCurrencyPattern.MatchString(currency) && !strings.EqualFold(currency, "XXX") && !strings.EqualFold(currency, "XTS")
	case "History":
		return len(row) == 3 && choice == "Repair" && cost == "Repairs"
	case "Plan":
		id, _ := row["planGuid"].(string)
		return len(row) == 4 && choice == "Replace" && cost == "Initial" && uuidValuePattern.MatchString(id) && !strings.EqualFold(id, emptyUUIDValue)
	default:
		return false
	}
}
