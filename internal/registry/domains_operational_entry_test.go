package registry

import "testing"

func TestOperationalEntryWorkorderLeavesDateDefaultsToTheServer(t *testing.T) {
	action := findAction(findDomain("workorder"), "create")
	flags := flagsToMap(action.Flags)
	review := flags["entry-review"]
	if !action.MCPOnly || !review.Required || !review.JSONFile || review.BodyName != "entryReview" {
		t.Fatalf("workorder review must reach the authoritative MCP gate: %+v", review)
	}
	for _, name := range []string{"start-utc", "due-utc"} {
		if flag := flags[name]; flag.Required || flag.Default != nil {
			t.Fatalf("--%s cannot invent a date or prevent a configured scheduling disposition: %+v", name, flag)
		}
	}
	if p := flags["priority"]; p.Required || p.Default != nil {
		t.Fatalf("the server must decide when priority may default: %+v", p)
	}
	if docs := flags["document-guids"]; docs.BodyName != "documentGuids" || docs.Type != "stringSlice" {
		t.Fatalf("photo linkage must use public document GUIDs: %+v", docs)
	}
}

func TestOperationalEntryJournalReviewedActionPreservesRootEnvelope(t *testing.T) {
	action := findAction(findDomain("journal"), "create-reviewed")
	if action == nil || !action.MCPOnly || action.ToolName != "UteamupJournalCreate" {
		t.Fatalf("reviewed journal must call the central MCP creation gate: %+v", action)
	}
	file := flagsToMap(action.Flags)["from-json"]
	if !file.Required || !file.RootJSONObjectFile || file.JSONFile || file.BodyName != "" {
		t.Fatalf("model and entryReview must be preserved as sibling arguments: %+v", file)
	}
}
