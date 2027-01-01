package registry

var itAlertSeverities = []string{"info", "warning", "error", "critical"}

// The two Defender conditions are left out on purpose: Defender data arrives as events, so a state
// rule on them can never fire. An event rule on securityAlert or securityRecommendation does the job.
var itRuleConditions = []string{
	"matchingEvent", "heartbeatMissing", "missingPatches", "certificateExpiring", "openPortExposure",
	"backupFailed", "arcAgentDisconnected", "arcAgentOutdated", "deniedFlowSpike", "diskSpaceLow",
	"vmDeallocated", "secureScoreDrop", "credentialExpiring",
}

func itRuleArg() []ArgDef {
	return []ArgDef{{Name: "rule-guid", BodyName: "ruleGuid", Description: "Rule GUID", Type: "non-empty-uuid", Required: true}}
}

// itRuleFlags mirrors ITAlertRuleUpsertModel. No flag carries a Default, so the API's own defaults
// apply to whatever the caller leaves out and the two can never drift apart.
func itRuleFlags() []FlagDef {
	return []FlagDef{
		{Name: "name", Description: "Rule name (2-200 characters)", Type: "string", Required: true},
		{Name: "description", Description: "Description (up to 2000 characters)", Type: "string"},
		{Name: "connection-guid", BodyName: "connectionGuid", Description: "Only this connection GUID (default: every connection)", Type: "non-empty-uuid"},
		{Name: "kind", Description: "eventMatch or stateCondition (default eventMatch)", Type: "string", AllowedValues: []string{"eventMatch", "stateCondition"}},
		{Name: "condition", Description: "What a stateCondition rule watches; rule-data-status shows which conditions have data", Type: "string", AllowedValues: itRuleConditions},
		{Name: "source", BodyName: "sources", Description: "Event source, repeatable (default: all): securityAlert, sentinelIncident, securityRecommendation, azureActivity, entraSignIn, entraAudit, windowsEvent, syslog or webhook", Type: "stringSlice"},
		{Name: "minimum-severity", BodyName: "minimumSeverity", Description: "Lowest event severity that matches (default warning)", Type: "string", AllowedValues: itAlertSeverities},
		{Name: "title-pattern", BodyName: "titlePattern", Description: "Regular expression the event title must match", Type: "string"},
		{Name: "resource-type", BodyName: "resourceTypes", Description: "Azure resource type an event must come from, repeatable", Type: "stringSlice"},
		{Name: "resource-group", BodyName: "resourceGroup", Description: "Azure resource group an event must come from", Type: "string"},
		{Name: "asset-guid", BodyName: "assetScopeGuids", Description: "Only this asset GUID, repeatable", Type: "stringSlice"},
		{Name: "asset-type-guid", BodyName: "assetTypeGuid", Description: "Only assets of this asset type GUID", Type: "non-empty-uuid"},
		{Name: "threshold", BodyName: "thresholdValue", Description: "Value that breaches the condition; rule-data-status shows the default and whether higher or lower is worse", Type: "decimal"},
		{Name: "breach-count", BodyName: "breachCount", Description: "Breaches needed before an alert opens (1-100, default 3)", Type: "int"},
		{Name: "window-minutes", BodyName: "windowMinutes", Description: "Minutes in which the matching events must arrive (1-10080, default 60)", Type: "int"},
		{Name: "recovery-count", BodyName: "recoveryCount", Description: "Good readings in a row before the alert resolves (1-100, default 2)", Type: "int"},
		{Name: "auto-resolve-minutes", BodyName: "autoResolveAfterMinutes", Description: "Resolve the alert when nothing new arrives for this many minutes (1-10080, default: never)", Type: "int"},
		{Name: "reopen-grace-minutes", BodyName: "reopenGraceMinutes", Description: "Reopen a resolved alert that comes back within this many minutes (0-1440, default 60)", Type: "int"},
		{Name: "severity", Description: "Severity of the alerts a state rule raises (default warning)", Type: "string", AllowedValues: itAlertSeverities},
		{Name: "cooldown-minutes", BodyName: "cooldownMinutes", Description: "Minutes before the rule acts again on the same problem (0-1440, default 15)", Type: "int"},
		{Name: "max-actions-per-day", BodyName: "maximumActionsPerDay", Description: "Most actions in one day (1-500, default 20)", Type: "int"},
		{Name: "suppress-during-maintenance", BodyName: "suppressDuringMaintenance", Description: "Do nothing during a maintenance window (default true)", Type: "bool"},
		{Name: "workorder-action-mode", BodyName: "workorderActionMode", Description: "directWorkorder, or upmateRunDraft for a draft someone approves (default directWorkorder)", Type: "string", AllowedValues: []string{"directWorkorder", "upmateRunDraft"}},
		{Name: "workorder-template-guid", BodyName: "workorderTemplateGuid", Description: "Approved work order template GUID; leave out to create the work order directly", Type: "non-empty-uuid"},
		{Name: "workorder-after-minutes", BodyName: "workorderAfterMinutes", Description: "Minutes after alert opens before creating a work order (1-10080)", Type: "int"},
		{Name: "workorder-on-automation-failure", BodyName: "workorderOnAutomationFailure", Description: "Create a work order if the automation fails (requires --automation-guid)", Type: "bool"},
		{Name: "automation-guid", BodyName: "automationGuid", Description: "Automation GUID to run (needs Automation.Update)", Type: "non-empty-uuid"},
		{Name: "actor-user-guid", BodyName: "actorUserGuid", Description: "Your own user GUID; a rule acts only as the person who saves it or the one already stored (default: you on create, unchanged on update)", Type: "non-empty-uuid"},
		{Name: "on-resolve", BodyName: "onResolve", Description: "What happens to the work order when the alert resolves (default comment)", Type: "string", AllowedValues: []string{"none", "comment", "completeIfUntouched"}},
		{Name: "simulation-only", BodyName: "isSimulationOnly", Description: "Test mode: record what the rule would do and create nothing (default true; --simulation-only=false makes it live)", Type: "bool"},
		{Name: "active", BodyName: "isActive", Description: "Whether the rule is on (default true)", Type: "bool"},
		{Name: "priority", Description: "Order rules are tried in, lowest first (1-10000, default 100)", Type: "int"},
		{Name: "stop-after-match", BodyName: "stopAfterMatch", Description: "Skip later rules once this one matches (default true)", Type: "bool"},
	}
}

