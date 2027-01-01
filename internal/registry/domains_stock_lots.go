package registry

import (
	"encoding/json"
	"fmt"
	"strconv"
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
		Name: "lot-trace", Description: "Preview a recall review by physical lot. Transfers link two visible lots. Keep transfers and pending requests separate from issued stock. No inventory change. Linked assets do not prove installation",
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
	case "UteamupStockTransferLotHuman":
		return validateLotTransfer(args)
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

func lotTransferAction() Action {
	flags := stockTransferReviewFlags()
	for i := range flags {
		if flags[i].Type == "uuid" {
			flags[i].Type = "non-empty-uuid"
		}
	}
	return Action{
		Name: "transfer-lot", Description: "Preview: move one physical lot as a signed-in person. Review stock lot-pick and transfer-context first. Reuse the exact key and body after a lost response",
		HTTPMethod: "POST", RESTPath: "transfers/lot", ToolName: "UteamupStockTransferLotHuman",
		JSONBody: true, RejectExtraArgs: true, DisableResponseExport: true, SensitiveBodyFields: []string{"reason", "reference"},
		Flags: append(flags, []FlagDef{
			{Name: "lot-guid", Type: "non-empty-uuid", Required: true, Description: "Exact lot GUID from the selected line in lot-pick"},
			{Name: "expected-lot-updated-at", Type: "string", Required: true, Description: "Exact selected lot updatedAt in UTC, without rounding"},
			{Name: "quantity", Type: "decimal", Required: true, Description: "Confirmed quantity from this lot, up to six decimal places"},
			{Name: "destination-bin-guid", Type: "non-empty-uuid", Description: "Reviewed destination bin, required for chemicals. Never relocates existing items"},
			{Name: "reason", Type: "string", Required: true, Description: "Reason for this movement"},
			{Name: "reference", Type: "string", Description: "Optional external reference"},
			{Name: "confirm", BodyName: "confirmed", Type: "bool", Required: true, MustBeTrue: true, Description: "Confirm this lot, quantity and destination"},
		}...),
	}
}

func validateLotTransfer(args map[string]any) error {
	field := func(key string) string {
		value, _ := args[key].(string)
		return value
	}
	amount, ok := args["quantity"].(json.Number)
	whole, fraction, _ := strings.Cut(amount.String(), ".")
	units, err := strconv.ParseUint(whole, 10, 31)
	fraction = strings.TrimRight(fraction, "0")
	if !ok || err != nil || len(fraction) > 6 || units == 0 && fraction == "" || units == 2147483647 && fraction != "" {
		return fmt.Errorf("confirm a positive stock quantity no greater than 2147483647 with up to six decimal places")
	}
	if args["confirmed"] != true || strings.TrimSpace(field("reason")) == "" {
		return fmt.Errorf("confirm the reviewed lot, quantity and destination with a reason")
	}
	if hash := field("expectedSourceCatalogSha256"); len(hash) != 64 || strings.Trim(hash, "0123456789ABCDEF") != "" {
		return fmt.Errorf("use the exact sourceCatalogSha256 from transfer-context")
	}
	stamps := []string{"expectedUpdatedAt", "expectedLotUpdatedAt", "expectedDestinationStockUpdatedAt"}
	switch field("destinationExpectation") {
	case "absent":
		if args["destinationItemGuid"] != nil || args["expectedDestinationItemUpdatedAt"] != nil {
			return fmt.Errorf("an absent destination cannot include an existing item or its revision")
		}
	case "existing":
		if field("destinationItemGuid") == "" || strings.EqualFold(field("stockItemGuid"), field("destinationItemGuid")) {
			return fmt.Errorf("select a different reviewed destination item")
		}
		stamps = append(stamps, "expectedDestinationItemUpdatedAt")
	default:
		return fmt.Errorf("choose an absent or existing destination")
	}
	for _, name := range stamps {
		value := field(name)
		at, err := time.Parse(time.RFC3339Nano, value)
		if err != nil || at.IsZero() || at.Year() < 1 || !strings.HasSuffix(value, "Z") ||
			strings.Contains(value, ",") || len(value) > len("2006-01-02T15:04:05.1234567Z") {
			return fmt.Errorf("preserve the exact UTC value of %s from the reviewed response", name)
		}
	}
	return nil
}
