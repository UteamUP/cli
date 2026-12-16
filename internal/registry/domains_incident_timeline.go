package registry

// Incident causal timeline on a root cause analysis: dated events per industry code (or a
// free row label), with an optional cause event so the causal chain can be followed.
// Events are lines inside the RCA, so they may be removed.

func incidentTimelineEventFlags() []FlagDef {
	return []FlagDef{
		{Name: "short-label", BodyName: "shortLabel", Description: "Short label shown in the grid, up to 40 characters", Required: true, Type: "string"},
		{Name: "title", BodyName: "title", Description: "Event title, up to 200 characters", Required: true, Type: "string"},
		{Name: "code-guid", BodyName: "codeGuid", Description: "Industry code GUID the event belongs to (or pass --row-label)", Type: "uuid"},
		{Name: "row-label", BodyName: "rowLabel", Description: "Row label when the event is not on a catalog code, up to 100 characters", Type: "string"},
		{Name: "provisional-code", BodyName: "isProvisionalCode", Description: "The row label is a provisional code", Type: "bool"},
		{Name: "occurred-at", BodyName: "occurredAt", Description: "When it happened (ISO 8601, UTC)", Type: "string"},
		{Name: "due-by", BodyName: "dueBy", Description: "Due date for a planned action (YYYY-MM-DD)", Type: "string"},
		{Name: "time-text", BodyName: "timeText", Description: "Time as written in the source, for example \"15:14 / 15:26\"", Type: "string"},
		{Name: "timing-discrepancy-note", BodyName: "timingDiscrepancyNote", Description: "Why sources disagree about the time", Type: "string"},
		{Name: "ongoing", BodyName: "ongoing", Description: "The event is still ongoing", Type: "bool"},
		{Name: "future", BodyName: "isFuture", Description: "The event is a future (planned) step", Type: "bool"},
		{Name: "note", BodyName: "note", Description: "Longer note, up to 4000 characters", Type: "string"},
		{Name: "cause-event-guid", BodyName: "causeEventGuid", Description: "GUID of the event in the same RCA that caused this one", Type: "uuid"},
		{Name: "cause-why", BodyName: "causeWhy", Description: "Why the cause event led to this one", Type: "string"},
		{Name: "source-reference", BodyName: "sourceReference", Description: "Where the fact comes from, for example a log or report page", Type: "string"},
		{Name: "sort-order", BodyName: "sortOrder", Description: "Order among events at the same time", Type: "int"},
	}
}

func incidentTimelineEventArgs() []ArgDef {
	return []ArgDef{
		rcaGUIDArg(),
		{Name: "eventGuid", Description: "Timeline event GUID", Required: true, Type: "uuid"},
	}
}

