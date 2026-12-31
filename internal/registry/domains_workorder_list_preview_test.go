package registry

import (
	"strings"
	"testing"
)

func TestWorkorderListPreviewPostsGuidOnlyResources(t *testing.T) {
	d := findDomain("workorder")
	if d == nil {
		t.Fatal("missing workorder domain")
	}
	var action *Action
	for i := range d.Actions {
		if d.Actions[i].Name == "list-preview" {
			action = &d.Actions[i]
		}
	}
	if action == nil {
		t.Fatal("missing list-preview action")
	}
	if action.HTTPMethod != "POST" || action.RESTPath != "list-preview" || action.ToolName != "UteamupWorkorderListPreview" {
		t.Fatalf("list-preview must POST to workorder/list-preview via UteamupWorkorderListPreview, got %s %s %s",
			action.HTTPMethod, action.RESTPath, action.ToolName)
	}
	if len(action.Args) != 0 {
		t.Fatal("list-preview takes no positional arguments")
	}
	want := map[string]string{
		"check-list-guids": "checkListGuids", "task-list-guids": "taskListGuids",
		"template-guid": "templateGuid", "plan-item-guid": "planItemGuid",
		"asset-guids": "assetGuids", "asset-group-guids": "assetGroupGuids", "part-guids": "partGuids",
		"tool-guids": "toolGuids", "chemical-guids": "chemicalGuids", "maintenance-type": "maintenanceType",
	}
	for _, flag := range action.Flags {
		body, ok := want[flag.Name]
		if !ok {
			t.Errorf("unexpected flag %s", flag.Name)
			continue
		}
		if flag.BodyName != body || flag.Required {
			t.Errorf("flag %s must be optional and bound to %s", flag.Name, body)
		}
		if flag.Name == "template-guid" || flag.Name == "plan-item-guid" {
			if flag.Type != "uuid" {
				t.Errorf("expected GUID for %s", flag.Name)
			}
		} else if flag.Name != "maintenance-type" && flag.Type != "stringSlice" {
			t.Errorf("flag %s must accept several GUIDs", flag.Name)
		}
		delete(want, flag.Name)
	}
	for missing := range want {
		t.Errorf("missing flag %s", missing)
	}
}

func TestWorkorderTimePreviewSwitchDescribedOnBothReadPaths(t *testing.T) {
	for _, name := range []string{"time", "list-preview"} {
		_, action := domainAction(t, "workorder", name)
		if !strings.Contains(action.Description, "Preview") || !strings.Contains(action.Description, "WorkorderTimeComparison") {
			t.Errorf("missing opt-in for %s", name)
		}
	}
}

func TestWorkorderTimeAndEstimateInputs(t *testing.T) {
	domain, action := domainAction(t, "workorder", "time")
	path, _ := buildRESTPath(domain, action, map[string]any{"workorderGuid": "wo-guid"})
	if action.ToolName != "UteamupWorkorderTimeGet" || action.HTTPMethod != "GET" ||
		path != "/api/workorder/by-guid/wo-guid/time" || len(action.Args) != 1 ||
		!action.Args[0].Required || action.Args[0].Type != "non-empty-uuid" {
		t.Fatalf("unexpected comparison action: %+v", action)
	}
	_, create := domainAction(t, "workorder", "create")
	if !create.MCPOnly {
		t.Fatal("creation requires MCP review")
	}
	required := map[string]string{"estimatedMinutes": "int", "estimateSource": "string", "taskListGuids": "stringSlice", "checkListGuids": "stringSlice"}
	for _, flag := range create.Flags {
		if flag.Type == required[flag.BodyName] && !flag.Required {
			delete(required, flag.BodyName)
		}
	}
	if len(required) != 0 {
		t.Fatalf("missing estimate flags %v", required)
	}
}
