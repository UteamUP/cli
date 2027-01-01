package registry

// itProblemActions mirrors ITProblemController. Creating a work order from a problem is a separate
// command (problem-to-workorder), so it is not repeated here.
func itProblemActions() []Action {
	problem := []ArgDef{{Name: "problem-guid", BodyName: "problemGuid", Description: "Problem GUID from problem list", Type: "non-empty-uuid", Required: true}}
	return []Action{
		{
			Group:           "problem",
			Name:            "list",
			Description:     "List open IT problems: related alerts grouped with one cause, impact and next step. The cause is a guess until causeConfirmed is true",
			ToolName:        "UteamupITManagementProblemsList",
			HTTPMethod:      "GET",
			RESTPath:        "problems",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "include-resolved", BodyName: "includeResolved", Description: "Also list resolved problems", Type: "bool"},
				{Name: "limit", BodyName: "pageSize", Description: "Page size (1-200)", Type: "int", Default: 50},
				{Name: "page", Description: "Page number", Type: "int", Default: 1},
			},
		},
		{
			Group:           "problem",
			Name:            "show",
			Description:     "Show one IT problem with its cause, impact, next step, alerts and history (use -o json to see every alert GUID and event)",
			ToolName:        "UteamupITManagementProblemGet",
			HTTPMethod:      "GET",
			RESTPath:        "problems/{problemGuid}",
			Args:            problem,
			RejectExtraArgs: true,
		},
		itProblemHistoryAction(problem),
		{
			Group:           "problem",
			Name:            "take",
			Description:     "Take an open IT problem as yours; refused when someone else already has it",
			ToolName:        "UteamupITManagementProblemTake",
			HTTPMethod:      "POST",
			RESTPath:        "problems/{problemGuid}/take",
			Args:            problem,
			RejectExtraArgs: true,
		},
		{
			Group:           "problem",
			Name:            "merge",
			Description:     "Move every alert from the source problem into this one and close the source; later matching alerts follow",
			ToolName:        "UteamupITManagementProblemMerge",
			HTTPMethod:      "POST",
			RESTPath:        "problems/{problemGuid}/merge",
			Args:            []ArgDef{{Name: "problem-guid", BodyName: "problemGuid", Description: "GUID of the problem to keep", Type: "non-empty-uuid", Required: true}},
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "source-problem-guid", BodyName: "sourceProblemGuid", Description: "GUID of the problem to merge in and close", Type: "non-empty-uuid", Required: true},
			},
		},
		{
			Group:           "problem",
			Name:            "split",
			Description:     "Move alerts out of an IT problem and show the new problem; later matching alerts follow. Each problem must keep an active alert",
			ToolName:        "UteamupITManagementProblemSplit",
			HTTPMethod:      "POST",
			RESTPath:        "problems/{problemGuid}/split",
			Args:            problem,
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "alert-guid", BodyName: "alertGuids", Description: "Alert GUID to move, repeatable up to 500", Type: "stringSlice", Required: true, MaxItems: 500},
			},
		},
		{
			Group:           "problem",
			Name:            "snooze",
			Description:     "Mute ordinary notifications for an IT problem until a given time; new critical alerts still notify",
			ToolName:        "UteamupITManagementProblemSnooze",
			HTTPMethod:      "POST",
			RESTPath:        "problems/{problemGuid}/snooze",
			Args:            problem,
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "until", BodyName: "untilUtc", Description: "Future end time with a timezone, for example 2027-01-10T08:00:00Z", Type: "string", Required: true, Timestamp: true},
			},
		},
		{
			Group:           "problem",
			Name:            "confirm",
			Description:     "Confirm which alert caused an IT problem, and optionally link a root cause analysis",
			ToolName:        "UteamupITManagementProblemConfirm",
			HTTPMethod:      "POST",
			RESTPath:        "problems/{problemGuid}/confirm",
			Args:            problem,
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "cause-alert-guid", BodyName: "causeAlertGuid", Description: "GUID of the alert in this problem that is the cause", Type: "non-empty-uuid", Required: true},
				{Name: "root-cause-analysis-guid", BodyName: "rootCauseAnalysisGuid", Description: "Root cause analysis GUID to link; pass it again to keep an existing link (needs RootCauseAnalysis.Read)", Type: "non-empty-uuid"},
			},
		},
	}
}
