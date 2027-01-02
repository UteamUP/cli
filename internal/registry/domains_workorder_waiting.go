package registry

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/uteamup/cli/internal/output"
)

const (
	waitingListTool    = "UteamupWorkorderWaitingList"
	waitingSetTool     = "UteamupWorkorderWaitingSet"
	waitingResolveTool = "UteamupWorkorderWaitingResolve"
)

var waitingReasons = []string{"sparePart", "permit", "contractor", "production", "weather", "approval", "information"}

// The server decides who may read a linked source, resolve a reason or approve. These actions
// only stop requests the contract can never accept.
func workorderWaitingList() Action {
	return Action{
		Group: "waiting", Name: "list",
		Description: "Show what is stopped and why, one row per reason. readyToResume covers every reason on the work order. Requires WorkOrder.View",
		ToolName:    waitingListTool, HTTPMethod: "GET", RESTPath: "waiting", RejectExtraArgs: true,
		Flags: []FlagDef{
			{Name: "workorder-guid", QueryName: "workorderGuid", Type: "non-empty-uuid", Description: "Only this work order, including resolved reasons of its current hold"},
			{Name: "reason", QueryName: "reason", Type: "string", AllowedValues: waitingReasons, Description: "Filter by reason: " + strings.Join(waitingReasons, ", ")},
			{Name: "page", Short: "p", QueryName: "page", Type: "int", Default: 1, Description: "Page number"},
			{Name: "page-size", Short: "s", QueryName: "pageSize", Type: "int", Default: 50, Description: "Rows per page (1-100)"},
		},
	}
}

func workorderWaitingSet() Action {
	return Action{
		Group: "waiting", Name: "set",
		Description: "Put a work order on hold, or add a reason to its current hold. Other reasons stay. Requires WorkOrder.View and WorkOrder.Update",
		ToolName:    waitingSetTool, HTTPMethod: "POST", RESTPath: "by-guid/{workorderGuid}/waiting", RejectExtraArgs: true,
		SensitiveBodyFields: []string{"question"},
		Args:                []ArgDef{{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "non-empty-uuid"}},
		Flags: []FlagDef{
			{Name: "reason", Type: "string", Required: true, AllowedValues: waitingReasons, Description: "What the work waits for: " + strings.Join(waitingReasons, ", ")},
			{Name: "source-guid", BodyName: "sourceGuid", Type: "non-empty-uuid", Description: "Purchase order GUID for sparePart (needs StockPurchaseOrder.View) or work permit GUID for permit (needs WorkPermit.Read)"},
			{Name: "question", Type: "string", Description: "One short plain-text question for the primary assignee, only with --reason information (up to 240 characters)"},
		},
	}
}

func workorderWaitingResolve() Action {
	return Action{
		Group: "waiting", Name: "resolve",
		Description: "Resolve one unlinked reason. Linked parts and permits resolve themselves. An approval needs another signed-in person with WorkOrder.Approve, never an API key. " +
			"Does not start the work. Requires WorkOrder.View and WorkOrder.Update",
		ToolName: waitingResolveTool, HTTPMethod: "POST", RESTPath: "by-guid/{workorderGuid}/waiting/{waitGuid}/resolve", RejectExtraArgs: true,
		SensitiveBodyFields: []string{"answer"},
		Args: []ArgDef{
			{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "non-empty-uuid"},
			{Name: "waitGuid", Description: "Wait GUID from waiting list", Required: true, Type: "non-empty-uuid"},
		},
		Flags: []FlagDef{
			{Name: "answer", Type: "string", Description: "Plain-text answer, required when the reason has a question and refused otherwise (up to 240 characters)"},
		},
	}
}

func validateWorkorderWaitingAction(action Action, args, query map[string]any) error {
	switch action.ToolName {
	case waitingListTool:
		if page, ok := query["page"].(int); !ok || page < 1 {
			return fmt.Errorf("--page must be 1 or higher")
		}
		if size, ok := query["pageSize"].(int); !ok || size < 1 || size > 100 {
			return fmt.Errorf("--page-size must be between 1 and 100")
		}
	case waitingSetTool:
		reason, _ := args["reason"].(string)
		if _, linked := args["sourceGuid"]; linked && reason != "sparePart" && reason != "permit" {
			return fmt.Errorf("--source-guid can only be used with --reason sparePart or permit")
		}
		if _, asked := args["question"]; asked && reason != "information" {
			return fmt.Errorf("--question can only be used with --reason information")
		}
		return checkWaitingText(args, "question")
	case waitingResolveTool:
		if _, answered := args["answer"]; !answered {
			// The endpoint always binds a JSON body.
			args["answer"] = nil
			return nil
		}
		return checkWaitingText(args, "answer")
	}
	return nil
}

func checkWaitingText(args map[string]any, field string) error {
	value, present := args[field]
	if !present {
		return nil
	}
	text, _ := value.(string)
	// The API counts UTF-16 units.
	if strings.TrimSpace(text) == "" || len(utf16.Encode([]rune(text))) > 240 ||
		strings.ContainsFunc(text, unicode.IsControl) || strings.ContainsAny(text, "<>") {
		return fmt.Errorf("--%s must be one line of plain text with 1-240 characters and no < or >", field)
	}
	return nil
}

// presentWaitingRows gives every table row the same columns. The API omits empty fields and the
// table takes its columns from the first row, which would hide questions further down.
func presentWaitingRows(action Action, format output.Format, result json.RawMessage) json.RawMessage {
	if action.ToolName != waitingListTool || format != output.FormatTable {
		return result
	}
	var page map[string]any
	if json.Unmarshal(result, &page) != nil {
		return result
	}
	rows, _ := page["items"].([]any)
	for _, item := range rows {
		row, ok := item.(map[string]any)
		if !ok {
			return result
		}
		for _, field := range []string{"sourceGuid", "question", "answer"} {
			if _, present := row[field]; !present {
				row[field] = nil
			}
		}
	}
	filled, err := json.Marshal(page)
	if err != nil {
		return result
	}
	return filled
}
