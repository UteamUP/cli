package registry

import (
	"encoding/hex"
	"fmt"
)

func stockDemandAction(draft bool) Action {
	months := FlagDef{Name: "months", Type: "int", Default: 6, Description: "Calendar months ahead, 1 to 6"}
	if !draft {
		return Action{Name: "demand", Description: "Preview: what to order, when and why. Check transfers and missing evidence separately",
			HTTPMethod: "GET", RESTPath: "demand", ToolName: "UteamupStockGetDemand",
			RejectExtraArgs: true, DisableResponseExport: true, Flags: []FlagDef{months}}
	}
	// This identifies a REST action in local diagnostics. The MCP tool is read-only.
	return Action{Name: "demand-drafts", Description: "Preview: create draft orders from your current demand review. Signed-in buyer only. No submission or sending",
		HTTPMethod: "POST", RESTPath: "demand/drafts", ToolName: "UteamupStockDemandDraftsHuman",
		JSONBody: true, RejectExtraArgs: true, DisableResponseExport: true, SensitiveBodyFields: []string{"review"},
		Flags: []FlagDef{months,
			{Name: "review", Type: "string", Required: true, Description: "Exact review value returned by stock demand for the same months"},
			{Name: "confirm", Type: "bool", BodyName: "confirmed", Required: true, MustBeTrue: true, Description: "Confirm all reviewed purchase lines and currency totals"},
		}}
}

func validateStockDemandRequest(action Action, args map[string]any) error {
	if action.ToolName != "UteamupStockGetDemand" && action.ToolName != "UteamupStockDemandDraftsHuman" {
		return nil
	}
	months, ok := args["months"].(int)
	if !ok || months < 1 || months > 6 {
		return fmt.Errorf("stock demand requires --months from 1 to 6")
	}
	if action.ToolName == "UteamupStockDemandDraftsHuman" {
		review, _ := args["review"].(string)
		if args["confirmed"] != true || len(review) != 64 {
			return fmt.Errorf("stock demand-drafts requires --confirm and the exact --review value")
		}
		if _, err := hex.DecodeString(review); err != nil {
			return fmt.Errorf("invalid --review value from stock demand")
		}
	}
	return nil
}
