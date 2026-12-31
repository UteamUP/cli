package registry

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Asset maintenance plans use their existing external GUIDs at every public
// boundary. The routes mirror AssetMaintenancePlanController exactly; the
// generic CRUD registry is intentionally not used because it assumes an
// integer `id` argument and a different API base path.
func init() {
	planFlags := []FlagDef{
		{Name: "name", Description: "Maintenance plan name", Required: true, Type: "string"},
		{Name: "description", Description: "Optional maintenance plan description", Type: "string"},
		{Name: "is-active", BodyName: "isActive", Description: "Whether the maintenance plan is active", Default: true, Type: "bool"},
		{Name: "template-external-guid", BodyName: "templateExternalGuid", Description: "Optional reusable template version external GUID", Type: "string"},
		{Name: "effective-date", BodyName: "effectiveDate", Description: "Mid-life calendar anchor in ISO-8601 UTC", Type: "string"},
		{Name: "baseline-meter-value", BodyName: "baselineMeterValue", Description: "Known meter value at onboarding", Type: "float"},
		{Name: "baseline-meter-date", BodyName: "baselineMeterDate", Description: "Meter baseline timestamp in ISO-8601 UTC", Type: "string"},
		{Name: "baseline-meter-attribute-external-guid", BodyName: "baselineMeterAttributeExternalGuid", Description: "Meter attribute external GUID for the onboarding baseline", Type: "string"},
		{Name: "consolidation-window-days", BodyName: "consolidationWindowDays", Description: "Compatible-work consolidation window in days", Type: "int"},
		{Name: "due-trigger-policy", BodyName: "dueTriggerPolicy", Description: "Due policy: 0=earliest valid trigger wins", Default: 0, Type: "int"},
		{Name: "nesting-policy", BodyName: "nestingPolicy", Description: "Nesting policy: 0=independent, 1=skip shorter when longer due", Default: 0, Type: "int"},
		{Name: "scheduling-horizon-days", BodyName: "schedulingHorizonDays", Description: "Nested scheduling horizon in days", Default: 14, Type: "int"},
		{Name: "cycle-start-offset", BodyName: "cycleStartOffset", Description: "Months to wait before shorter nested work is eligible", Default: 0, Type: "int"},
	}

	itemFlags := []FlagDef{
		{Name: "name", Description: "Maintenance plan item name", Required: true, Type: "string"},
		{Name: "trigger-type", BodyName: "triggerType", Description: "Trigger type: 0=calendar, 1=meter, 2=inspection result, 3=IoT alert", Default: 0, Type: "int"},
		{Name: "calendar-interval-days", BodyName: "calendarIntervalDays", Description: "Calendar interval in days (1-3650)", Type: "int"},
		{Name: "frequency-preset", BodyName: "frequencyPreset", Description: "Frequency preset: 0=custom days, 1=weekly, 2=monthly, 3=quarterly, 4=semi-annual, 5=annual", Default: 0, Type: "int"},
		{Name: "parent-item-external-guid", BodyName: "parentItemExternalGuid", Description: "Shorter parent item external GUID for nested frequencies", Type: "string"},
		{Name: "sort-order", BodyName: "sortOrder", Description: "Stable sort order within the plan", Type: "int"},
		{Name: "cycle-multiple", BodyName: "cycleMultiple", Description: "Run every N parent cycles", Default: 1, Type: "int"},
		{Name: "item-external-guid", BodyName: "itemExternalGuid", Description: "Optional client-supplied item GUID for same-request nesting", Type: "string"},
		{Name: "meter-interval-value", BodyName: "meterIntervalValue", Description: "Meter usage interval", Type: "float"},
		{Name: "meter-attribute-definition-external-guid", BodyName: "meterAttributeDefinitionExternalGuid", Description: "Meter attribute definition external GUID", Type: "string"},
		{Name: "required-chemical-items-json", BodyName: "requiredChemicalItemsJson", Description: "Required chemicals as JSON text", Type: "string"},
		{Name: "required-parts-json", BodyName: "requiredPartsJson", Description: "Required parts as JSON text", Type: "string"},
		{Name: "required-tools-json", BodyName: "requiredToolsJson", Description: "Required tools as JSON text", Type: "string"},
		{Name: "workorder-template-external-guid", BodyName: "workorderTemplateExternalGuid", Description: "Optional workorder template external GUID", Type: "string"},
		{Name: "required-for-warranty", BodyName: "isRequiredForWarranty", Description: "Whether completion is required for warranty", Type: "bool"},
		{Name: "required-for-certification", BodyName: "isRequiredForCertification", Description: "Whether completion is required for certification", Type: "bool"},
		{Name: "manual-document-guid", BodyName: "manualDocumentGuid", Description: "Manual (document GUID in this company) the task comes from", Type: "uuid"},
		{Name: "manual-page-number", BodyName: "manualPageNumber", Description: "Page in the manual (1-100000)", Type: "int"},
	}

	templateFlags := []FlagDef{
		{Name: "name", Description: "Reusable maintenance template name", Required: true, Type: "string"},
		{Name: "description", Description: "Optional template description", Type: "string"},
		{Name: "consolidation-window-days", BodyName: "consolidationWindowDays", Description: "Compatible-work consolidation window in days", Type: "int"},
		{Name: "nesting-policy", BodyName: "nestingPolicy", Description: "Nesting policy: 0=independent, 1=skip shorter when longer due", Default: 0, Type: "int"},
		{Name: "scheduling-horizon-days", BodyName: "schedulingHorizonDays", Description: "Nested scheduling horizon in days", Default: 14, Type: "int"},
		{Name: "cycle-start-offset", BodyName: "cycleStartOffset", Description: "Months to wait before shorter nested work is eligible", Default: 0, Type: "int"},
	}

	Register(&Domain{
		Name:        "asset-maintenance-plan",
		Aliases:     []string{"amp", "maintenance-plan"},
		Description: "Manage asset maintenance plans and their items by external GUID",
		APIPath:     "/api/v1/maintenanceplans",
		Actions: withReferenceArchive(append([]Action{
			{
				Name:        "list",
				Description: "List maintenance plans, optionally filtered by asset external GUID",
				ToolName:    "UteamupAssetMaintenancePlanList",
				Flags: []FlagDef{
					{Name: "asset-external-guid", BodyName: "assetExternalGuid", Description: "Optional asset external GUID filter", Type: "string"},
				},
			},
			{
				Name:                "coverage",
				Description:         "Preview: compare visible maintenance on one asset without creating or merging work",
				ToolName:            "UteamupAssetMaintenancePlanCoverage",
				SensitiveBodyFields: []string{"serviceName"},
				HTTPMethod:          "POST",
				RESTPath:            "asset/{assetExternalGuid}/coverage",
				JSONBody:            true,
				RejectExtraArgs:     true,
				Args: []ArgDef{
					{Name: "assetExternalGuid", Description: "Asset external GUID", Required: true, Type: "non-empty-uuid"},
				},
				Flags: []FlagDef{
					{Name: "service-name", BodyName: "serviceName", Description: "Proposed service name", Type: "string"},
					{Name: "workorder-template-guid", BodyName: "workorderTemplateGuid", Description: "Workorder template external GUID", Type: "non-empty-uuid"},
					{Name: "calendar-interval-days", BodyName: "calendarIntervalDays", Description: "Proposed interval in days", Type: "int"},
				},
			},
			{
				Name:        "coverage-move",
				Description: "Preview: bring one independent calendar service forward as a signed-in reviewer. Use the exact item and changeRevision from coverage. API keys cannot approve.",
				HTTPMethod:  "POST", RESTPath: "asset/{assetExternalGuid}/coverage/move", ToolName: "UteamupMaintenanceCoverageMoveHuman",
				JSONBody: true, RejectExtraArgs: true, DisableResponseExport: true,
				SensitiveBodyFields: []string{"serviceName", "reason", "revision", "operationGuid"},
				Args:                []ArgDef{{Name: "assetExternalGuid", Required: true, Type: "non-empty-uuid", Description: "Reviewed asset GUID"}},
				Flags: []FlagDef{
					{Name: "item", BodyName: "itemGuid", Required: true, Type: "non-empty-uuid", Description: "Reviewed calendar item GUID"},
					{Name: "operation", BodyName: "operationGuid", Required: true, Type: "non-empty-uuid", Description: "Fresh GUID for this move, reused only for identical retries"},
					{Name: "revision", Required: true, Type: "string", Description: "Exact changeRevision from coverage"},
					{Name: "service-name", BodyName: "serviceName", Required: true, Type: "string", Description: "Exact service name"},
					{Name: "start-at", BodyName: "startAt", Required: true, Type: "string", Description: "Earlier start in RFC 3339 with a time zone"},
					{Name: "reason", Sensitive: true, Required: true, Type: "string", Description: "Reason for this move. Use --reason-file or --reason-stdin."},
					{Name: "confirm", BodyName: "confirmed", Required: true, MustBeTrue: true, Type: "bool", Description: "Confirm this exact change"},
				},
			},
			{
				Name:        "get",
				Description: "Get a maintenance plan by external GUID",
				ToolName:    "UteamupAssetMaintenancePlanGet",
				RESTPath:    "{planExternalGuid}",
				Args: []ArgDef{
					{Name: "planExternalGuid", Description: "Maintenance plan external GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "create",
				Description: "Create a maintenance plan for an asset external GUID",
				ToolName:    "UteamupAssetMaintenancePlanCreate",
				HTTPMethod:  "POST",
				RESTPath:    "asset/{assetExternalGuid}",
				Args: []ArgDef{
					{Name: "assetExternalGuid", Description: "Asset external GUID", Required: true, Type: "uuid"},
				},
				Flags: planFlags,
			},
			{
				Name:        "update",
				Description: "Update a maintenance plan by external GUID",
				ToolName:    "UteamupAssetMaintenancePlanUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "{planExternalGuid}",
				Args: []ArgDef{
					{Name: "planExternalGuid", Description: "Maintenance plan external GUID", Required: true, Type: "uuid"},
				},
				Flags: planFlags,
			},
			{
				Name:        "delete",
				Description: "Delete a maintenance plan by external GUID",
				ToolName:    "UteamupAssetMaintenancePlanDelete",
				HTTPMethod:  "DELETE",
				RESTPath:    "{planExternalGuid}",
				Args: []ArgDef{
					{Name: "planExternalGuid", Description: "Maintenance plan external GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "items",
				Description: "List the items in a maintenance plan",
				ToolName:    "UteamupAssetMaintenancePlanGetItems",
				HTTPMethod:  "GET",
				RESTPath:    "{planExternalGuid}/items",
				Args: []ArgDef{
					{Name: "planExternalGuid", Description: "Maintenance plan external GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "item-add",
				Description: "Add an item to a maintenance plan",
				ToolName:    "UteamupAssetMaintenancePlanAddItem",
				HTTPMethod:  "POST",
				RESTPath:    "{planExternalGuid}/items",
				Args: []ArgDef{
					{Name: "planExternalGuid", Description: "Maintenance plan external GUID", Required: true, Type: "uuid"},
				},
				Flags: itemFlags,
			},
			{
				Name:        "item-nest",
				Description: "Re-parent an existing item as a longer nested frequency",
				ToolName:    "UteamupAssetMaintenancePlanNestItem",
				HTTPMethod:  "POST",
				RESTPath:    "{planExternalGuid}/items/{itemExternalGuid}/nest",
				Args: []ArgDef{
					{Name: "planExternalGuid", Description: "Maintenance plan external GUID", Required: true, Type: "uuid"},
					{Name: "itemExternalGuid", Description: "Child item external GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "parent-item-external-guid", BodyName: "parentItemExternalGuid", Description: "Shorter parent item external GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "item-update",
				Description: "Update a maintenance plan item by external GUID",
				ToolName:    "UteamupAssetMaintenancePlanUpdateItem",
				HTTPMethod:  "PUT",
				RESTPath:    "items/{itemExternalGuid}",
				Args: []ArgDef{
					{Name: "itemExternalGuid", Description: "Maintenance plan item external GUID", Required: true, Type: "uuid"},
				},
				Flags: itemFlags,
			},
			{
				Name:        "item-delete",
				Description: "Delete a maintenance plan item by external GUID",
				ToolName:    "UteamupAssetMaintenancePlanDeleteItem",
				HTTPMethod:  "DELETE",
				RESTPath:    "items/{itemExternalGuid}",
				Args: []ArgDef{
					{Name: "itemExternalGuid", Description: "Maintenance plan item external GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "template-list",
				Description: "List current or historical reusable maintenance template versions",
				ToolName:    "UteamupAssetMaintenancePlanTemplateList",
				HTTPMethod:  "GET",
				RESTPath:    "templates",
				Flags: []FlagDef{
					{Name: "include-history", BodyName: "includeHistory", Description: "Include superseded template versions", Type: "bool"},
				},
			},
			{
				Name:        "template-get",
				Description: "Get one reusable maintenance template version by external GUID",
				ToolName:    "UteamupAssetMaintenancePlanTemplateGet",
				RESTPath:    "templates/{templateExternalGuid}",
				Args: []ArgDef{
					{Name: "templateExternalGuid", Description: "Template version external GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "template-create",
				Description: "Create a reusable template; use --from-json to include item definitions",
				ToolName:    "UteamupAssetMaintenancePlanTemplateCreate",
				HTTPMethod:  "POST",
				RESTPath:    "templates",
				Flags:       templateFlags,
			},
			{
				Name:        "template-version",
				Description: "Create an immutable template version; use --from-json to include item definitions",
				ToolName:    "UteamupAssetMaintenancePlanTemplateCreateVersion",
				HTTPMethod:  "POST",
				RESTPath:    "templates/{templateExternalGuid}/versions",
				Args: []ArgDef{
					{Name: "templateExternalGuid", Description: "Source template version external GUID", Required: true, Type: "uuid"},
				},
				Flags: templateFlags,
			},
			{
				Name:        "due-projection",
				Description: "Preview deterministic due evidence without writing",
				ToolName:    "UteamupAssetMaintenancePlanDueProjection",
				HTTPMethod:  "GET",
				RESTPath:    "{planExternalGuid}/due-projection",
				Args: []ArgDef{
					{Name: "planExternalGuid", Description: "Maintenance plan external GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "as-of", BodyName: "asOf", Description: "Optional UTC evidence cutoff", Type: "string"},
				},
			},
			{
				Name:        "book",
				Description: "Get the maintenance book for an industry code: plan items grouped by interval, manual pages and parts with missing part numbers",
				ToolName:    "UteamupMaintenanceplanBook",
				HTTPMethod:  "GET",
				RESTPath:    "by-code/{codeGuid}/book",
				Args:        []ArgDef{{Name: "codeGuid", Description: "Industry code GUID", Required: true, Type: "uuid"}},
			},
		}, maintenanceTuningActions()...), "maintenance plan", "maintenance plans", "MaintenancePlan.Delete"),
	})
}

func prepareCalendarMove(action Action, args map[string]any) error {
	if action.ToolName != "UteamupMaintenanceCoverageMoveHuman" {
		return nil
	}
	field := func(key string) string { s, _ := args[key].(string); return s }
	if args["confirmed"] != true || field("assetExternalGuid") == "" {
		return fmt.Errorf("the selected calendar move requires an asset and --confirm")
	}
	for key, limit := range map[string]int{"reason": 500, "serviceName": 256} {
		val := field(key)
		if strings.TrimSpace(val) == "" || len([]rune(val)) > limit || strings.IndexFunc(val, unicode.IsControl) >= 0 {
			return fmt.Errorf("provide a nonempty single-line %s (maximum %d characters)", key, limit)
		}
	}
	if _, err := time.Parse(time.RFC3339, field("startAt")); err != nil {
		return fmt.Errorf("use --start-at with an RFC 3339 timestamp")
	}
	if decoded, err := hex.DecodeString(field("revision")); err != nil || len(decoded) != 32 {
		return fmt.Errorf("use the changeRevision returned by coverage")
	}
	// The path consumes assetExternalGuid. The API checks the independent body reference too.
	args["assetGuid"] = field("assetExternalGuid")
	return nil
}
