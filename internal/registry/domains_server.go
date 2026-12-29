package registry

// The UteamUP server build this CLI talks to. `uteamup version` reports the CLI itself.
func init() {
	Register(&Domain{
		Name:        "server",
		Description: "Information about the UteamUP server this CLI talks to",
		Actions: []Action{
			{Name: "version", Description: "Show the server's release version, git commit and environment", ToolName: "UteamupSystemVersion", MCPOnly: true, RejectExtraArgs: true},
		},
	})
}
