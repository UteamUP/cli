package registry

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestITBaselineRoutes(t *testing.T) {
	domain := findDomain("itmanagement")
	for _, op := range []string{"show", "feedback", "reset", "preferences", "explain"} {
		var action Action
		for _, candidate := range domain.Actions {
			if candidate.Group == "baseline" && candidate.Name == op {
				action = candidate
				break
			}
		}
		if action.Name == "" {
			t.Fatalf("missing it baseline %s", op)
		}
		want, method := "/api/itmanagement/baseline/"+op, http.MethodPost
		if op == "show" {
			want, method = "/api/itmanagement/baseline", http.MethodGet
		}
		path, _ := buildRESTPath(domain, action, map[string]any{})
		if action.Group != "baseline" || path != want || action.HTTPMethod != method || !strings.HasPrefix(action.ToolName, "UteamupITManagementBaseline") {
			t.Errorf("it baseline %s has wrong route or tool: %s %s", op, path, action.ToolName)
		}
	}
}

func TestITBaselineCommandPayloads(t *testing.T) {
	const at = "2027-01-01T09:00:00Z"
	request, err := runCodingCommand(t, "itmanagement", "baseline", "show", "--resource-guid", codingTestGUID)
	if err != nil || request == nil || request.method != http.MethodGet || request.path != "/api/itmanagement/baseline" ||
		request.query.Get("resourceGuid") != codingTestGUID || len(request.body) != 0 {
		t.Fatalf("show request = %#v, err = %v", request, err)
	}
	for _, tc := range []struct {
		action string
		flags  []string
		body   map[string]any
	}{
		{"preferences", []string{"--daily-limit", "0"}, map[string]any{"dailyLimit": float64(0)}},
		{"reset", []string{"--resource-guid", codingTestGUID, "--confirmed"}, map[string]any{"resourceGuid": codingTestGUID, "confirmed": true}},
		{"feedback", []string{"--resource-guid", codingTestGUID, "--at", at, "--metric", "disk", "--drive", "/", "--answer", "planned"},
			map[string]any{"resourceGuid": codingTestGUID, "atUtc": at, "metric": "disk", "drive": "/", "answer": "planned"}},
		{"explain", []string{"--resource-guid", codingTestGUID, "--at", at, "--metric", "cpu"},
			map[string]any{"resourceGuid": codingTestGUID, "atUtc": at, "metric": "cpu"}},
		{"explain", []string{"--resource-guid", codingTestGUID, "--at", at, "--metric", "cpu", "--confirmed-credits", "2", "--language", "is"},
			map[string]any{"resourceGuid": codingTestGUID, "atUtc": at, "metric": "cpu", "confirmedCredits": float64(2), "language": "is"}},
	} {
		request, err := runCodingCommand(t, "itmanagement", append([]string{"baseline", tc.action}, tc.flags...)...)
		if err != nil || request == nil || request.method != http.MethodPost || request.path != "/api/itmanagement/baseline/"+tc.action ||
			len(request.query) != 0 || !reflect.DeepEqual(request.body, tc.body) {
			t.Errorf("%s request = %#v, err = %v", tc.action, request, err)
		}
	}
}

func TestITBaselineRejectsInvalidSelectionsLocally(t *testing.T) {
	for _, args := range [][]string{
		{"show", codingTestGUID},
		{"show", "--resource-guid", emptyUUIDValue},
		{"reset", "--resource-guid", codingTestGUID},
		{"reset", "--resource-guid", codingTestGUID, "--confirmed=false"},
		{"feedback", "--resource-guid", codingTestGUID, "--metric", "cpu", "--at", "2027-01-01T09:00:00Z", "--answer", "dismiss"},
	} {
		request, err := runCodingCommand(t, "itmanagement", append([]string{"baseline"}, args...)...)
		if err == nil || request != nil {
			t.Errorf("%v should fail before sending, got %#v and %v", args, request, err)
		}
	}
}
