package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"
	"unicode/utf16"

	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/security"
)

const (
	workorderPackTool      = "UteamupWorkorderPack"
	workorderReadinessTool = "UteamupWorkorderWaiting"
	workorderStockTake     = "UteamupStockTakeForWorkorder"
	workorderStockReturn   = "UteamupStockReturnForWorkorder"
)

var packReasons = []string{"part", "tool", "chemical", "permit", "predecessor", "shutdown", "qualification", "drawing", "schedule", "hold"}

// The server assesses readiness. These actions only show its answer.
func workorderPack() Action {
	return Action{
		Name:        "pack",
		Description: "Show whether a work order can start, what is missing, who fixes it, the pick list in shelf order and the box code. Requires WorkOrder.View or WorkOrder.View.Own",
		ToolName:    workorderPackTool, HTTPMethod: "GET", RESTPath: "{workorderGuid}/pack", RejectExtraArgs: true,
		Args:        []ArgDef{{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "non-empty-uuid"}},
		FormatHuman: formatWorkorderPack,
	}
}

func workorderReadiness() Action {
	return Action{
		Name:        "readiness",
		Description: "List open work orders that cannot start yet, with the reason, owner and next step. Requires WorkOrder.View or WorkOrder.View.Own",
		ToolName:    workorderReadinessTool, HTTPMethod: "GET", RESTPath: "readiness", RejectExtraArgs: true,
		Flags: []FlagDef{
			{Name: "reason", QueryName: "reason", Type: "string", AllowedValues: packReasons, Description: "Filter by reason: " + strings.Join(packReasons, ", ")},
			{Name: "from-utc", QueryName: "fromUtc", Type: "string", Description: "Planned start at or after this UTC time (e.g. 2027-01-04T00:00:00Z)"},
			{Name: "to-utc", QueryName: "toUtc", Type: "string", Description: "Planned start before this UTC time (e.g. 2027-01-11T00:00:00Z)"},
			{Name: "page", Short: "p", QueryName: "page", Type: "int", Default: 1, Description: "Page number"},
			{Name: "page-size", Short: "s", QueryName: "pageSize", Type: "int", Default: 25, Description: "Work orders per page (1-100)"},
		},
		FormatHuman: formatWorkorderReadiness,
	}
}

// Both endpoints accept an optional Idempotency-Key GUID header; keep the retry guidance to
// check recorded takes if a response is lost.
func stockWorkorderTake() Action {
	return Action{
		Name:        "workorder-take",
		Description: "Take one picked item from stock for a work order. If the result is uncertain, check stock workorder-stock before trying again. Requires StockTransaction.Create",
		ToolName:    workorderStockTake, HTTPMethod: "POST", RESTPath: "workorder/{workorderGuid}/take-stock", RejectExtraArgs: true,
		Args: []ArgDef{{Name: "workorderGuid", Description: "Work order GUID (the box code)", Required: true, Type: "non-empty-uuid"}},
		Flags: []FlagDef{
			{Name: "stock-item-guid", Type: "non-empty-uuid", Required: true, Description: "Stock item GUID from the pick list"},
			{Name: "item-guid", Type: "non-empty-uuid", Required: true, Description: "Part, tool or chemical GUID from the pick list"},
			{Name: "item-type", Type: "string", Required: true, AllowedValues: []string{"Part", "Tool", "Chemical"}, Description: "Part, Tool or Chemical"},
			{Name: "quantity", Type: "decimal", Required: true, Description: "Exact quantity taken, 1 for a serialized unit"},
			{Name: "unit-guid", Type: "non-empty-uuid", Description: "Unit GUID, required by the server for serialized stock"},
			{Name: "reason", Type: "string", Required: true, Description: "Why the item is taken (up to 1,000 characters)"},
			{Name: "idempotency-key", HeaderName: "Idempotency-Key", Type: "non-empty-uuid", Description: "Optional caller-generated GUID reused only when retrying the same take"},
		},
	}
}

func stockWorkorderReturn() Action {
	return Action{
		Name:        "workorder-return",
		Description: "Return an unused quantity from a work order to stock. You state the quantity, nothing is returned automatically. If the result is uncertain, check stock workorder-stock before trying again. Requires StockTransaction.Create",
		ToolName:    workorderStockReturn, HTTPMethod: "POST", RESTPath: "workorder/{workorderGuid}/return-stock", RejectExtraArgs: true,
		Args: []ArgDef{{Name: "workorderGuid", Description: "Work order GUID (the box code)", Required: true, Type: "non-empty-uuid"}},
		Flags: []FlagDef{
			{Name: "stock-take-item-guid", Type: "non-empty-uuid", Required: true, Description: "GUID of the recorded take, from stock workorder-stock"},
			{Name: "stock-item-guid", Type: "non-empty-uuid", Required: true, Description: "Stock item GUID of the same take"},
			{Name: "quantity", Type: "decimal", Required: true, Description: "Exact unused quantity to return"},
			{Name: "reason", Type: "string", Description: "Why the item is returned (up to 1,000 characters)"},
			{Name: "idempotency-key", HeaderName: "Idempotency-Key", Type: "non-empty-uuid", Description: "Optional caller-generated GUID reused only when retrying the same return"},
		},
	}
}

