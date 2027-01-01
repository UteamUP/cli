package registry

var itEventSources = []string{"windows", "security", "syslog", "journald", "macos", "network"}

// itEventActions mirrors ITEventController. The API returns counts and reviewed guidance only, never
// log text, so nothing here reads or prints a raw log line.
func itEventActions() []Action {
	event := []ArgDef{{Name: "event-guid", BodyName: "eventGuid", Description: "Event GUID from events search", Type: "non-empty-uuid", Required: true}}
	agent := []ArgDef{{Name: "agent-guid", BodyName: "agentGuid", Description: "Server agent GUID from events sources", Type: "non-empty-uuid", Required: true}}
	template := []FlagDef{{Name: "template-guid", BodyName: "templateGuid", Description: "Approved work order template GUID", Type: "non-empty-uuid", Required: true}}
	return []Action{
		{
			Group:           "events",
			Name:            "search",
			Description:     "Search server events by host, source or kind; the last 24 hours unless you choose a range",
			ToolName:        "UteamupITManagementEventsSearch",
			HTTPMethod:      "GET",
			RESTPath:        "events",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "query", BodyName: "q", Description: "Text in the host name, source or kind (up to 128 characters)", Type: "string"},
				{Name: "agent-guid", BodyName: "agentGuid", Description: "Only this server agent GUID", Type: "non-empty-uuid"},
				{Name: "source", Description: "Only this source: windows, security, syslog, journald, macos or network", Type: "string", AllowedValues: itEventSources},
				{Name: "from", BodyName: "fromUtc", Description: "Received at or after this time, with a timezone, for example 2026-12-30T22:00:00Z", Type: "string", Timestamp: true},
				{Name: "to", BodyName: "toUtc", Description: "Received before this time, with a timezone (at most 31 days after --from)", Type: "string", Timestamp: true},
				{Name: "limit", BodyName: "pageSize", Description: "Page size (1-100)", Type: "int", Default: 50},
				{Name: "page", Description: "Page number", Type: "int", Default: 1},
			},
		},
		{
			Group:           "events",
			Name:            "show",
			Description:     "Show one event with its count, meaning and next step",
			ToolName:        "UteamupITManagementEventsShow",
			HTTPMethod:      "GET",
			RESTPath:        "events/{eventGuid}",
			Args:            event,
			RejectExtraArgs: true,
		},
		{
			Group:           "events",
			Name:            "sources",
			Description:     "Show which logs each server sends, gaps, skipped events and the estimated daily cost",
			ToolName:        "UteamupITManagementEventsSources",
			HTTPMethod:      "GET",
			RESTPath:        "events/sources",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "agent-guid", BodyName: "agentGuid", Description: "Only this server agent GUID", Type: "non-empty-uuid"},
				{Name: "daily-limit", BodyName: "dailyLimit", Description: "Estimate the cost for this daily limit (1-10000) without changing anything", Type: "int"},
			},
		},
		{
			Group:           "events",
			Name:            "rules",
			Description:     "List the event kinds UteamUP recognises, what they mean and what to do next",
			ToolName:        "UteamupITManagementEventsRules",
			HTTPMethod:      "GET",
			RESTPath:        "events/rules",
			RejectExtraArgs: true,
		},
		{
			Group:           "events",
			Name:            "sources-set",
			Description:     "Replace a server's log sources at a cost you accept (needs ITManagement.Connection.Manage and an active IoT plan)",
			// REST-only: no MCP tool changes log collection, so this ToolName is metadata.
			ToolName:        "UteamupITManagementEventsSourcesSet",
			HTTPMethod:      "PUT",
			RESTPath:        "events/{agentGuid}/sources",
			Args:            agent,
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "source", BodyName: "sources", Description: "Log source, repeatable: windows or security (Windows), syslog or journald (Linux), macos (macOS), network (any)", Type: "stringSlice", Required: true, MaxItems: 6},
				{Name: "sender-guid", BodyName: "senderGuids", Description: "Registered network sender GUID, repeatable up to 64; required with network and refused without it", Type: "stringSlice", Default: []string{}, MaxItems: 64},
				{Name: "retention-days", BodyName: "retentionDays", Description: "Days to keep events (1-90)", Type: "int", Required: true},
				{Name: "daily-limit", BodyName: "dailyLimit", Description: "Most event groups to send in one UTC day (1-10000)", Type: "int", Required: true},
				{Name: "accepted-cost-per-day", BodyName: "acceptedCostPerDay", Description: "The exact estimatedCostPerDay that events sources --daily-limit shows", Type: "decimal", Required: true},
			},
		},
		{
			Group:           "events",
			Name:            "sources-off",
			Description:     "Stop collecting logs from a server (needs ITManagement.Connection.Manage)",
			// REST-only, like sources-set.
			ToolName:        "UteamupITManagementEventsSourcesOff",
			HTTPMethod:      "PUT",
			RESTPath:        "events/{agentGuid}/sources",
			Args:            agent,
			RejectExtraArgs: true,
			// An empty source list clears the policy. The API still range-checks the two numbers.
			FixedBody: map[string]any{"sources": []string{}, "senderGuids": []string{}, "retentionDays": 1, "dailyLimit": 1},
		},
		{
			Group:           "events",
			Name:            "draft",
			Description:     "Draft a work order from an event; a person must approve it before anything is created",
			ToolName:        "UteamupITManagementEventsWork",
			HTTPMethod:      "POST",
			RESTPath:        "events/{eventGuid}/actions",
			Args:            event,
			RejectExtraArgs: true,
			Flags:           template,
			FixedBody:       map[string]any{"mode": "draft"},
		},
		{
			Group:           "events",
			Name:            "workorder",
			Description:     "Create a work order from an event now",
			ToolName:        "UteamupITManagementEventsWork",
			HTTPMethod:      "POST",
			RESTPath:        "events/{eventGuid}/actions",
			Args:            event,
			RejectExtraArgs: true,
			Flags:           template,
			FixedBody:       map[string]any{"mode": "workorder"},
		},
		{
			Group:           "events",
			Name:            "comment",
			Description:     "Add the event summary as a comment on an open work order; running it twice adds two comments",
			ToolName:        "UteamupITManagementEventsComment",
			HTTPMethod:      "POST",
			RESTPath:        "events/{eventGuid}/actions",
			Args:            event,
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "workorder-guid", BodyName: "workorderGuid", Description: "Open work order GUID", Type: "non-empty-uuid", Required: true},
			},
			FixedBody: map[string]any{"mode": "comment"},
		},
	}
}
