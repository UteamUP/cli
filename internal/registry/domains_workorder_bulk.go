package registry

import (
	"fmt"
	"strings"
	"time"
)

func workorderMovePreview() Action {
	return Action{
		Group: "bulk", Name: "preview", Description: "Preview a change of start day, keeping company-local start times and deadlines. Review all skipped items before applying.",
		ToolName: "UteamupWorkorderBulkPreview", HTTPMethod: "POST", RESTPath: "bulk/preview",
		JSONBody: true, RejectExtraArgs: true, DisableResponseExport: true,
		SensitiveBodyFields: []string{"workorderGuids", "locationGuid", "tagGuid"},
		Flags: []FlagDef{
			{Name: "workorder-guid", BodyName: "workorderGuids", Type: "stringSlice", MaxItems: 250, Description: "Repeat or comma-separate 1-250 public work order GUIDs"},
			{Name: "selection-json", BodyName: "selectionFile", JSONFile: true, Type: "string", Description: "Use a file containing a JSON array of 1-250 GUIDs instead of --workorder-guid"},
			{Name: "source-date", BodyName: "sourceDate", Type: "string", Description: "Select up to 250 visible work orders starting on this company-local day (YYYY-MM-DD) instead of giving a list"},
			{Name: "location-guid", BodyName: "locationGuid", Type: "non-empty-uuid", Description: "Narrow --source-date to this active location (Location.View)"},
			{Name: "tag-guid", BodyName: "tagGuid", Type: "non-empty-uuid", Description: "Narrow --source-date to this active tag (Tag.View)"},
			{Name: "target-date", BodyName: "targetDate", Type: "string", Required: true, Description: "Company calendar day in YYYY-MM-DD format"},
		},
	}
}

func workorderMoveConfirmation(verb, tool, summary string) Action {
	return Action{
		Group: "bulk", Name: verb, Description: "Preview. " + summary + ". Requires a signed-in person.",
		ToolName: tool, HTTPMethod: "POST", RESTPath: "bulk/" + verb,
		JSONBody: true, RejectExtraArgs: true, DisableResponseExport: true,
		SensitiveBodyFields: []string{"receiptGuid"},
		Flags: []FlagDef{
			{Name: "receipt-guid", BodyName: "receiptGuid", Type: "non-empty-uuid", Required: true, Description: "Receipt GUID from the previous step. Retry with the same value."},
			{Name: "confirm", BodyName: "confirmed", Type: "bool", Required: true, MustBeTrue: true, Description: "Confirm the reviewed batch"},
		},
	}
}

func validateWorkorderMoveAction(action Action, args map[string]any) error {
	if action.ToolName != "UteamupWorkorderBulkPreview" {
		return nil
	}
	date, _ := args["targetDate"].(string)
	day, err := time.Parse("2006-01-02", date)
	if err != nil || day.Year() < 2000 || day.Year() > 9998 {
		return fmt.Errorf("choose a valid --target-date in YYYY-MM-DD format (2000-9998)")
	}
	ids, hasList := args["workorderGuids"].([]string)
	file, hasFile := args["selectionFile"]
	if value, byDate := args["sourceDate"]; byDate {
		source, _ := value.(string)
		from, err := time.Parse("2006-01-02", source)
		if err != nil || from.Year() < 2000 || from.Year() > 9998 || from.Equal(day) {
			return fmt.Errorf("choose a valid --source-date in YYYY-MM-DD format (2000-9998) different from the target")
		}
		if hasList || hasFile {
			return fmt.Errorf("--source-date cannot be combined with a selection list or file")
		}
		return nil
	}
	if _, present := args["locationGuid"]; present {
		return fmt.Errorf("--location-guid requires --source-date")
	}
	if _, present := args["tagGuid"]; present {
		return fmt.Errorf("--tag-guid requires --source-date")
	}
	if hasList == hasFile {
		return fmt.Errorf("choose one of --workorder-guid, --selection-json or --source-date")
	}
	if hasFile {
		list, ok := file.([]any)
		if !ok || len(list) > 250 {
			return fmt.Errorf("the selection must be a JSON array of 1-250 GUIDs")
		}
		for _, entry := range list {
			id, _ := entry.(string)
			ids = append(ids, id)
		}
		delete(args, "selectionFile")
	}
	if len(ids) < 1 || len(ids) > 250 {
		return fmt.Errorf("select 1-250 work orders")
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		key := strings.ToLower(id)
		if !uuidValuePattern.MatchString(id) || key == emptyUUIDValue || seen[key] {
			return fmt.Errorf("select distinct non-empty work order GUIDs")
		}
		seen[key] = true
	}
	args["workorderGuids"] = ids
	return nil
}
