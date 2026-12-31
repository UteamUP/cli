package registry

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

func lotPickAction() Action {
	return Action{
		Name: "lot-pick", Description: "Preview: suggest the first eligible lot by expiry. Read-only, does not reserve stock",
		HTTPMethod: "GET", RESTPath: "items/{itemGuid}/lot-pick", ToolName: "UteamupStockLotPick", RejectExtraArgs: true, DisableResponseExport: true,
		Args: []ArgDef{{Name: "stock-item-guid", BodyName: "itemGuid", Type: "non-empty-uuid", Required: true, Description: "Public stock item GUID"}},
	}
}

func lotTraceAction() Action {
	return Action{
		Name: "lot-trace", Description: "Preview a recall review by physical lot. Check pending requests separately from issued stock. No inventory change. Linked assets do not prove installation",
		HTTPMethod: "GET", RESTPath: "lot-trace", ToolName: "UteamupStockLotTrace", RejectExtraArgs: true, DisableResponseExport: true,
		Flags: []FlagDef{
			{Name: "lot-number", BodyName: "lotNumber", QueryName: "lotNumber", Type: "string", Required: true, Description: "Exact lot number from the label"},
			{Name: "stock-item-guid", BodyName: "itemGuid", QueryName: "itemGuid", Type: "non-empty-uuid", Description: "Limit to a single stock item"},
		},
	}
}

func lotIssueAction() Action {
	key := timeEntryIdempotencyFlag()
	key.Type = "non-empty-uuid"
	return Action{
		Name: "issue-lot", Description: "Preview: issue one confirmed physical lot. Use lot-pick first. Approval may be required",
		HTTPMethod: "POST", RESTPath: "transactions/remove-lot", ToolName: "UteamupStockIssueLotHuman", RejectExtraArgs: true,
		JSONBody: true, DisableResponseExport: true, SensitiveBodyFields: []string{"reason", "referenceNumber"},
		Flags: []FlagDef{
			{Name: "stock-guid", BodyName: "stockGuid", Type: "non-empty-uuid", Required: true, Description: "Owning stock location GUID"},
			{Name: "stock-item-guid", BodyName: "stockItemGuid", Type: "non-empty-uuid", Required: true, Description: "Reviewed stock item GUID"},
			{Name: "lot-guid", BodyName: "lotGuid", Type: "non-empty-uuid", Required: true, Description: "Physical lot GUID verified against the label"},
			{Name: "quantity", Type: "decimal", Required: true, Description: "Positive quantity from this lot in stock units"},
			{Name: "expected-updated-at", BodyName: "expectedUpdatedAt", Type: "string", Required: true, Description: "Exact UpdatedAt timestamp from lot-pick"},
			{Name: "reason", Type: "string", Required: true, Description: "Reason for this issue"},
			{Name: "reason-guid", BodyName: "reasonGuid", Type: "non-empty-uuid", Description: "Adjustment reason GUID"},
			{Name: "reference-number", BodyName: "referenceNumber", Type: "string", Description: "External reference"},
			{Name: "workorder-guid", BodyName: "workorderGuid", Type: "non-empty-uuid", Description: "Visible work order, checked again on retry"},
			key,
			{Name: "confirm", BodyName: "confirmed", Type: "bool", Required: true, MustBeTrue: true, Description: "Confirm the reviewed lot, item, quantity and destination"},
		},
	}
}

func validateStockLotAction(action Action, args, query map[string]any) error {
	switch action.ToolName {
	case "UteamupStockLotTrace":
		n, _ := query["lotNumber"].(string)
		if strings.TrimSpace(n) == "" || len([]rune(n)) > 100 {
			return fmt.Errorf("enter the exact lot number, up to 100 characters")
		}
	case "UteamupStockIssueLotHuman":
		amount, ok := args["quantity"].(json.Number)
		reason, _ := args["reason"].(string)
		stamp, _ := args["expectedUpdatedAt"].(string)
		if !ok || strings.HasPrefix(amount.String(), "-") || strings.Trim(amount.String(), "0.") == "" || strings.TrimSpace(reason) == "" || args["confirmed"] != true {
			return fmt.Errorf("confirm a positive quantity and a reason for this lot")
		}
		if version, err := time.Parse(time.RFC3339Nano, stamp); err != nil || version.IsZero() {
			return fmt.Errorf("use the exact --expected-updated-at timestamp returned by stock lot-pick")
		}
	}
	return nil
}
