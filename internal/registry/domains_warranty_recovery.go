package registry

import "fmt"

const warrantyFindMoneyTool = "UteamupWarrantyFindMoney"

func warrantyFindMoney() Action {
	return Action{
		Name: "find-money", Description: "Preview: review repairs during warranty coverage. Recorded costs only. Skips passed filing deadlines and shows unknown ones for checking. Sends nothing",
		HTTPMethod: "GET", RESTPath: "find-money", ToolName: warrantyFindMoneyTool,
		RejectExtraArgs: true, DisableResponseExport: true,
		Flags: []FlagDef{
			{Name: "months", Type: "int", Default: 12, Description: "Months of failure history, 1 to 60"},
			{Name: "asset-guid", QueryName: "assetGuid", BodyName: "assetGuid", Type: "non-empty-uuid", Description: "Filter to one asset by public GUID"},
		},
	}
}

func assetRepairReplace() Action {
	return Action{
		Name: "repair-replace", Description: "Preview: compare recorded repairs with a replacement estimate for one asset. Missing costs block advice",
		HTTPMethod: "GET", RESTPath: "{assetGuid}/repair-replace", ToolName: "UteamupAssetRepairReplace",
		Args:            []ArgDef{{Name: "asset-guid", BodyName: "assetGuid", Type: "non-empty-uuid", Required: true, Description: "Public asset GUID"}},
		RejectExtraArgs: true, DisableResponseExport: true,
		Flags: []FlagDef{{Name: "years", Type: "int", Default: 5, Description: "Years of repair history, 1 to 10"}},
	}
}

func assetReplacementBudget() Action {
	return Action{
		Name: "replacement-budget", Description: "Preview: review approved replacement budgets by year and currency, including plans missing a date or amount",
		HTTPMethod: "GET", RESTPath: "replacement-budget", ToolName: "UteamupAssetReplacementBudget",
		RejectExtraArgs: true, DisableResponseExport: true,
		Flags: []FlagDef{{Name: "years", Type: "int", Default: 5, Description: "Calendar years including this one, 1 to 5"}},
	}
}

func validateRepairReview(action Action, args map[string]any) error {
	unit, max := "years", 5
	switch action.ToolName {
	case warrantyFindMoneyTool:
		unit, max = "months", 60
	case "UteamupAssetRepairOptions":
		if err := validateRepairOptionInputs(args); err != nil {
			return err
		}
		max = 10
	case "UteamupAssetRepairReplace":
		max = 10
	case "UteamupAssetReplacementBudget":
	default:
		return nil
	}
	span, ok := args[unit].(int)
	if !ok || span < 1 || span > max {
		return fmt.Errorf("%s requires --%s from 1 to %d", action.Name, unit, max)
	}
	return nil
}
