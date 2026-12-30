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
	case "UteamupManualPages":
		page, _ := args["page"].(int)
		size, _ := args["pageSize"].(int)
		if page < 1 || page > 1000 || size < 1 || size > 100 {
			return fmt.Errorf("manual pages requires --page 1..1000 and --page-size 1..100")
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
