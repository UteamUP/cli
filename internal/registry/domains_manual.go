package registry

import (
	"encoding/json"
	"fmt"
	"strings"
)

func init() {
	asset := FlagDef{Name: "asset", BodyName: "assetGuid", Required: true, Type: "non-empty-uuid", Description: "External GUID of the active asset"}
	review := ArgDef{Name: "reviewGuid", Type: "non-empty-uuid", Required: true, Description: "Private manual review GUID"}
	Register(&Domain{
		Name: "manual", Description: "Review versioned asset manuals without starting a paid read",
		APIPath: "/api/v1/manuals",
		Actions: []Action{
			{
				Name: "sources", Description: "List the visible documents and versions on an asset",
				HTTPMethod: "GET", RESTPath: "asset/{assetGuid}/sources", ToolName: "UteamupManualSources",
				Flags: []FlagDef{asset}, RejectExtraArgs: true, DisableResponseExport: true,
			},
			{
				Name: "read", Description: "Queue a private, zero-credit review of one to eight selected manual versions",
				HTTPMethod: "POST", RESTPath: "asset/{assetGuid}/read", ToolName: "UteamupManualRead",
				JSONBody: true, RejectExtraArgs: true, DisableResponseExport: true,
				SensitiveBodyFields: []string{"sources", "idempotencyKey"},
				Flags: []FlagDef{
					asset,
					{Name: "idempotency-key", BodyName: "idempotencyKey", Type: "non-empty-uuid", Required: true, Description: "New request GUID. Reuse only for an identical retry"},
					{Name: "sources-file", BodyName: "sources", Type: "string", JSONFile: true, Required: true, Description: "Local JSON array of documentGuid and version pairs returned by manual sources"},
				},
			},
			{
				Name: "review", Description: "Get progress and the current revision of your manual review",
				HTTPMethod: "GET", RESTPath: "{reviewGuid}", ToolName: "UteamupManualReview",
				Args: []ArgDef{review}, RejectExtraArgs: true, DisableResponseExport: true,
			},
			{
				Name: "proposals", Description: "List visible draft rows with source evidence and possible matches",
				HTTPMethod: "GET", RESTPath: "{reviewGuid}/proposals", ToolName: "UteamupManualProposals",
				Args: []ArgDef{review}, RejectExtraArgs: true, DisableResponseExport: true,
				Flags: []FlagDef{
					{Name: "kind", Type: "string", Description: "Optional proposal kind", AllowedValues: []string{"maintenance", "part", "tool", "chemical", "knowledge", "supply", "review"}},
					{Name: "page", Type: "int", Default: 1, Description: "Result batch from 1 to 2000"},
					{Name: "page-size", BodyName: "pageSize", Type: "int", Default: 50, Description: "Results per batch from 1 to 100"},
				},
			},
			{
				Name: "revise", Description: "Correct, exclude, defer, restore or stage private proposals for human review. Never approves an import",
				HTTPMethod: "POST", RESTPath: "{reviewGuid}/revise", ToolName: "UteamupManualRevise",
				Args: []ArgDef{review}, RejectExtraArgs: true, DisableResponseExport: true, JSONBody: true,
				SensitiveBodyFields: []string{"idempotencyKey", "proposalGuids", "correction"},
				Flags: []FlagDef{
					{Name: "revision", Required: true, Type: "int", Description: "Current revision from manual proposals"},
					{Name: "idempotency-key", Required: true, Type: "non-empty-uuid", BodyName: "idempotencyKey", Description: "Request GUID. Reuse only on an identical retry"},
					{Name: "action", Type: "string", Required: true, AllowedValues: []string{"correct", "exclude", "defer", "restore", "submit", "withdraw"}, Description: "correct, exclude, defer, restore, submit or withdraw"},
					{Name: "proposal-guid", Type: "stringSlice", BodyName: "proposalGuids", MaxItems: 100, Default: []string{}, Description: "Repeat for each proposal GUID. Omit for withdraw"},
					{Name: "correction-file", Type: "string", BodyName: "correction", JSONFile: true, Description: "Only for correct. JSON object with changed proposal fields"},
				},
			},
			{
				Name: "pages", Description: "List original page numbers and any need for visual review",
				HTTPMethod: "GET", RESTPath: "{reviewGuid}/pages", ToolName: "UteamupManualPages",
				Args: []ArgDef{review}, RejectExtraArgs: true, DisableResponseExport: true,
				Flags: []FlagDef{
					{Name: "page", Type: "int", Default: 1, Description: "Result batch from 1 to 1000"},
					{Name: "page-size", BodyName: "pageSize", Type: "int", Default: 50, Description: "Results per batch from 1 to 100"},
				},
			},
		},
	})
}