func init() {
	Register(&Domain{
		Name:        "incident-timeline",
		Aliases:     []string{"incidenttimeline"},
		Description: "Read and edit the causal incident timeline on root cause analyses",
		APIPath:     "/api/rootcauseanalysis",
		Actions: []Action{
			{
				Name:        "list",
				Description: "List root cause analyses that have a timeline, with event and code counts",
				ToolName:    "UteamupRcaTimelineList",
				HTTPMethod:  "GET",
				RESTPath:    "timelines",
			},
			{
				Name:        "events-by-code",
				Description: "List timeline events on an industry code and every code below it, newest first (at most 50), across analyses",
				ToolName:    "UteamupIncidentTimelineEventListByCode",
				HTTPMethod:  "GET",
				RESTPath:    "timeline-events/by-code/{codeGuid}",
				Args:        []ArgDef{{Name: "codeGuid", Description: "Industry code GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "get",
				Description: "Get the timeline of a root cause analysis: rows, events with zone, lessons and weather snapshots (newest first)",
				ToolName:    "UteamupRcaTimelineGet",
				HTTPMethod:  "GET",
				RESTPath:    "{rcaGuid}/timeline",
				Args:        []ArgDef{rcaGUIDArg()},
			},
			{
				Name:        "event-add",
				Description: "Add an event to the timeline; pass --code-guid or --row-label",
				ToolName:    "UteamupRcaTimelineEventAdd",
				HTTPMethod:  "POST",
				RESTPath:    "{rcaGuid}/timeline/events",
				Args:        []ArgDef{rcaGUIDArg()},
				Flags:       incidentTimelineEventFlags(),
			},
			{
				Name:        "event-update",
				Description: "Replace a timeline event; send every field you want to keep",
				ToolName:    "UteamupRcaTimelineEventUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "{rcaGuid}/timeline/events/{eventGuid}",
				Args:        incidentTimelineEventArgs(),
				Flags:       incidentTimelineEventFlags(),
			},
			{
				Name:        "event-remove",
				Description: "Remove a timeline event; refused (409) while other events name it as their cause",
				ToolName:    "UteamupRcaTimelineEventRemove",
				HTTPMethod:  "DELETE",
				RESTPath:    "{rcaGuid}/timeline/events/{eventGuid}",
				Args:        incidentTimelineEventArgs(),
			},
			{
				Name:        "weather-snapshot",
				Description: "Store the weather now at an event's industry code on the timeline (the code needs a geo reference)",
				ToolName:    "UteamupIncidentTimelineWeatherSnapshot",
				HTTPMethod:  "POST",
				RESTPath:    "{rcaGuid}/timeline/events/{eventGuid}/weather-snapshot",
				Args:        incidentTimelineEventArgs(),
			},
		},
	})

	Register(&Domain{
		Name:        "code-lesson",
		Aliases:     []string{"codelesson"},
		Description: "Manage lessons learned on industry codes (archived, never deleted)",
		APIPath:     "/api/codelessons",
		Actions: []Action{
			{
				Name:              "list",
				Description:       "List lessons learned; archived ones are hidden unless you pass --include-archived",
				ToolName:          "UteamupCodeLessonList",
				HTTPMethod:        "GET",
				UseDomainBasePath: true,
				Flags: []FlagDef{
					{Name: "code-guid", QueryName: "codeGuid", Description: "Only lessons on this industry code", Type: "uuid"},
					{Name: "include-child-codes", QueryName: "includeChildCodes", Description: "Include lessons on codes below --code-guid", Type: "bool"},
					{Name: "include-archived", QueryName: "includeArchived", Description: "Include archived lessons", Type: "bool"},
				},
			},
			{
				Name:              "add",
				Description:       "Record a lesson learned on an industry code, optionally linked to an RCA and event",
				ToolName:          "UteamupCodeLessonAdd",
				HTTPMethod:        "POST",
				UseDomainBasePath: true,
				Flags: []FlagDef{
					{Name: "code-guid", BodyName: "codeGuid", Description: "Industry code GUID", Required: true, Type: "uuid"},
					{Name: "text", BodyName: "text", Description: "The lesson, up to 4000 characters", Required: true, Type: "string"},
					{Name: "rca-guid", BodyName: "rcaGuid", Description: "Root cause analysis GUID the lesson came from", Type: "uuid"},
					{Name: "event-guid", BodyName: "eventGuid", Description: "Timeline event GUID the lesson came from", Type: "uuid"},
				},
			},
			{
				Name:        "update",
				Description: "Change the text of a lesson learned",
				ToolName:    "UteamupCodeLessonUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "{lessonGuid}",
				Args:        codeLessonArg(),
				Flags: []FlagDef{
					{Name: "text", BodyName: "text", Description: "The lesson, up to 4000 characters", Required: true, Type: "string"},
				},
			},
			{
				Name:        "archive",
				Description: "Archive a lesson learned (hidden from the list, restorable)",
				ToolName:    "UteamupCodeLessonArchive",
				HTTPMethod:  "POST",
				RESTPath:    "{lessonGuid}/archive",
				Args:        codeLessonArg(),
			},
			{
				Name:        "restore",
				Description: "Restore an archived lesson learned",
				ToolName:    "UteamupCodeLessonRestore",
				HTTPMethod:  "POST",
				RESTPath:    "{lessonGuid}/restore",
				Args:        codeLessonArg(),
			},
		},
	})
}

func codeLessonArg() []ArgDef {
	return []ArgDef{{Name: "lessonGuid", Description: "Lesson learned GUID", Required: true, Type: "uuid"}}
}
