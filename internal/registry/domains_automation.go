package registry

func init() {
	// Routes mirror AutomationController (/api/automation/...) and
	// AutomationRuntimeController (/api/automation/{runs,catalog,settings}). Every
	// identifier is a GUID; the int-keyed twins are not exposed here.
	automationGuid := ArgDef{Name: "externalGuid", Description: "Automation GUID", Required: true, Type: "non-empty-uuid"}
	runGuid := ArgDef{Name: "runGuid", Description: "Run GUID", Required: true, Type: "non-empty-uuid"}
	approvalGuid := ArgDef{Name: "requestGuid", Description: "Request GUID from the notification or approvals list (distinct from the workflow run GUID)", Required: true, Type: "non-empty-uuid"}

	repairDecision := []ArgDef{
		automationGuid,
		{Name: "recoveryGuid", Description: "Repair GUID you reviewed with workflow-diagnose", Required: true, Type: "non-empty-uuid"},
		{Name: "expectedUpdatedAt", Description: "expectedUpdatedAt from the same review", Required: true, Type: "string"},
	}
	Register(&Domain{Name: "automation", Aliases: []string{"automations", "workflow", "workflows"}, Description: "Manage automations, publish workflows and follow their runs", APIPath: "/api/automation", Actions: append([]Action{
		{Name: "list", HTTPMethod: "POST", Description: "List automations (paged); archived automations are hidden unless you pass --archived", ToolName: "UteamupAutomationSearch", RESTPath: "search", Args: []ArgDef{
			{Name: "nameFilter", Description: "Partial, case-insensitive name filter", Type: "string"},
			{Name: "pageNumber", Description: "Page number (default 1)", Type: "int"},
			{Name: "pageSize", Description: "Page size (default 10, max 100)", Type: "int"},
		}, Flags: []FlagDef{
			{Name: "project-guid", Description: "Only workflows owned by this project", Type: "non-empty-uuid"},
			{Name: "archived", BodyName: "archived", Description: "true lists only archived automations; omit it for the ones in use", Type: "bool"},
		}},
		{Name: "get", HTTPMethod: "GET", Description: "Get one automation", ToolName: "UteamupAutomationGet", RESTPath: "by-guid/{externalGuid}", Args: []ArgDef{automationGuid}},
		{Name: "workflow-get", HTTPMethod: "GET", Description: "Get the draft workflow graph", ToolName: "UteamupAutomationWorkflowGet", RESTPath: "by-guid/{externalGuid}/workflow", Args: []ArgDef{automationGuid}},
		{Name: "workflow-save", HTTPMethod: "PUT", Description: "Save the draft workflow graph", ToolName: "UteamupAutomationWorkflowSave", RESTPath: "by-guid/{externalGuid}/workflow", Args: []ArgDef{
			automationGuid,
			{Name: "workflowDefinitionJson", Description: "Workflow graph JSON", Required: true, Type: "string"},
		}, Flags: []FlagDef{{Name: "expected-updated-at", Description: "Latest draft revision; rejects concurrent edits", Type: "string"}}},
		{Name: "workflow-validate", HTTPMethod: "POST", Description: "Validate the draft without publishing", ToolName: "UteamupAutomationWorkflowValidate", RESTPath: "by-guid/{externalGuid}/validate", Args: []ArgDef{
			automationGuid,
			{Name: "workflowDefinitionJson", Description: "Graph JSON to validate instead of the saved draft", Type: "string"},
		}},
		{Name: "workflow-publish", HTTPMethod: "POST", Description: "Publish the draft so the runtime executes it", ToolName: "UteamupAutomationWorkflowPublish", RESTPath: "by-guid/{externalGuid}/publish", Args: []ArgDef{
			automationGuid,
			{Name: "note", Description: "Version note", Type: "string"},
		}, Flags: []FlagDef{{Name: "expected-updated-at", Description: "Latest reviewed draft revision", Type: "string"}}},
		{Name: "workflow-price", HTTPMethod: "GET", Description: "Current AI credit price of one workflow draft (free). Requires Automation.Create and AI.Use", ToolName: "UteamupAutomationWorkflowPrice", RESTPath: "generate/price"},
		{Name: "workflow-apply", HTTPMethod: "POST", Description: "Save a reviewed AI draft as a new workflow, turned off and unpublished. Requires Automation.Create", ToolName: "UteamupAutomationWorkflowApply", RESTPath: "from-generation/{generationGuid}", RejectExtraArgs: true, Args: []ArgDef{
			{Name: "generationGuid", Description: "Generation GUID you reviewed", Required: true, Type: "non-empty-uuid"},
		}},
		{Name: "state", HTTPMethod: "GET", Description: "Published version, failures and secrets state", ToolName: "UteamupAutomationState", RESTPath: "by-guid/{externalGuid}/state", Args: []ArgDef{automationGuid}},
		{Name: "versions", HTTPMethod: "GET", Description: "Published version history", ToolName: "UteamupAutomationVersions", RESTPath: "by-guid/{externalGuid}/versions", Args: []ArgDef{automationGuid}},
		{Name: "workflow-diagnose", HTTPMethod: "GET", Description: "Why an IT workflow is failing and any proposed repair (free). Compares history only, runs nothing and proves nothing. Requires Automation.View and ITManagement.View", ToolName: "UteamupAutomationWorkflowDiagnose", RESTPath: "by-guid/{externalGuid}/recovery", RejectExtraArgs: true, Args: []ArgDef{automationGuid}},
		{Name: "workflow-approve-repair", HTTPMethod: "POST", Description: "Publish the repair you reviewed and turn the workflow on. Requires Automation.Update and Automation.Publish and a person signed in as themselves", ToolName: "UteamupAutomationWorkflowApproveRepair", RESTPath: "by-guid/{externalGuid}/recovery/approve", RejectExtraArgs: true, Args: repairDecision},
		{Name: "workflow-rollback-repair", HTTPMethod: "POST", Description: "Undo an active repair and leave the workflow paused. Requires Automation.Update and Automation.Publish and a person signed in as themselves", ToolName: "UteamupAutomationWorkflowRollbackRepair", RESTPath: "by-guid/{externalGuid}/recovery/rollback", RejectExtraArgs: true, Args: repairDecision},
		{Name: "trigger", HTTPMethod: "POST", Description: "Start one automation by hand", ToolName: "UteamupAutomationTrigger", RESTPath: "by-guid/{externalGuid}/trigger", Args: []ArgDef{
			automationGuid,
			{Name: "entityType", Description: "Entity type the run is about (e.g. Workorder)", Type: "string"},
			{Name: "entityGuid", Description: "GUID of that entity", Type: "uuid"},
		}},
		{Name: "runs", HTTPMethod: "POST", Description: "List workflow runs (paged, newest first)", ToolName: "UteamupAutomationRunsList", RESTPath: "runs/search", Args: []ArgDef{
			{Name: "status", Description: "Run status filter (running, waiting, succeeded, failed, ...)", Type: "string"},
			{Name: "automationGuid", Description: "Only runs of this automation", Type: "uuid"},
			{Name: "pageNumber", Description: "Page number (default 1)", Type: "int"},
			{Name: "pageSize", Description: "Page size (default 25, max 100)", Type: "int"},
		}},
		{Name: "run-get", HTTPMethod: "GET", Description: "One run with its step timeline", ToolName: "UteamupAutomationRunGet", RESTPath: "runs/{runGuid}", Args: []ArgDef{runGuid}},
		{Name: "run-cancel", HTTPMethod: "POST", Description: "Stop a run that is still running or waiting", ToolName: "UteamupAutomationRunCancel", RESTPath: "runs/{runGuid}/cancel", Args: []ArgDef{runGuid}},
		{Name: "run-rerun", HTTPMethod: "POST", Description: "Continue a failed live run from its failed action without repeating completed steps. Requires Automation.Update", ToolName: "UteamupAutomationRunRerun", RESTPath: "runs/{runGuid}/steps/{stepGuid}/rerun", RejectExtraArgs: true, Args: []ArgDef{
			runGuid,
			{Name: "stepGuid", Description: "GUID of the failed step from run-get", Required: true, Type: "non-empty-uuid"},
		}},
		{Name: "run-stats", HTTPMethod: "GET", Description: "Per-day outcome counts and live counters", ToolName: "UteamupAutomationRunStats", RESTPath: "runs/stats", Args: []ArgDef{
			{Name: "days", Description: "Window in days (default 14, max 90)", Type: "int", QueryName: "days"},
		}},
		{Name: "catalog", HTTPMethod: "GET", Description: "Triggers, actions and node types the builder may use", ToolName: "UteamupAutomationCatalog", RESTPath: "catalog"},
		{Name: "api-services", HTTPMethod: "GET", Description: "Services a workflow step may call, with their allowed requests. Keys are never returned. Requires ITManagement.View", ToolName: "UteamupAutomationApiServicesList", RESTPath: "api-services", RejectExtraArgs: true},
		{Name: "http-step-test", HTTPMethod: "POST", Description: "Test one API step. GET runs for real; requests that write are never sent and read sampleResponse instead. Requires Automation.Create and ITManagement.View", ToolName: "UteamupAutomationHttpStepTest", RESTPath: "http-step/test", RejectExtraArgs: true, Flags: []FlagDef{
			{Name: "config-file", BodyName: "config", Description: "JSON file with serviceGuid, method, path, query, body, values, rows and sampleResponse. Never put a key in it", Required: true, Type: "string", JSONFile: true},
			{Name: "inputs-file", BodyName: "inputs", Description: "JSON object with example text for the {{names}} the step uses", Type: "string", JSONFile: true},
		}},
		{Name: "http-step-values", HTTPMethod: "POST", Description: "List the values a sample JSON answer offers. Calls no other service and uses no AI credits. Requires Automation.Create", ToolName: "UteamupAutomationHttpStepValues", RESTPath: "http-step/suggest-values", RejectExtraArgs: true, Flags: []FlagDef{
			{Name: "sample-response", Description: "Sample JSON answer of up to 16000 characters. Remove keys and personal data first", Required: true, Type: "string", Sensitive: true},
		}},
		{Name: "settings", HTTPMethod: "GET", Description: "Tenant automation settings and limits", ToolName: "UteamupAutomationSettings", RESTPath: "settings"},
		{Name: "pause", HTTPMethod: "POST", Description: "Pause every automation for the tenant", ToolName: "UteamupAutomationPause", RESTPath: "settings/pause", Args: []ArgDef{
			{Name: "reason", Description: "Why automations are paused", Type: "string"},
		}},
		{Name: "resume", HTTPMethod: "POST", Description: "Resume automations for the tenant", ToolName: "UteamupAutomationResume", RESTPath: "settings/resume"},
		{Name: "approvals", HTTPMethod: "GET", Description: "Workflow requests addressed to you or your roles, newest first. Requires Automation.View", ToolName: "UteamupAutomationApprovalsList", RESTPath: "approvals", Args: []ArgDef{
			{Name: "status", Description: "Status filter (pending, approved, rejected, expired)", Type: "string", QueryName: "status"},
			{Name: "page", Description: "Page number (default 1)", Type: "int", QueryName: "page"},
			{Name: "pageSize", Description: "Page size (default 20, max 100)", Type: "int", QueryName: "pageSize"},
		}},
		{Name: "approval-get", HTTPMethod: "GET", Description: "Read one request addressed to you or your roles. Requires Automation.View", ToolName: "UteamupAutomationApprovalGet", RESTPath: "approvals/{requestGuid}", RejectExtraArgs: true, Args: []ArgDef{approvalGuid}},
		{Name: "approval-decide", HTTPMethod: "POST", Description: "Approve or reject a waiting workflow step. Requires Automation.Approve. Follow any returned link for human review", ToolName: "UteamupAutomationApprovalDecide", RESTPath: "approvals/{requestGuid}/decide", Args: []ArgDef{
			approvalGuid,
			{Name: "approve", Description: "true to approve, false to reject", Required: true, Type: "bool"},
			{Name: "comment", Description: "Comment recorded with the decision", Type: "string"},
		}},
	}, recordArchiveActions("automation", "Automation.Delete")...)})
}