func validateWorkorderPackAction(action Action, args, query map[string]any) error {
	switch action.ToolName {
	case workorderReadinessTool:
		if page, ok := query["page"].(int); !ok || page < 1 || page > 1000000 {
			return fmt.Errorf("--page must be between 1 and 1000000")
		}
		if size, ok := query["pageSize"].(int); !ok || size < 1 || size > 100 {
			return fmt.Errorf("--page-size must be between 1 and 100")
		}
		from, hasFrom, err := packTime(query, "fromUtc", "--from-utc")
		if err != nil {
			return err
		}
		to, hasTo, err := packTime(query, "toUtc", "--to-utc")
		if err != nil {
			return err
		}
		if hasFrom && hasTo && !from.Before(to) {
			return fmt.Errorf("--from-utc must be before --to-utc")
		}
	case workorderStockTake, workorderStockReturn:
		number, _ := args["quantity"].(json.Number)
		quantity, ok := new(big.Rat).SetString(number.String())
		if !ok || quantity.Sign() <= 0 {
			return fmt.Errorf("--quantity must be greater than zero")
		}
		if _, serialized := args["unitGuid"]; serialized && quantity.Cmp(big.NewRat(1, 1)) != 0 {
			return fmt.Errorf("--quantity must be 1 with --unit-guid")
		}
		// The API counts UTF-16 units.
		if reason, _ := args["reason"].(string); len(utf16.Encode([]rune(reason))) > 1000 {
			return fmt.Errorf("--reason accepts at most 1,000 characters")
		}
	}
	return nil
}

func packTime(query map[string]any, field, flag string) (time.Time, bool, error) {
	value, present := query[field]
	if !present {
		return time.Time{}, false, nil
	}
	text, _ := value.(string)
	parsed, err := time.Parse(time.RFC3339, text)
	if err != nil || !strings.HasSuffix(text, "Z") {
		return time.Time{}, false, fmt.Errorf("%s must be a UTC time such as 2027-01-04T00:00:00Z", flag)
	}
	return parsed, true, nil
}

// explainReadinessError keeps a refreshing or failed list from reading as "nothing is waiting".
func explainReadinessError(action Action, err error) error {
	var apiErr *clierrors.APIError
	if action.ToolName != workorderReadinessTool || !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusServiceUnavailable {
		return err
	}
	return fmt.Errorf("readiness is unavailable while the server updates it, so no work order is confirmed ready. Try again in a few seconds: %w", err)
}

type packReason struct {
	Reason          string       `json:"reason"`
	Owner           string       `json:"owner"`
	NextStep        string       `json:"nextStep"`
	SourceGUID      string       `json:"sourceGuid"`
	ExpectedAtUtc   string       `json:"expectedAtUtc"`
	MissingQuantity *json.Number `json:"missingQuantity"`
	ItemName        string       `json:"itemName"`
}

type packPick struct {
	StockItemGUID string      `json:"stockItemGuid"`
	ItemGUID      string      `json:"itemGuid"`
	UnitGUID      string      `json:"unitGuid"`
	TrackingMode  string      `json:"trackingMode"`
	Name          string      `json:"name"`
	BinCode       string      `json:"binCode"`
	Quantity      json.Number `json:"quantity"`
	Kind          string      `json:"kind"`
}

type packView struct {
	WorkorderGUID string       `json:"workorderGuid"`
	Name          string       `json:"name"`
	StartDate     string       `json:"startDate"`
	State         string       `json:"state"`
	SafetyStatus  string       `json:"safetyStatus"`
	ReadyFromUtc  string       `json:"readyFromUtc"`
	BoxCode       string       `json:"boxCode"`
	Reasons       []packReason `json:"reasons"`
	PickList      []packPick   `json:"pickList"`
}

var packReasonLabels = map[string]string{
	"part": "Part", "tool": "Tool", "chemical": "Chemical", "permit": "Work permit",
	"predecessor": "Earlier work order", "shutdown": "Shutdown", "qualification": "Qualification",
	"drawing": "Drawing", "schedule": "Planned start", "hold": "On hold", "closed": "Closed",
}

var packOwnerLabels = map[string]string{
	"planner": "Planner", "inventory": "Inventory", "safety": "Safety", "operations": "Operations",
}

var packNextStepLabels = map[string]string{
	"waitUntil":           "Wait until the expected time",
	"reviewStatus":        "Review the work order status",
	"completePredecessor": "Complete the earlier work order",
	"activatePermit":      "Activate the work permit",
	"confirmShutdown":     "Confirm the shutdown",
	"attachDrawing":       "Attach the drawing",
	"assignQualifiedCrew": "Assign a qualified crew",
	"sourceStock":         "Find or order the missing stock",
	"receiveOrder":        "Receive the order",
	"releaseHold":         "Release the hold",
}

