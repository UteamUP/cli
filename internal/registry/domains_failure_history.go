package registry

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf16"
)

const (
	failureHistoryProposeTool = "UteamupFailureHistoryPropose"
	failureHistoryGroupsTool  = "UteamupFailureHistoryGroups"
	failureHistoryAssetTool   = "UteamupFailureHistoryAsset"

	failureHistoryMaxPage       = 1000000
	failureHistoryMaxPageSize   = 100
	failureHistoryMaxAssetQuery = 100
)

func failureHistoryPaging() []FlagDef {
	return []FlagDef{
		{Name: "page", Short: "p", QueryName: "page", Description: "Page number, from 1", Default: 1, Type: "int"},
		{Name: "page-size", Short: "s", QueryName: "pageSize", Description: "Items per page (1-100)", Default: 30, Type: "int"},
	}
}

// Decisions are made by a signed-in person on the web, so no decision action exists here.
func init() {
	Register(&Domain{
		Name:        "failure-history",
		Description: "Find failures in old completed work orders. A person approves the groups on the web",
		APIPath:     "/api/failure-history",
		Actions: []Action{
			{
				Name:        "propose",
				Description: "Count old work orders that could be classified (default), or queue them for overnight classification with --queue. At most 500 per call. Example: propose --since 2023 --dry-run --asset-query pump",
				ToolName:    failureHistoryProposeTool, HTTPMethod: "POST", RESTPath: "propose",
				RejectExtraArgs: true,
				Flags: []FlagDef{
					{Name: "since", BodyName: "sinceUtc", Type: "string", Required: true, Description: "Start of the period in UTC: YYYY, YYYY-MM-DD or an RFC 3339 time"},
					{Name: "asset-query", Type: "string", Description: "Only machines whose name, model or type matches this text (max 100 characters)"},
					{Name: "dry-run", Type: "bool", Default: true, Description: "Only count; nothing is queued. To queue, use --queue instead"},
					{Name: "queue", Type: "bool", Description: "Queue the work orders for overnight classification. Cannot be combined with --dry-run"},
				},
			},
			{
				Name:        "groups",
				Description: "List groups waiting for a person's review, with example GUIDs. Approve or reject them on the web",
				ToolName:    failureHistoryGroupsTool, HTTPMethod: "GET", RESTPath: "groups",
				RejectExtraArgs: true,
				Flags:           failureHistoryPaging(),
			},
			{
				Name:        "asset",
				Description: "List approved historical failures for one machine",
				ToolName:    failureHistoryAssetTool, HTTPMethod: "GET", RESTPath: "assets/{assetGuid}",
				RejectExtraArgs: true,
				Args:            []ArgDef{{Name: "assetGuid", Type: "non-empty-uuid", Required: true, Description: "Public asset GUID"}},
				Flags:           failureHistoryPaging(),
			},
		},
	})
}

// prepareFailureHistory checks a request before it is sent. dryRunSet tells an
// explicit --dry-run apart from its default.
func prepareFailureHistory(action Action, body, query map[string]any, dryRunSet bool, now time.Time) error {
	switch action.ToolName {
	case failureHistoryGroupsTool, failureHistoryAssetTool:
		if page, _ := query["page"].(int); page < 1 || page > failureHistoryMaxPage {
			return fmt.Errorf("invalid --page: must be between 1 and %d", failureHistoryMaxPage)
		}
		if size, _ := query["pageSize"].(int); size < 1 || size > failureHistoryMaxPageSize {
			return fmt.Errorf("invalid --page-size: must be between 1 and %d", failureHistoryMaxPageSize)
		}
		return nil
	case failureHistoryProposeTool:
	default:
		return nil
	}

	raw, _ := body["sinceUtc"].(string)
	since, err := parseFailureHistorySince(raw)
	if err != nil {
		return err
	}
	if since.After(now) {
		return fmt.Errorf("invalid --since: must not be in the future")
	}
	body["sinceUtc"] = since.Format(time.RFC3339Nano)

	if value, given := body["assetQuery"]; given {
		text := strings.TrimSpace(fmt.Sprint(value))
		if text == "" {
			return fmt.Errorf("--asset-query cannot be empty; omit it to include every machine")
		}
		// The API counts UTF-16 code units.
		if len(utf16.Encode([]rune(text))) > failureHistoryMaxAssetQuery {
			return fmt.Errorf("--asset-query accepts at most %d characters", failureHistoryMaxAssetQuery)
		}
		body["assetQuery"] = text
	}

	queue, _ := body["queue"].(bool)
	dryRun, _ := body["dryRun"].(bool)
	delete(body, "queue")
	if queue && dryRunSet && dryRun {
		return fmt.Errorf("use either --dry-run or --queue")
	}
	if !queue && !dryRun {
		return fmt.Errorf("pass --queue to queue work orders for classification")
	}
	body["dryRun"] = !queue
	return nil
}

func parseFailureHistorySince(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{"2006", time.DateOnly, time.RFC3339} {
		if parsed, err := time.Parse(layout, value); err == nil && parsed.UTC().Year() >= 1900 {
			return parsed.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid --since: use YYYY, YYYY-MM-DD or an RFC 3339 time, from 1900")
}
