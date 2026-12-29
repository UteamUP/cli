package registry

import "testing"

func TestServerVersionCallsTheMcpVersionTool(t *testing.T) {
	t.Parallel()
	domain := findDomain("server")
	if domain == nil {
		t.Fatal("server domain is not registered")
	}
	if len(domain.Actions) != 1 {
		t.Fatalf("server actions = %d, want 1 (read-only domain)", len(domain.Actions))
	}
	action := domain.Actions[0]
	if action.Name != "version" || action.ToolName != "UteamupSystemVersion" || !action.MCPOnly || !action.RejectExtraArgs {
		t.Fatalf("action contract = %+v", action)
	}
	if got := mcpToolName(action.ToolName); got != "uteamup_system_version" {
		t.Fatalf("MCP tool = %q, want uteamup_system_version", got)
	}
	if len(action.Args) != 0 || len(action.Flags) != 0 {
		t.Fatalf("version takes no input: args %+v flags %+v", action.Args, action.Flags)
	}
}
