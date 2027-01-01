package registry

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/uteamup/cli/internal/output"
)

const (
	maintenanceTuningAPIPath     = "/api/maintenance-tuning"
	maintenanceTuningListTool    = "UteamupMaintenanceTuningList"
	maintenanceTuningPreviewTool = "UteamupMaintenanceTuningPreview"
	iotRuleReplayTool            = "UteamupIotRuleReplay"
)

// maintenanceTuningActions are reads only. Approving a proposal or taking one back needs a
// signed-in person in UteamUP, so neither has a command here.
func maintenanceTuningActions() []Action {
	return []Action{
		{
			Group: "tuning", Name: "list",
			Description: "Preview. List stored interval proposals with the counts behind each one. Without --status: open proposals and running trials",
			ToolName:    maintenanceTuningListTool, HTTPMethod: "GET", RESTBasePath: maintenanceTuningAPIPath, RESTPath: "proposals",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "status", QueryName: "status", Type: "string", Description: "Proposed, Trial, Kept, RolledBack, Dismissed or Superseded",
					AllowedValues: []string{"Proposed", "Trial", "Kept", "RolledBack", "Dismissed", "Superseded"}},
				{Name: "asset-guid", QueryName: "assetGuid", Type: "non-empty-uuid", Description: "Only this asset"},
				{Name: "page", QueryName: "page", Type: "int", Default: 1, Description: "Page number from 1"},
				{Name: "page-size", QueryName: "pageSize", Type: "int", Default: 25, Description: "Proposals per page, 1-100"},
			},
		},
		{
			Group: "tuning", Name: "preview",
			Description: "Preview. Show the old and new schedule for one proposal and why approval would be refused. Changes nothing",
			ToolName:    maintenanceTuningPreviewTool, HTTPMethod: "GET", RESTBasePath: maintenanceTuningAPIPath, RESTPath: "proposals/{proposalGuid}/preview",
			RejectExtraArgs: true,
			Args:            []ArgDef{{Name: "proposalGuid", Required: true, Type: "non-empty-uuid", Description: "Proposal GUID from tuning list"}},
		},
		{
			Name:        "check",
			Description: "Preview. Show which of an asset's known failures its maintenance plans cover and which are missing",
			ToolName:    "UteamupMaintenancePlanCheck", HTTPMethod: "GET", RESTBasePath: maintenanceTuningAPIPath, RESTPath: "assets/{assetGuid}/check",
			RejectExtraArgs: true,
			Args:            []ArgDef{{Name: "assetGuid", Required: true, Type: "non-empty-uuid", Description: "Asset GUID"}},
		},
	}
}

func iotRuleReplayAction() Action {
	return Action{
		Group: "rule", Name: "replay",
		Description: "Preview. Test a saved rule on recorded readings. Saves nothing and sends no alarm",
		ToolName:    iotRuleReplayTool, HTTPMethod: "GET", RESTBasePath: iotDeviceAPIPath, RESTPath: "rules/{ruleGuid}/replay",
		RejectExtraArgs: true,
		Args:            []ArgDef{{Name: "ruleGuid", Required: true, Type: "non-empty-uuid", Description: "IoT rule GUID"}},
		Flags:           []FlagDef{{Name: "days", QueryName: "days", Type: "int", Default: 90, Description: "Days of history, 1-90"}},
	}
}

func validateMaintenanceTuningQuery(action Action, query map[string]any) error {
	inRange := func(name, flag string, maximum int) error {
		value, ok := query[name].(int)
		if !ok || value < 1 || (maximum > 0 && value > maximum) {
			if maximum == 0 {
				return fmt.Errorf("invalid --%s: must be 1 or greater", flag)
			}
			return fmt.Errorf("invalid --%s: must be between 1 and %d", flag, maximum)
		}
		return nil
	}
	switch action.ToolName {
	case maintenanceTuningListTool:
		if err := inRange("page", "page", 0); err != nil {
			return err
		}
		return inRange("pageSize", "page-size", 100)
	case iotRuleReplayTool:
		return inRange("days", "days", 90)
	}
	return nil
}

// showUnknownValues restores fields the API leaves out when it has no value, so a missing
// count is never read as zero: null in JSON and YAML, the word "unknown" in a table.
// Other actions, and responses of another shape, pass through unchanged.
func showUnknownValues(action Action, result json.RawMessage, format output.Format) json.RawMessage {
	var fields []string
	switch action.ToolName {
	case maintenanceTuningListTool, maintenanceTuningPreviewTool:
		fields = []string{"minutesSavedPerYear"}
	case iotRuleReplayTool:
		fields = []string{"alarmCount", "suppressedCount", "alarmsPerWeek"}
	default:
		return result
	}
	var root map[string]any
	decoder := json.NewDecoder(bytes.NewReader(result))
	decoder.UseNumber()
	if err := decoder.Decode(&root); err != nil || root == nil {
		return result
	}

	table := format == output.FormatTable
	mark := func(record map[string]any) {
		for _, field := range fields {
			if record[field] != nil {
				continue
			}
			record[field] = nil
			if table {
				record[field] = "unknown"
			}
		}
	}
	switch action.ToolName {
	case maintenanceTuningListTool:
		items, _ := root["items"].([]any)
		for _, item := range items {
			if record, ok := item.(map[string]any); ok {
				mark(record)
			}
		}
	case maintenanceTuningPreviewTool:
		proposal, ok := root["proposal"].(map[string]any)
		if !ok {
			return result
		}
		mark(proposal)
		if table {
			// A table cell would cut the nested proposal short, so give its fields their own rows.
			delete(root, "proposal")
			for key, value := range proposal {
				if _, taken := root[key]; !taken {
					root[key] = value
				}
			}
		}
	default:
		mark(root)
	}
	marked, err := json.Marshal(root)
	if err != nil {
		return result
	}
	return marked
}
