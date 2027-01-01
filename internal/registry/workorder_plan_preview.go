package registry

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/output"
)

const (
	planPreviewFlag       = "from-plan"
	planPreviewDryRunFlag = "dry-run"
	// minTimedJobs is the fewest timed jobs for which durations may be shown.
	minTimedJobs = 3
)

// planPreviewInputs are the create flags list-preview also understands. The server
// resolves the plan line's asset and template itself.
var planPreviewInputs = []string{"check-list-guids", "task-list-guids"}

// planPreviewMatchKinds names the numeric form of the server's match kind.
var planPreviewMatchKinds = map[float64]string{
	1: "planLine", 2: "templateAsset", 3: "template", 4: "lists", 5: "assetType",
}

// addWorkorderPlanDryRun lets `workorder create --from-plan <guid> --dry-run` run the
// read-only list-preview action. An incomplete combination is refused before an API
// client exists, so it can never fall through to creating a work order.
func addWorkorderPlanDryRun(cmd *cobra.Command, domain *Domain, create Action, factory APIClientFactory, logger *logging.Logger, outputFormat *string, export *ExportConfig) {
	runCreate := cmd.RunE
	cmd.PreRunE = func(cmd *cobra.Command, args []string) error {
		preview, err := planPreviewRequested(cmd, args, create)
		if err != nil || !preview {
			return err
		}
		// Cobra checks required flags after PreRunE; they belong to a real create.
		for _, flag := range create.Flags {
			delete(cmd.Flags().Lookup(flag.Name).Annotations, cobra.BashCompOneRequiredFlag)
		}
		return nil
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		preview, err := planPreviewRequested(cmd, args, create)
		if err != nil {
			return err
		}
		if !preview {
			return runCreate(cmd, args)
		}
		return runPlanPreview(cmd, domain, factory, logger, outputFormat, export)
	}
}

// isPlanPreviewLine admits the one GUID flag that stays local: it only feeds the preview
// request and must never become a field on a created work order.
func isPlanPreviewLine(action Action, flag FlagDef) bool {
	return action.ToolName == "UteamupWorkorderCreate" && flag.Name == planPreviewFlag && flag.LocalOnly
}

func planPreviewRequested(cmd *cobra.Command, args []string, create Action) (bool, error) {
	fromPlan := cmd.Flags().Changed(planPreviewFlag)
	dryRun, _ := cmd.Flags().GetBool(planPreviewDryRunFlag)
	switch {
	case !fromPlan && !dryRun:
		return false, nil
	case !dryRun:
		return false, fmt.Errorf("--%s only previews a plan line; add --%s. Nothing was created", planPreviewFlag, planPreviewDryRunFlag)
	case !fromPlan:
		return false, fmt.Errorf("--%s requires --%s <planItemGuid>. Nothing was created", planPreviewDryRunFlag, planPreviewFlag)
	case len(args) > 0:
		return false, fmt.Errorf("--%s takes no positional arguments", planPreviewFlag)
	}
	for _, flag := range create.Flags {
		if flag.Name == planPreviewFlag || flag.Name == planPreviewDryRunFlag || containsExact(planPreviewInputs, flag.Name) {
			continue
		}
		if cmd.Flags().Changed(flag.Name) {
			return false, fmt.Errorf("--%s cannot be combined with --%s; the preview does not use it", flag.Name, planPreviewFlag)
		}
	}
	return true, nil
}

func runPlanPreview(cmd *cobra.Command, domain *Domain, factory APIClientFactory, logger *logging.Logger, outputFormat *string, export *ExportConfig) error {
	var preview *Action
	for i := range domain.Actions {
		if domain.Actions[i].Name == "list-preview" {
			action := domain.Actions[i]
			preview = &action
		}
	}
	if preview == nil {
		return fmt.Errorf("workorder list-preview is not available")
	}
	table := output.ParseFormat(*outputFormat) == output.FormatTable
	preview.shapeResult = func(raw json.RawMessage) (json.RawMessage, error) {
		return shapePlanPreview(raw, table)
	}

	request := buildActionCommand(domain, *preview, factory, logger, outputFormat, export)
	planItemGUID, _ := cmd.Flags().GetString(planPreviewFlag)
	planItemGUID = strings.TrimSpace(planItemGUID)
	if !uuidValuePattern.MatchString(planItemGUID) || strings.EqualFold(planItemGUID, emptyUUIDValue) {
		return fmt.Errorf("invalid --%s: must be a non-empty GUID", planPreviewFlag)
	}
	if err := request.Flags().Set("plan-item-guid", planItemGUID); err != nil {
		return err
	}
	for _, name := range planPreviewInputs {
		if !cmd.Flags().Changed(name) {
			continue
		}
		values, _ := cmd.Flags().GetStringSlice(name)
		if err := request.Flags().Set(name, strings.Join(values, ",")); err != nil {
			return err
		}
	}
	return request.RunE(request, nil)
}

// shapePlanPreview names the match kind and withholds durations the viewer should not
// see. Tables get a flat summary because nested objects are cut short there.
func shapePlanPreview(raw json.RawMessage, table bool) (json.RawMessage, error) {
	var response map[string]any
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, fmt.Errorf("reading work order preview: %w", err)
	}
	timing, _ := response["time"].(map[string]any)
	history, _ := timing["history"].(map[string]any)
	if history != nil {
		if kind, ok := history["matchKind"].(float64); ok && planPreviewMatchKinds[kind] != "" {
			history["matchKind"] = planPreviewMatchKinds[kind]
		}
		reason, _ := history["hiddenReason"].(string)
		timed, _ := history["timedJobCount"].(float64)
		if reason != "" || timed < minTimedJobs {
			for _, field := range []string{"minMinutes", "averageMinutes", "maxMinutes", "durationMinutes"} {
				delete(history, field)
			}
		}
	}
	if !table {
		return json.Marshal(response)
	}

	summary := map[string]any{
		"created":    false,
		"checkLists": planPreviewListNames(response["checkLists"]),
		"taskLists":  planPreviewListNames(response["taskLists"]),
	}
	if timing == nil {
		summary["time"] = "not available"
		return json.Marshal(summary)
	}
	for _, field := range []string{"maturity", "listMinutes", "stepsWithTime", "stepsWithoutTime"} {
		summary[field] = timing[field]
	}
	if history == nil {
		summary["history"] = "not available"
	}
	for _, field := range []string{"matchKind", "timedJobCount", "untimedJobCount", "minMinutes", "averageMinutes", "maxMinutes", "hiddenReason"} {
		if value, ok := history[field]; ok && value != nil {
			summary[field] = value
		}
	}
	return json.Marshal(summary)
}

func planPreviewListNames(value any) string {
	lists, _ := value.([]any)
	names := make([]string, 0, len(lists))
	for _, item := range lists {
		if list, ok := item.(map[string]any); ok {
			names = append(names, fmt.Sprint(list["name"]))
		}
	}
	return strings.Join(names, ", ")
}