func itToWorkorderFlags() []FlagDef {
	return []FlagDef{
		{Name: "workorder-template-guid", BodyName: "workorderTemplateGuid", Description: "Approved work order template GUID", Type: "non-empty-uuid"},
		{Name: "existing-workorder-guid", BodyName: "existingWorkorderGuid", Description: "Link to an existing work order GUID instead of creating one", Type: "non-empty-uuid"},
		{Name: "knowledge-article-guid", BodyName: "knowledgeArticleGuid", Description: "Knowledge article GUID to link", Type: "non-empty-uuid"},
		{Name: "additional-alert-guid", BodyName: "additionalAlertGuids", Description: "Additional alert GUID to include, repeatable up to 200", Type: "stringSlice", MaxItems: 200},
		{Name: "attempted-steps", BodyName: "attemptedSteps", Description: "Attempted troubleshooting steps (max 2000 characters)", Type: "string"},
		{Name: "request-only", BodyName: "requestOnly", Description: "Send an inbox work order request only (cannot be combined with create or link options)", Type: "bool"},
	}
}

func baselineReadingFlags(extra ...FlagDef) []FlagDef {
	return append([]FlagDef{
		{Name: "resource-guid", BodyName: "resourceGuid", Type: "non-empty-uuid", Required: true, Description: "Server resource GUID returned by baseline show"},
		{Name: "at", BodyName: "atUtc", Type: "string", Required: true, Description: "Reading time in UTC as shown"},
		{Name: "metric", Type: "string", Required: true, AllowedValues: []string{"cpu", "memory", "disk", "traffic"}, Description: "Metric from the notice"},
		{Name: "drive", Type: "string", Description: "Mount for a disk reading"},
	}, extra...)
}

