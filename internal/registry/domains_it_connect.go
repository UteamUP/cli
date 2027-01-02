package registry

// Only the reviewed scope GUID crosses this boundary. Provider credentials stay in IT & Cloud.
func itConnectActions() []Action {
	var actions []Action
	for _, provider := range []string{"azure", "aws", "google", "server"} {
		actions = append(actions, Action{Group: "connect",
			Name: provider, Description: "Preview " + provider + " access. Test and connect may incur provider charges. Never put credentials in the CLI.",
			ToolName: "UteamupITManagementConnect", HTTPMethod: "POST", RESTPath: "connect",
			FixedBody: map[string]any{"providers": []string{provider}},
			Flags: []FlagDef{
				{Name: "action", Type: "string", Description: "preview (default), test, connect or pause", AllowedValues: []string{"preview", "test", "connect", "pause"}},
				{Name: "interval-minutes", BodyName: "intervalMinutes", Type: "int", Description: "Minimum time between reads: 15, 60 (default), 360 or 1440 minutes"},
				{Name: "scope-guid", BodyName: "scopeGuid", Type: "non-empty-uuid", Description: "Limit the action to one reviewed inventory scope"},
			},
		})
	}
	return actions
}
