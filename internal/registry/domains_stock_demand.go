package registry

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/uteamup/cli/internal/output"
)

func stockLastBuyAction() Action {
	return Action{Name: "last-buy", Description: "Preview. Compare part order deadlines with stock needs. A signed-in person may compare one hypothetical date. No draft or order",
		HTTPMethod: "GET", RESTPath: "last-buy", ToolName: "UteamupStockLastBuy",
		RejectExtraArgs: true, DisableResponseExport: true,
		Flags: []FlagDef{
			{Name: "months", Type: "int", Default: 6, Description: "Calendar months of known demand, 1 to 6"},
			{Name: "part-guid", BodyName: "partGuid", Type: "non-empty-uuid", Description: "Public GUID of a single part"},
			{Name: "scenario-last-order-by", BodyName: "scenarioLastOrderBy", Type: "string", Description: "Personal scenario only, YYYY-MM-DD in UTC. Requires --part-guid. Never saved"},
		}}
}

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
	if action.ToolName != "UteamupStockGetDemand" && action.ToolName != "UteamupStockDemandDraftsHuman" && action.ToolName != "UteamupStockLastBuy" {
		return nil
	}
	months, ok := args["months"].(int)
	if !ok || months < 1 || months > 6 {
		return fmt.Errorf("stock demand requires --months from 1 to 6")
	}
	if action.ToolName == "UteamupStockLastBuy" {
		if value, present := args["scenarioLastOrderBy"]; present {
			date, _ := value.(string)
			day, err := time.Parse("2006-01-02", date)
			if err != nil || day.Year() < 2000 || day.Year() > 9998 || args["partGuid"] == nil {
				return fmt.Errorf("use --part-guid with --scenario-last-order-by YYYY-MM-DD (2000-9998)")
			}
		}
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

func printActionResult(action Action, format output.Format, result json.RawMessage) error {
	switch action.ToolName {
	case "UteamupStockGetDemand":
		return output.PrintStockDemand(format, result)
	case "UteamupStockDemandDraftsHuman":
		return output.PrintStockDrafts(format, result)
	case "UteamupStockGetDeliveryAnswers":
		return output.PrintStockAnswers(format, result)
	default:
		return output.Print(format, result)
	}
}
