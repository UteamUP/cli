package registry

// itAutopilotActions mirrors the read and stop routes of ITAutopilotController. Giving, changing or
// resuming a mandate is left out on purpose: only a person signed in on the web can do that.
func itAutopilotActions() []Action {
	return []Action{
		{
			Group:           "autopilot",
			Name:            "status",
			Description:     "Show how much UPMate may do on its own in IT: level is the mandate, effectiveLevel is what applies now, and code says why it is lower (stopped, automationPaused, expired or personLeft)",
			ToolName:        "UteamupITManagementAutopilotStatus",
			HTTPMethod:      "GET",
			RESTPath:        "autopilot",
			RejectExtraArgs: true,
		},
		{
			Group:           "autopilot",
			Name:            "log",
			Description:     "List what UPMate did under its mandate or left to a person, newest first (use -o json to see full reasons)",
			ToolName:        "UteamupITManagementAutopilotLog",
			HTTPMethod:      "GET",
			RESTPath:        "autopilot/log",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "page", Description: "Page number", Type: "int", Default: 1},
				{Name: "page-size", BodyName: "pageSize", Description: "Page size (1-100)", Type: "int", Default: 25},
			},
		},
		{
			Group:           "autopilot",
			Name:            "stop",
			Description:     "Stop UPMate at once without asking, also in runs that have started. Only an IT manager signed in on the web can resume it",
			ToolName:        "UteamupITManagementAutopilotStop",
			HTTPMethod:      "POST",
			RESTPath:        "autopilot/stop",
			RejectExtraArgs: true,
		},
	}
}