// Reject document content, internal IDs and duplicate source versions before any request.
// The API independently enforces visibility, version, asset and actor boundaries.
func validateManualRequest(action Action, args map[string]any) error {
	switch action.ToolName {
	case "UteamupManualRevise":
		return validateManualRevision(args)
	case "UteamupManualPages", "UteamupManualProposals":
		limit := 1000
		if action.ToolName == "UteamupManualProposals" {
			limit = 2000
		}
		page, _ := args["page"].(int)
		size, _ := args["pageSize"].(int)
		if page < 1 || page > limit || size < 1 || size > 100 {
			return fmt.Errorf("manual %s requires --page 1..%d and --page-size 1..100", action.Name, limit)
		}
	case "UteamupManualRead":
		items, ok := args["sources"].([]any)
		if !ok || len(items) < 1 || len(items) > 8 {
			return fmt.Errorf("--sources-file must contain one to eight document references")
		}
		seen := make(map[string]bool, len(items))
		for i, item := range items {
			source, _ := item.(map[string]any)
			guid, _ := source["documentGuid"].(string)
			raw, ok := source["version"].(json.Number)
			version, err := raw.Int64()
			key := strings.ToLower(guid)
			if len(source) != 2 || !uuidValuePattern.MatchString(guid) || key == emptyUUIDValue ||
				seen[key] || !ok || err != nil || version < 1 || version > 2147483647 {
				return fmt.Errorf("item %d in --sources-file requires only a distinct documentGuid and a positive integer version", i+1)
			}
			seen[key] = true
		}
	}
	return nil
}

func validateManualRevision(args map[string]any) error {
	revision, _ := args["revision"].(int)
	action, _ := args["action"].(string)
	ids, ok := args["proposalGuids"].([]string)
	if revision < 1 || revision > 2147483647 || !ok || len(ids) > 100 || (action == "withdraw") != (len(ids) == 0) {
		return fmt.Errorf("manual revise requires a current revision and one to 100 proposal GUIDs, or none to withdraw")
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		key := strings.ToLower(id)
		if !uuidValuePattern.MatchString(id) || key == emptyUUIDValue || seen[key] {
			return fmt.Errorf("--proposal-guid must be a distinct non-empty GUID")
		}
		seen[key] = true
	}
	raw, provided := args["correction"]
	if action != "correct" {
		if provided {
			return fmt.Errorf("--correction-file is valid only for correct")
		}
		return nil
	}
	fields, ok := raw.(map[string]any)
	if !ok || len(fields) == 0 || len(ids) != 1 {
		return fmt.Errorf("correct requires one proposal and a non-empty --correction-file")
	}
	for name, value := range fields {
		switch name {
		case "name", "meterUnit", "listKind", "productNumber", "manufacturer", "unit":
			text, ok := value.(string)
			if !ok || strings.TrimSpace(text) == "" || len(text) > 1024 {
				return fmt.Errorf("invalid text in manual correction")
			}
		case "calendarIntervalDays", "meterInterval", "minutes":
			number, ok := value.(json.Number)
			n, err := number.Int64()
			if !ok || err != nil || n < 1 || n > 100000000 {
				return fmt.Errorf("expected a positive integer in manual correction")
			}
		case "quantity":
			number, ok := value.(json.Number)
			n, err := number.Float64()
			if !ok || err != nil || n <= 0 || n > 1000000 {
				return fmt.Errorf("invalid quantity in manual correction")
			}
		default:
			return fmt.Errorf("manual correction contains an unsupported field")
		}
	}
	return nil
}
