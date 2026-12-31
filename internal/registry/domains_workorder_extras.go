package registry

func init() {
	// The template list filters by project ownership: --project-guid returns only
	// the templates owned by that project or project template, and without it the
	// general library, which excludes template-owned workorder templates, is listed.
	workorderTemplateActions := crudActions("WorkorderTemplate")
	for index := range workorderTemplateActions {
		if workorderTemplateActions[index].Name == "list" {
			workorderTemplateActions[index].Flags = append(workorderTemplateActions[index].Flags,
				FlagDef{Name: "name-filter", BodyName: "nameFilter", Description: "Filter by template name, or search multiple fields with --worker-picker", Type: "string"},
				FlagDef{Name: "worker-picker", BodyName: "workerPicker", Description: "WorkerTemplatePicker Preview. Active library only. Up to 12 words and 100 characters in --name-filter. Omit --project-guid", Type: "bool"},
				FlagDef{Name: "project-guid", BodyName: "projectGuid", Description: "Only templates owned by this project or project template (GUID); omit to list the general template library", Type: "uuid"})
		}
	}
	workorderTemplateActions = withReferenceArchive(workorderTemplateActions, "work order template", "templates", "WorkOrderTemplate.Delete")
	Register(&Domain{Name: "workorder-template", Aliases: []string{"wot"}, Description: "Manage work order templates", Actions: append(workorderTemplateActions,
		Action{
			Name:              "active",
			Description:       "List bounded active tenant workorder templates",
			ToolName:          "UteamupWorkorderTemplateGetActive",
			UseDomainBasePath: true,
			HTTPMethod:        "GET",
			Flags: []FlagDef{
				{Name: "page", Short: "p", Description: "Page number", Default: 1, Type: "int"},
				{Name: "page-size", Short: "s", Description: "Items per page (max 100)", Default: 20, Type: "int"},
				{Name: "is-active", Description: "Only return active templates", Default: true, Type: "bool"},
				{Name: "sort-by", Description: "Sort field", Default: "Name", Type: "string"},
				{Name: "sort-order", Description: "Sort order: asc or desc", Default: "asc", Type: "string"},
			},
		},
		Action{
			Name:        "create-workorder",
			Description: "Create an open work order from an active template, with optional scalar and public-GUID relationship overrides.",
			ToolName:    "UteamupWorkorderTemplateCreateFromTemplateByGuid",
			HTTPMethod:  "POST",
			RESTPath:    "{templateGuid}/create-workorder",
			Flags: []FlagDef{
				{Name: "template", BodyName: "templateGuid", Description: "Public GUID of the workorder template (required)", Required: true, Type: "string"},
				{Name: "name", Description: "Optional override for the new work order name", Type: "string"},
				{Name: "description", Description: "Optional override for the new work order description", Type: "string"},
				{Name: "maintenance-type", BodyName: "maintenanceType", Description: "Optional EN 13306 maintenance type number", Type: "int"},
				{Name: "status", Description: "Optional work order status override", Type: "int"},
				{Name: "priority", Description: "Optional priority override (1=Low … 5=Critical)", Type: "int"},
				{Name: "notes", Description: "Optional notes override", Type: "string"},
				{Name: "asset-guid", BodyName: "assetGuid", Description: "Optional single asset public GUID", Type: "string"},
				{Name: "asset-guids", BodyName: "assetGuids", Description: "Complete asset GUID set; empty clears and omission inherits", Type: "stringSlice"},
				{Name: "part-guids", BodyName: "partGuids", Description: "Complete part GUID set", Type: "stringSlice"},
				{Name: "tool-guids", BodyName: "toolGuids", Description: "Complete tool GUID set", Type: "stringSlice"},
				{Name: "chemical-guids", BodyName: "chemicalGuids", Description: "Complete chemical GUID set", Type: "stringSlice"},
				{Name: "task-list-guids", BodyName: "taskListGuids", Description: "Complete task-list GUID set", Type: "stringSlice"},
				{Name: "check-list-guids", BodyName: "checkListGuids", Description: "Complete checklist GUID set", Type: "stringSlice"},
				{Name: "location-guid", BodyName: "locationGuid", Description: "Optional location public GUID", Type: "string"},
				{Name: "location-floor-guid", BodyName: "locationFloorGuid", Description: "Optional floor or area public GUID", Type: "string"},
				{Name: "primary-assignee-guid", BodyName: "primaryAssigneeGuid", Description: "Optional tenant-user public GUID", Type: "string"},
				{Name: "leave-unassigned", BodyName: "leaveUnassigned", Description: "Suppress the template/current-user assignee fallback", Type: "bool"},
				{Name: "stop-required", BodyName: "stopRequired", Description: "Optional equipment-stop override", Type: "bool"},
				{Name: "estimated-duration", BodyName: "estimatedDuration", Description: "Optional TimeSpan duration, for example 02:30:00", Type: "string"},
				{Name: "estimated-cost", BodyName: "estimatedCost", Description: "Optional non-negative estimated cost", Type: "float"},
				{Name: "start-date-utc", BodyName: "startDateUtc", Description: "Optional ISO-8601 UTC start", Type: "string"},
				{Name: "due-date-utc", BodyName: "dueDateUtc", Description: "Optional ISO-8601 UTC due time", Type: "string"},
				{Name: "create-prerequisites", BodyName: "createPrerequisites", Description: "Also create and link the template's prerequisite workorders", Type: "bool"},
				{Name: "idempotency-key", HeaderName: "Idempotency-Key", Description: "Stable retry key for this create", Type: "string"},
			},
		},
		Action{
			Name:        "run-schedule-now",
			Description: "Generate one workorder right now from a configured template schedule (the manual \"Generate now\" QA action). Reuses the existing template-to-workorder path, updates LastCreatedDate / WorkordersCreated / LastGeneratedWorkorderGuid on the schedule, and does NOT advance NextCreateDate.",
			ToolName:    "UteamupWorkorderTemplateRunScheduleNow",
			HTTPMethod:  "POST",
			RESTPath:    "schedules/{scheduleGuid}/runnow",
			Args: []ArgDef{
				{Name: "scheduleGuid", Description: "External GUID of the workorder-template schedule (required)", Required: true, Type: "string"},
			},
		},
		Action{
			Name:        "schedule-list",
			Description: "List a template's schedules with active state, next creation date and generated workorder count.",
			ToolName:    "UteamupWorkorderTemplateScheduleList",
			HTTPMethod:  "GET",
			RESTPath:    "{templateGuid}/schedules",
			Flags: []FlagDef{
				{Name: "template", BodyName: "templateGuid", Description: "Public GUID of the workorder template (required)", Required: true, Type: "string"},
			},
		},
		Action{
			Name:        "schedule-create",
			Description: "Create a recurring schedule on a template. Refused with the current count and the maximum when the plan quota or the per-template cap is reached.",
			ToolName:    "UteamupWorkorderTemplateScheduleCreate",
			HTTPMethod:  "POST",
			RESTPath:    "schedules",
			Flags: []FlagDef{
				{Name: "template", BodyName: "workorderTemplateGuid", Description: "Public GUID of the workorder template (required)", Required: true, Type: "string"},
				{Name: "name", Description: "Schedule name (required)", Required: true, Type: "string"},
				{Name: "description", Description: "Optional description", Type: "string"},
				{Name: "recurrence-type", BodyName: "recurrenceType", Description: "none, hourly, daily, weekly, monthly or yearly", Default: "monthly", Type: "string"},
				{Name: "recurrence-interval", BodyName: "recurrenceInterval", Description: "Repeat every N units of the recurrence type", Default: 1, Type: "int"},
				{Name: "start-date", BodyName: "startDate", Description: "First occurrence, ISO-8601 (required)", Required: true, Type: "string"},
				{Name: "end-date", BodyName: "endDate", Description: "Optional last date, ISO-8601", Type: "string"},
				{Name: "scheduled-time", BodyName: "scheduledTime", Description: "Time of day HH:mm", Type: "string"},
				{Name: "day-of-month", BodyName: "dayOfMonth", Description: "Monthly: day of month 1-31", Type: "int"},
				{Name: "month-of-year", BodyName: "monthOfYear", Description: "Yearly: month 1-12", Type: "int"},
			},
		},
		Action{
			Name:        "analysis-preview",
			Description: "Preview how many completed workorders are linked to a template and the AI-credit cost to analyze them (5 credits each). Does NOT charge credits.",
			ToolName:    "UteamupWorkorderTemplateAnalyzePreview",
			HTTPMethod:  "GET",
			RESTPath:    "{templateGuid}/analysis/preview",
			Flags: []FlagDef{
				{Name: "template", BodyName: "templateGuid", Description: "Public GUID of the workorder template (required)", Required: true, Type: "string"},
			},
		},
		Action{
			Name:        "analyze",
			Description: "Analyze a template's completed workorders with AI and return suggested enhancements (description, checklist/task lists, tools/chemicals, estimated duration/cost). Charges 5 AI credits per analyzed workorder; preview first with analysis-preview.",
			ToolName:    "UteamupWorkorderTemplateAnalyze",
			HTTPMethod:  "POST",
			RESTPath:    "{templateGuid}/analysis/analyze",
			Flags: []FlagDef{
				{Name: "template", BodyName: "templateGuid", Description: "Public GUID of the workorder template (required)", Required: true, Type: "string"},
			},
		},
	)})
	Register(&Domain{
		Name:        "workorder-signature",
		Description: "Manage work order signatures",
		Actions: []Action{
			{
				Name:        "summary",
				Description: "Get the signature summary for a work order by public GUID",
				ToolName:    "UteamupSignatureGetSummary",
				MCPOnly:     true,
				Args: []ArgDef{
					{Name: "workorderGuid", Description: "Work order public GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "compute-requirements",
				Description: "Preview signature requirements for a work order by public GUID",
				ToolName:    "UteamupSignatureComputeRequirements",
				MCPOnly:     true,
				Args: []ArgDef{
					{Name: "workorderGuid", Description: "Work order public GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "create-requirements",
				Description: "Create configured signature requirements for a work order by public GUID",
				ToolName:    "UteamupSignatureCreateRequirements",
				MCPOnly:     true,
				Args: []ArgDef{
					{Name: "workorderGuid", Description: "Work order public GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "assign-signer",
				Description: "Assign a signer to a work order using a reviewed GUID-only model",
				ToolName:    "UteamupSignatureAssignSigner",
				MCPOnly:     true,
				Args: []ArgDef{
					{Name: "workorderGuid", Description: "Work order public GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "request-file", Short: "f", BodyName: "model", Description: "JSON file containing signerGuid, contactGuid, or signerGroupGuid assignment details", Required: true, Type: "string", JSONFile: true},
				},
			},
			{
				Name:        "remove-signer",
				Description: "Remove a signature requirement by public GUID",
				ToolName:    "UteamupSignatureRemoveSigner",
				MCPOnly:     true,
				Args: []ArgDef{
					{Name: "requirementGuid", Description: "Signature requirement public GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "settings",
				Description: "Get tenant signature settings",
				ToolName:    "UteamupSignatureGetSettings",
				MCPOnly:     true,
			},
			{
				Name:        "dashboard",
				Description: "Get the tenant signature dashboard",
				ToolName:    "UteamupSignatureGetDashboard",
				MCPOnly:     true,
			},
			{
				Name:        "analytics",
				Description: "Get signature analytics for an ISO-8601 date range",
				ToolName:    "UteamupSignatureGetAnalytics",
				MCPOnly:     true,
				Flags: []FlagDef{
					{Name: "start-date", BodyName: "startDate", Description: "Analytics period start in ISO-8601 format", Required: true, Type: "string"},
					{Name: "end-date", BodyName: "endDate", Description: "Analytics period end in ISO-8601 format", Required: true, Type: "string"},
				},
			},
		},
	})
	Register(&Domain{Name: "workorder-watchlist", Description: "Manage work order watchlists", Actions: crudActions("WorkorderWatchlist")})
	Register(&Domain{Name: "tasklist", Aliases: []string{"tasks"}, Description: "Manage task lists and required work-order type policies", APIPath: "/api/tasklist",
		Actions: withRecordArchive(listTemplateActions("Tasklist"), "task list", "task lists", "TaskList.Delete")})
	Register(&Domain{Name: "checklist", Aliases: []string{"checklists"}, Description: "Manage conditional checklists and required work-order type policies", APIPath: "/api/checklist",
		Actions: withRecordArchive(listTemplateActions("Checklist"), "checklist", "checklists", "Checklist.Delete")})
	Register(&Domain{Name: "language", Aliases: []string{"lang"}, Description: "Language utilities (AI translation)", Actions: []Action{
		{
			Name:        "translate",
			Description: "Translate authored content into other languages using AI. Charges 2 AI credits per target language (supported: en, is, pl, de, es).",
			ToolName:    "UteamupLanguageTranslate",
			HTTPMethod:  "POST",
			RESTPath:    "translate",
			Flags: []FlagDef{
				{Name: "source-text", BodyName: "sourceText", Description: "The text to translate (required)", Required: true, Type: "string"},
				{Name: "source-lang", BodyName: "sourceLanguage", Description: "Source language code: en|is|pl|de|es (required)", Required: true, Type: "string"},
				{Name: "target-langs", BodyName: "targetLanguages", Description: "Target language codes — repeatable or comma-separated (subset of en|is|pl|de|es)", Required: true, Type: "stringSlice"},
			},
		},
	}})
}