func init() {
	Register(&Domain{
		Name:        "itmanagement",
		Aliases:     []string{"it", "it-management"},
		Description: "Inspect the selected tenant's IT Management connection, alerts, resources and network flows, and manage its alert rules",
		// Routes mirror the IT Management controllers. Without explicit paths every action fell back
		// to GET /api/itmanagement, which is not a route, so each command answered 404.
		APIPath: "/api/itmanagement",
		Actions: append([]Action{
			{Group: "channel", Name: "list", Description: "List servers with the latest reading and its source", ToolName: "UteamupITManagementChannelList", HTTPMethod: "GET", RESTPath: "channels"},
			{Group: "channel", Name: "show", Description: "Read software, status and updates on a server", ToolName: "UteamupITManagementChannelShow", HTTPMethod: "GET", RESTPath: "channels/{serverGuid}",
				Args: []ArgDef{{Name: "server-guid", BodyName: "serverGuid", Description: "Server GUID from it channel list", Type: "non-empty-uuid", Required: true}}},
			{Group: "channel", Name: "coverage", Description: "Count reachable servers and gaps", ToolName: "UteamupITManagementChannelCoverage", HTTPMethod: "GET", RESTPath: "channels/coverage"},
			{Group: "baseline", RejectExtraArgs: true, Name: "show", Description: "Show unusual load, current readings, ranges and reasons. History requires IoT. Status and fixed alerts remain available without it.", ToolName: "UteamupITManagementBaselineShow", HTTPMethod: "GET", RESTPath: "baseline",
				Flags: []FlagDef{{Name: "resource-guid", BodyName: "resourceGuid", Type: "non-empty-uuid", Description: "One server only"}}},
			{Group: "baseline", RejectExtraArgs: true, Name: "feedback", Description: "Mark this load as correct (a problem), normal or planned", ToolName: "UteamupITManagementBaselineFeedback", HTTPMethod: "POST", RESTPath: "baseline/feedback",
				Flags: baselineReadingFlags(FlagDef{Name: "answer", Type: "string", AllowedValues: []string{"correct", "normal", "planned"}, Required: true, Description: "Your assessment"})},
			{Group: "baseline", RejectExtraArgs: true, Name: "reset", Description: "Start a new learning period without deleting observations", ToolName: "UteamupITManagementBaselineReset", HTTPMethod: "POST", RESTPath: "baseline/reset",
				Flags: []FlagDef{{Name: "resource-guid", BodyName: "resourceGuid", Type: "non-empty-uuid", Required: true, Description: "Server resource GUID"}, {Name: "confirmed", Type: "bool", Required: true, MustBeTrue: true, Description: "Confirm the reset"}}},
			{Group: "baseline", RejectExtraArgs: true, Name: "preferences", Description: "Set your daily limit of grouped notices. Safety alerts always apply.", ToolName: "UteamupITManagementBaselinePreferences", HTTPMethod: "POST", RESTPath: "baseline/preferences",
				Flags: []FlagDef{{Name: "daily-limit", BodyName: "dailyLimit", Type: "int", Required: true, Description: "0 to 24"}}},
			{Group: "baseline", RejectExtraArgs: true, Name: "explain", Description: "Quote UPMate first. Repeat with the approved credit price for an explanation.", ToolName: "UteamupITManagementBaselineExplain", HTTPMethod: "POST", RESTPath: "baseline/explain",
				Flags: baselineReadingFlags(FlagDef{Name: "confirmed-credits", BodyName: "confirmedCredits", Type: "int", Description: "Exact price you accepted"}, FlagDef{Name: "language", Type: "string", Description: "Language code"})},
			{
				Name:        "dashboard",
				Description: "Show connection health, open alerts by severity, servers, patching and unmapped resources",
				ToolName:    "UteamupITManagementDashboard",
				HTTPMethod:  "GET",
				RESTPath:    "dashboard",
			},
			{
				Name:        "clocks",
				Description: "List latest 100 security incident clocks (read-only)",
				ToolName:    "uteamup_it_management_incident_clocks_list",
				HTTPMethod:  "GET",
				RESTPath:    "security/clocks",
			},
			{
				Name:            "incident-clock",
				Description:     "Get a security incident clock by incident GUID (read-only)",
				ToolName:        "uteamup_it_management_incident_clock_get",
				HTTPMethod:      "GET",
				RESTPath:        "security/incidents/{incidentGuid}/clock",
				RejectExtraArgs: true,
				Args: []ArgDef{
					{Name: "incidentGuid", Description: "Security incident public GUID", Required: true, Type: "non-empty-uuid"},
				},
			},
			{
				Name:        "alerts",
				Description: "List IT alerts with state, severity, source, asset and time filters",
				ToolName:    "UteamupITManagementAlertsList",
				HTTPMethod:  "GET",
				RESTPath:    "alerts",
				Flags: []FlagDef{
					{Name: "state", Description: "open, acknowledged or resolved", Type: "string"},
					{Name: "severity", BodyName: "minimumSeverity", Description: "Minimum severity: info, warning, error or critical", Type: "string"},
					{Name: "source", Description: "Source filter (for example securityAlert, heartbeat, networkFlow)", Type: "string"},
					{Name: "asset-guid", BodyName: "assetGuid", Description: "Asset GUID filter", Type: "string"},
					{Name: "rule-guid", BodyName: "ruleGuid", Description: "Rule GUID filter", Type: "string"},
					{Name: "workorder-guid", BodyName: "workorderGuid", Description: "Only alerts linked to this work order", Type: "non-empty-uuid"},
					{Name: "include-detected", BodyName: "includeDetected", Description: "With --workorder-guid, also include alerts detected on the work order", Type: "bool"},
					{Name: "from", Description: "UTC range start (ISO-8601)", Type: "string"},
					{Name: "to", Description: "UTC range end (ISO-8601)", Type: "string"},
					{Name: "search", Description: "Title, resource or computer contains", Type: "string"},
					{Name: "limit", BodyName: "pageSize", Description: "Page size (1-200)", Type: "int", Default: 50},
					{Name: "page", Description: "Page number", Type: "int", Default: 1},
				},
			},
			{
				Name:        "alert",
				Description: "Show one IT alert",
				ToolName:    "UteamupITManagementAlertGet",
				HTTPMethod:  "GET",
				RESTPath:    "alerts/{alertGuid}",
				Args: []ArgDef{
					{Name: "alert-guid", BodyName: "alertGuid", Description: "Alert GUID", Type: "non-empty-uuid", Required: true},
				},
			},
			{
				Name:        "alert-ack",
				Description: "Acknowledge an IT alert with a reason code",
				ToolName:    "UteamupITManagementAlertAcknowledge",
				HTTPMethod:  "POST",
				RESTPath:    "alerts/{alertGuid}/acknowledge",
				Args: []ArgDef{
					{Name: "alert-guid", BodyName: "alertGuid", Description: "Alert GUID", Type: "non-empty-uuid", Required: true},
				},
				Flags: []FlagDef{
					{Name: "reason", BodyName: "reasonCode", Description: "falsePositive, fixed, duplicate, plannedMaintenance, expected or other", Type: "string"},
					{Name: "note", Description: "Optional note", Type: "string"},
				},
			},
			{
				Name:        "alert-resolve",
				Description: "Resolve an IT alert with a reason code",
				ToolName:    "UteamupITManagementAlertResolve",
				HTTPMethod:  "POST",
				RESTPath:    "alerts/{alertGuid}/resolve",
				Args: []ArgDef{
					{Name: "alert-guid", BodyName: "alertGuid", Description: "Alert GUID", Type: "non-empty-uuid", Required: true},
				},
				Flags: []FlagDef{
					{Name: "reason", BodyName: "reasonCode", Description: "falsePositive, fixed, duplicate, plannedMaintenance, expected or other", Type: "string"},
					{Name: "note", Description: "Optional note", Type: "string"},
				},
			},
			{
				Name:        "alert-to-workorder",
				Description: "Create or link a work order from an IT alert, or send a work order request",
				ToolName:    "UteamupITAlertToWorkorder",
				HTTPMethod:  "POST",
				RESTPath:    "alerts/{alertGuid}/create-workorder",
				Args: []ArgDef{
					{Name: "alert-guid", BodyName: "alertGuid", Description: "Alert GUID", Type: "non-empty-uuid", Required: true},
				},
				Flags: itToWorkorderFlags(),
			},
			{
				Name:        "alert-workorder-preview",
				Description: "Preview the work order fields for an IT alert",
				ToolName:    "UteamupITWorkorderPreview",
				HTTPMethod:  "GET",
				RESTPath:    "alerts/{alertGuid}/workorder-preview",
				Args: []ArgDef{
					{Name: "alert-guid", BodyName: "alertGuid", Description: "Alert GUID", Type: "non-empty-uuid", Required: true},
				},
			},
			{
				Name:        "problem-to-workorder",
				Description: "Create or link a work order from an IT problem, or send a work order request",
				ToolName:    "UteamupITProblemToWorkorder",
				HTTPMethod:  "POST",
				RESTPath:    "problems/{problemGuid}/create-workorder",
				Args: []ArgDef{
					{Name: "problem-guid", BodyName: "problemGuid", Description: "Problem GUID", Type: "non-empty-uuid", Required: true},
				},
				Flags: itToWorkorderFlags(),
			},
			{
				Name:        "problem-workorder-preview",
				Description: "Preview the work order fields for an IT problem",
				ToolName:    "UteamupITProblemWorkorderPreview",
				HTTPMethod:  "GET",
				RESTPath:    "problems/{problemGuid}/workorder-preview",
				Args: []ArgDef{
					{Name: "problem-guid", BodyName: "problemGuid", Description: "Problem GUID", Type: "non-empty-uuid", Required: true},
				},
			},
			{
				Name:        "rules",
				Description: "List IT alert rules with their noise controls, simulation state, whether their data arrives and how often they fired in 7 days",
				ToolName:    "UteamupITManagementRulesList",
				HTTPMethod:  "GET",
				RESTPath:    "rules",
			},
			{
				Name:        "rule-get",
				Description: "Show one IT alert rule, whether its data arrives and how often it fired in 7 days",
				ToolName:    "UteamupITManagementRuleGet",
				HTTPMethod:  "GET",
				RESTPath:    "rules/{ruleGuid}",
				Args:        itRuleArg(),
			},
			{
				Name:        "rule-data-status",
				Description: "Show which conditions and event sources have data here, so a rule can fire (use -o json to see every row)",
				ToolName:    "UteamupITManagementRuleDataStatus",
				HTTPMethod:  "GET",
				RESTPath:    "rules/data-status",
				Flags: []FlagDef{
					{Name: "connection-guid", BodyName: "connectionGuid", Description: "Limit to one connection GUID", Type: "non-empty-uuid"},
				},
			},
			{
				Name:        "rule-create",
				Description: "Create an IT alert rule; it starts in test mode unless you pass --simulation-only=false",
				ToolName:    "UteamupITManagementRuleCreate",
				HTTPMethod:  "POST",
				RESTPath:    "rules",
				Flags:       itRuleFlags(),
			},
			{
				// PUT is a full replace: an omitted field is reset by the API, not kept.
				Name:        "rule-update",
				Description: "Replace an IT alert rule; send every field you want to keep. What you leave out goes back to its default, so a rule that is off turns on and a live rule returns to test mode",
				ToolName:    "UteamupITManagementRuleUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "rules/{ruleGuid}",
				Args:        itRuleArg(),
				Flags:       itRuleFlags(),
			},
			{
				Name:        "rule-test",
				Description: "Test a rule against stored alerts without saving anything (use -o json to see every alert)",
				ToolName:    "UteamupITManagementRuleSimulate",
				HTTPMethod:  "POST",
				RESTPath:    "rules/simulate",
				Flags: []FlagDef{
					{Name: "rule-file", BodyName: "rule", Description: "JSON file with the rule, for example saved from rule-get -o json; set isActive to true and isSimulationOnly to false in it to see what would fire", Type: "string", Required: true, JSONFile: true},
					{Name: "alert-guid", BodyName: "sampleAlertGuids", Description: "Alert GUID to test against, repeatable up to 50 (default: the last 20 alerts from the rule's sources)", Type: "stringSlice", MaxItems: 50},
				},
			},
			{
				Name:        "rule-enable",
				Description: "Turn an IT alert rule on; refused when its template, automation or assets are gone",
				ToolName:    "UteamupITManagementRuleSetActive",
				HTTPMethod:  "PUT",
				RESTPath:    "rules/{ruleGuid}/active",
				Args:        itRuleArg(),
				FixedBody:   map[string]any{"isActive": true},
			},
			{
				Name:        "rule-disable",
				Description: "Turn an IT alert rule off and keep its settings",
				ToolName:    "UteamupITManagementRuleSetActive",
				HTTPMethod:  "PUT",
				RESTPath:    "rules/{ruleGuid}/active",
				Args:        itRuleArg(),
				FixedBody:   map[string]any{"isActive": false},
			},
			{
				Name:        "rule-delete",
				Description: "Delete an IT alert rule for good; use rule-disable to keep it",
				ToolName:    "UteamupITManagementRuleDelete",
				HTTPMethod:  "DELETE",
				RESTPath:    "rules/{ruleGuid}",
				Args:        itRuleArg(),
				Flags: []FlagDef{
					{Name: "confirm", Description: "Confirm that the rule is deleted", Type: "bool", Required: true, MustBeTrue: true, LocalOnly: true},
				},
			},
			{
				Name:        "connections",
				Description: "Show Azure connection health (status only, never secrets). Each row is named after its Entra directory.",
				ToolName:    "UteamupITManagementConnectionsList",
				HTTPMethod:  "GET",
				RESTPath:    "connections",
			},
			{
				Name:        "connections-quota",
				Description: "How many Entra directories this tenant may still connect",
				ToolName:    "UteamupITManagementConnectionsQuota",
				HTTPMethod:  "GET",
				RESTPath:    "connections/quota",
			},
			{
				Name:        "resources",
				Description: "List discovered Azure resources and their asset mapping",
				ToolName:    "UteamupITManagementResourcesList",
				HTTPMethod:  "GET",
				RESTPath:    "resources",
				Flags: []FlagDef{
					{Name: "mapped", Description: "Only resources linked to an asset (--mapped) or only unlinked ones (--mapped=false)", Type: "bool"},
					{Name: "include-stale", BodyName: "includeStale", Description: "Include resources not seen for 30 days", Type: "bool"},
					{Name: "type", BodyName: "resourceType", Description: "Azure resource type filter", Type: "string"},
					{Name: "search", Description: "Name, resource group or computer contains", Type: "string"},
					{Name: "asset-guid", BodyName: "assetGuid", Description: "Only the resource linked to this asset GUID", Type: "string"},
					{Name: "limit", BodyName: "pageSize", Description: "Page size (1-200)", Type: "int", Default: 50},
					{Name: "page", Description: "Page number", Type: "int", Default: 1},
				},
			},
			{
				Name:        "resource-children",
				Description: "List the disks, network cards and public IPs that hang off one discovered resource",
				ToolName:    "UteamupITManagementResourceChildren",
				HTTPMethod:  "GET",
				RESTPath:    "resources/{resourceGuid}/children",
				Flags: []FlagDef{
					{Name: "resource-guid", BodyName: "resourceGuid", Description: "The parent resource GUID", Type: "string", Required: true},
				},
			},
			{
				Name:        "resource-proposals",
				Description: "Read UPMate's verdicts on which discovered resources should become assets",
				ToolName:    "UteamupITManagementResourceProposals",
				HTTPMethod:  "GET",
				RESTPath:    "resources/proposals",
				Flags: []FlagDef{
					{Name: "connection-guid", BodyName: "connectionGuid", Description: "Limit to one connection GUID", Type: "string"},
				},
			},
			{
				Name:        "servicemap",
				Description: "Show the service map: mapped assets, accepted and proposed connections with flow evidence",
				ToolName:    "UteamupITManagementServiceMapSummary",
				HTTPMethod:  "GET",
				RESTPath:    "servicemap",
				Flags: []FlagDef{
					{Name: "window-hours", BodyName: "windowHours", Description: "Flow window in hours (1-168)", Type: "int", Default: 24},
					{Name: "subscription-id", BodyName: "subscriptionIds", Description: "Azure subscription to build the map from, repeatable", Type: "stringSlice"},
					{Name: "resource-group", BodyName: "resourceGroups", Description: "Azure resource group to build the map from, repeatable", Type: "stringSlice"},
					{Name: "location", BodyName: "locations", Description: "Azure region to build the map from, repeatable", Type: "stringSlice"},
					{Name: "resource-guid", BodyName: "resourceGuids", Description: "Resource GUID to build the map around; the map is these plus what they talk to, repeatable", Type: "stringSlice"},
					{Name: "max-nodes", BodyName: "maxNodes", Description: "Node cap applied after scoping (10-2000)", Type: "int", Default: 300},
				},
			},
			itMapShowAction(),
			itMapLinksAction(),
			itMapImpactAction(),
			itMapConfirmAction(),
			itMapRejectAction(),
			{
				Name:        "flows",
				Description: "List network flows over a window, optionally for one asset",
				ToolName:    "UteamupITManagementFlowsSummary",
				HTTPMethod:  "GET",
				RESTPath:    "network/flows",
				Flags: []FlagDef{
					{Name: "asset-guid", BodyName: "assetGuid", Description: "Asset GUID on either end of the flow", Type: "string"},
					{Name: "window-hours", BodyName: "windowHours", Description: "Flow window in hours (1-168)", Type: "int", Default: 24},
					{Name: "direction", Description: "in or out", Type: "string"},
					{Name: "port", Description: "Destination port", Type: "int"},
					{Name: "protocol", Description: "tcp or udp", Type: "string"},
					{Name: "denied-only", BodyName: "deniedOnly", Description: "Only flows an NSG denied", Type: "bool"},
					{Name: "limit", BodyName: "pageSize", Description: "Page size (1-200)", Type: "int", Default: 50},
					{Name: "page", Description: "Page number", Type: "int", Default: 1},
				},
			},
			{
				Name:        "activity",
				Description: "Show the Azure activity log for the connected subscriptions (callers masked)",
				ToolName:    "UteamupITManagementActivityLog",
				HTTPMethod:  "GET",
				RESTPath:    "logs/activity",
				Flags: []FlagDef{
					{Name: "from", BodyName: "fromUtc", Description: "UTC range start (ISO-8601)", Type: "string"},
					{Name: "to", BodyName: "toUtc", Description: "UTC range end (ISO-8601)", Type: "string"},
					{Name: "failed-only", BodyName: "failedOnly", Description: "Only failed operations", Type: "bool"},
					{Name: "search", BodyName: "textContains", Description: "Free-text filter (max 200 characters)", Type: "string"},
					{Name: "resource-group", BodyName: "resourceGroup", Description: "Resource group filter", Type: "string"},
					{Name: "subscription-id", BodyName: "subscriptionId", Description: "Azure subscription GUID filter", Type: "string"},
					{Name: "limit", BodyName: "rowLimit", Description: "Maximum rows (1-500)", Type: "int", Default: 200},
				},
			},
			{
				Group:       "server",
				Name:        "list",
				Description: "List monitored servers with machine kind, heartbeat state and missing patches",
				ToolName:    "UteamupITManagementServersList",
				HTTPMethod:  "GET",
				RESTPath:    "servers",
				Flags: []FlagDef{
					{Name: "connection-guid", BodyName: "connectionGuid", Description: "Only servers from this connection GUID", Type: "non-empty-uuid"},
				},
			},
			{
				Group:       "server",
				Name:        "show",
				Description: "Show one server's latest CPU, memory, disk and service readings; null means unavailable, not healthy",
				ToolName:    "UteamupITManagementServerHealth",
				MCPOnly:     true,
				Args:        []ArgDef{{Name: "name", Description: "Server or computer name; use --resource-guid when several servers share it", Type: "string"}},
				Flags: []FlagDef{
					{Name: "resource-guid", BodyName: "resourceGuid", Description: "Server resource GUID from server list; wins over the name", Type: "non-empty-uuid"},
				},
			},
			{
				Group:       "server",
				Name:        "disks",
				Description: "List one server's disks with used space and the estimated date each is full",
				ToolName:    "UteamupITManagementServerDisks",
				MCPOnly:     true,
				Args:        []ArgDef{{Name: "name", Description: "Server or computer name; use --resource-guid when several servers share it", Type: "string"}},
				Flags: []FlagDef{
					{Name: "resource-guid", BodyName: "resourceGuid", Description: "Server resource GUID from server list; wins over the name", Type: "non-empty-uuid"},
				},
			},
			{
				Group:       "server",
				Name:        "services",
				Description: "List one server's service states, failing and important ones first (read only)",
				ToolName:    "UteamupITManagementServerServices",
				MCPOnly:     true,
				Args:        []ArgDef{{Name: "name", Description: "Server or computer name; use --resource-guid when several servers share it", Type: "string"}},
				Flags: []FlagDef{
					{Name: "resource-guid", BodyName: "resourceGuid", Description: "Server resource GUID from server list; wins over the name", Type: "non-empty-uuid"},
				},
			},
		}, itConnectActions()...),
	})
}