// packLabel shows an unknown key as sent, so a newer server never loses information.
func packLabel(labels map[string]string, key, missing string) string {
	if label, ok := labels[key]; ok {
		return label
	}
	if key == "" {
		return missing
	}
	return security.SafeText(key)
}

func formatWorkorderPack(data json.RawMessage) (string, error) {
	var pack packView
	if err := json.Unmarshal(data, &pack); err != nil {
		return "", err
	}
	if pack.WorkorderGUID == "" {
		return "", errors.New("response has no work order")
	}
	var b strings.Builder
	writePack(&b, pack)
	if len(pack.PickList) > 0 {
		b.WriteString("\nTake a picked item:     ut stock workorder-take --help\n")
		b.WriteString("Return unused quantity: ut stock workorder-return --help\n")
	}
	return b.String(), nil
}

func formatWorkorderReadiness(data json.RawMessage) (string, error) {
	var page struct {
		Items      *[]packView `json:"items"`
		Page       int         `json:"page"`
		PageSize   int         `json:"pageSize"`
		TotalCount int         `json:"totalCount"`
	}
	if err := json.Unmarshal(data, &page); err != nil {
		return "", err
	}
	if page.Items == nil {
		return "", errors.New("response has no items")
	}
	var b strings.Builder
	if page.TotalCount == 0 {
		return "No open work order is waiting for anything with these filters.\n", nil
	}
	fmt.Fprintf(&b, "%d waiting, page %d (%d per page)\n", page.TotalCount, page.Page, page.PageSize)
	for _, pack := range *page.Items {
		b.WriteString("\n")
		writePack(&b, pack)
	}
	return b.String(), nil
}

func writePack(b *strings.Builder, pack packView) {
	fmt.Fprintf(b, "%s\n", security.SafeText(pack.Name))
	fmt.Fprintf(b, "  Work order: %s\n", security.SafeText(pack.WorkorderGUID))
	fmt.Fprintf(b, "  Box code:   %s\n", security.SafeText(pack.BoxCode))
	fmt.Fprintf(b, "  Planning:   %s (planning status only; does not authorize safety)\n", packState(pack))
	fmt.Fprintf(b, "  Safety:     %s\n", packSafetyStatus(pack.SafetyStatus))
	if pack.StartDate != "" {
		fmt.Fprintf(b, "  Planned:    %s\n", security.SafeText(pack.StartDate))
	}
	if len(pack.Reasons) > 0 {
		b.WriteString("  Missing or waiting:\n")
	}
	for _, reason := range pack.Reasons {
		fmt.Fprintf(b, "    - %s", packLabel(packReasonLabels, reason.Reason, "Unknown reason"))
		if reason.ItemName != "" {
			fmt.Fprintf(b, ": %s", security.SafeText(reason.ItemName))
		}
		if reason.MissingQuantity != nil {
			fmt.Fprintf(b, " (%s missing)", security.SafeText(reason.MissingQuantity.String()))
		}
		b.WriteString("\n")
		fmt.Fprintf(b, "      Next step: %s\n", packLabel(packNextStepLabels, reason.NextStep, "Open the work order"))
		fmt.Fprintf(b, "      Owner:     %s\n", packLabel(packOwnerLabels, reason.Owner, "Not set"))
		if reason.ExpectedAtUtc != "" {
			fmt.Fprintf(b, "      Expected:  %s\n", security.SafeText(reason.ExpectedAtUtc))
		}
		if reason.SourceGUID != "" {
			fmt.Fprintf(b, "      Source:    %s\n", security.SafeText(reason.SourceGUID))
		}
	}
	if len(pack.PickList) > 0 {
		b.WriteString("  Pick list:\n")
	}
	for _, pick := range pack.PickList {
		bin := "no bin"
		if pick.BinCode != "" {
			bin = "bin " + security.SafeText(pick.BinCode)
		}
		fmt.Fprintf(b, "    - %s x %s, %s (%s, %s)\n", security.SafeText(pick.Quantity.String()), security.SafeText(pick.Name),
			bin, security.SafeText(pick.Kind), security.SafeText(pick.TrackingMode))
		fmt.Fprintf(b, "      Stock item: %s\n", security.SafeText(pick.StockItemGUID))
		fmt.Fprintf(b, "      Item:       %s\n", security.SafeText(pick.ItemGUID))
		if pick.UnitGUID != "" {
			fmt.Fprintf(b, "      Unit:       %s\n", security.SafeText(pick.UnitGUID))
		}
	}
}

func packState(pack packView) string {
	switch pack.State {
	case "ready":
		return "Ready"
	case "readyFrom":
		if pack.ReadyFromUtc == "" {
			return "Ready later, time not known"
		}
		return "Ready from " + security.SafeText(pack.ReadyFromUtc)
	case "missing":
		return "Not ready"
	default:
		return "Unknown, not confirmed ready"
	}
}

func packSafetyStatus(status string) string {
	switch status {
	case "confirmed":
		return "Confirmed"
	case "missing":
		return "Missing (not confirmed)"
	case "unknown", "":
		return "Unconfirmed"
	default:
		return "Unconfirmed (" + security.SafeText(status) + ")"
	}
}
