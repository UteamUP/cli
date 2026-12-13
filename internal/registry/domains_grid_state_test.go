package registry

import (
	"net/http"
	"strings"
	"testing"
)

func TestGridStateActionsMirrorTheBackendRoutes(t *testing.T) {
	const base = "/api/gridstate"
	plant := map[string]any{"plantGuid": codingTestGUID}
	element := map[string]any{"elementGuid": codingTestGUID}
	rule := map[string]any{"ruleGuid": codingTestGUID}
	code := map[string]any{"codeGuid": codingTestGUID}
	tests := []struct {
		action, tool, method, path string
		args                       map[string]any
	}{
		{"availability", "UteamupGridStateAvailability", "GET", base + "/availability", nil},
		{"get", "UteamupGridStateGet", "GET", base, nil},
		{"codes", "UteamupGridStateCodes", "GET", base + "/codes", nil},
		{"workorders", "UteamupGridStateWorkorders", "GET", base + "/workorders", nil},
		{"verdict", "UteamupGridStateVerdict", "GET", base + "/verdict", nil},
		{"workorder-verdicts", "UteamupGridStateWorkorderVerdicts", "POST", base + "/workorders/verdicts", nil},
		{"plants-list", "UteamupGridStatePlantList", "GET", base + "/plants", nil},
		{"plants-create", "UteamupGridStatePlantCreate", "POST", base + "/plants", nil},
		{"plants-update", "UteamupGridStatePlantUpdate", "PUT", base + "/plants/" + codingTestGUID, plant},
		{"plants-archive", "UteamupGridStatePlantArchive", "POST", base + "/plants/" + codingTestGUID + "/archive", plant},
		{"plants-restore", "UteamupGridStatePlantRestore", "POST", base + "/plants/" + codingTestGUID + "/restore", plant},
		{"elements-list", "UteamupGridStateElementList", "GET", base + "/elements", nil},
		{"elements-create", "UteamupGridStateElementCreate", "POST", base + "/elements", nil},
		{"elements-update", "UteamupGridStateElementUpdate", "PUT", base + "/elements/" + codingTestGUID, element},
		{"elements-archive", "UteamupGridStateElementArchive", "POST", base + "/elements/" + codingTestGUID + "/archive", element},
		{"elements-restore", "UteamupGridStateElementRestore", "POST", base + "/elements/" + codingTestGUID + "/restore", element},
		{"elements-set-out", "UteamupGridStateElementSetOut", "POST", base + "/elements/" + codingTestGUID + "/out", element},
		{"rules-list", "UteamupGridStateRuleList", "GET", base + "/rules", nil},
		{"rules-create", "UteamupGridStateRuleCreate", "POST", base + "/rules", nil},
		{"rules-update", "UteamupGridStateRuleUpdate", "PUT", base + "/rules/" + codingTestGUID, rule},
		{"rules-delete", "UteamupGridStateRuleDelete", "DELETE", base + "/rules/" + codingTestGUID, rule},
		{"risk-classes-get", "UteamupGridStateRiskClassList", "GET", base + "/risk-classes", nil},
		{"risk-classes-set", "UteamupGridStateRiskClassSet", "PUT", base + "/risk-classes", nil},
		{"code-override-set", "UteamupGridStateCodeOverrideSet", "PUT", base + "/code-overrides/" + codingTestGUID, code},
		{"code-override-clear", "UteamupGridStateCodeOverrideClear", "DELETE", base + "/code-overrides/" + codingTestGUID, code},
		{"matrix-get", "UteamupGridStateMatrixGet", "GET", base + "/matrix", nil},
		{"matrix-set", "UteamupGridStateMatrixSet", "PUT", base + "/matrix", nil},
	}
	domain := findDomain("grid-state")
	if domain == nil {
		t.Fatal("expected grid-state domain to be registered")
	}
	if len(domain.Actions) != len(tests) {
		t.Errorf("grid-state has %d actions, test covers %d", len(domain.Actions), len(tests))
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on grid-state", test.action)
			}
			if action.ToolName != test.tool {
				t.Errorf("ToolName = %q, want %q", action.ToolName, test.tool)
			}
			if action.HTTPMethod != test.method {
				t.Errorf("HTTPMethod = %q, want %q", action.HTTPMethod, test.method)
			}
			args := test.args
			if args == nil {
				args = map[string]any{}
			}
			if path, _ := buildRESTPath(domain, *action, args); path != test.path {
				t.Errorf("path = %q, want %q", path, test.path)
			}
		})
	}
}

func TestGridStateGetSendsTheDate(t *testing.T) {
	request, err := runCodingCommand(t, "grid-state", "get", "--date", "2026-12-14")
	if err != nil {
		t.Fatalf("grid-state get: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/gridstate" {
		t.Fatalf("request = %s %s, want GET /api/gridstate", request.method, request.path)
	}
	if got := request.query.Get("date"); got != "2026-12-14" {
		t.Errorf("date = %q, want 2026-12-14", got)
	}
}

func TestGridStateCodesAndWorkordersSendPlantAndDate(t *testing.T) {
	for _, action := range []string{"codes", "workorders"} {
		t.Run(action, func(t *testing.T) {
			request, err := runCodingCommand(t, "grid-state", action, "--plant-guid", codingTestGUID, "--date", "2026-12-14")
			if err != nil {
				t.Fatalf("grid-state %s: %v", action, err)
			}
			if request.method != http.MethodGet || request.path != "/api/gridstate/"+action {
				t.Fatalf("request = %s %s, want GET /api/gridstate/%s", request.method, request.path, action)
			}
			if request.query.Get("plantGuid") != codingTestGUID || request.query.Get("date") != "2026-12-14" {
				t.Errorf("query = %v, want plantGuid and date", request.query)
			}
		})
	}
}

func TestGridStatePlantCreateSendsTheRootCodes(t *testing.T) {
	request, err := runCodingCommand(t, "grid-state", "plants-create", "--name", "Folaldaháls", "--short-code", "FOL",
		"--root-code-guids", codingTestGUID+","+timelineTestEventGUID)
	if err != nil {
		t.Fatalf("plants-create: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/gridstate/plants" {
		t.Fatalf("request = %s %s, want POST /api/gridstate/plants", request.method, request.path)
	}
	if request.body["name"] != "Folaldaháls" || request.body["shortCode"] != "FOL" {
		t.Errorf("body = %#v", request.body)
	}
	roots, ok := request.body["rootCodeGuids"].([]any)
	if !ok || len(roots) != 2 || roots[0] != codingTestGUID || roots[1] != timelineTestEventGUID {
		t.Errorf("rootCodeGuids = %#v", request.body["rootCodeGuids"])
	}
}

func TestGridStateElementUpdateSendsTheElement(t *testing.T) {
	request, err := runCodingCommand(t, "grid-state", "elements-update", codingTestGUID, "--name", "Sigöldulína 4",
		"--short-code", "SI4", "--kind", "line", "--voltage-kv", "220", "--operator-name", "Landsnet",
		"--shared-line-guid", timelineTestEventGUID)
	if err != nil {
		t.Fatalf("elements-update: %v", err)
	}
	wantPath := "/api/gridstate/elements/" + codingTestGUID
	if request.method != http.MethodPut || request.path != wantPath {
		t.Fatalf("request = %s %s, want PUT %s", request.method, request.path, wantPath)
	}
	want := map[string]any{
		"name": "Sigöldulína 4", "shortCode": "SI4", "kind": "line", "voltageKv": float64(220),
		"operatorName": "Landsnet", "sharedLineGuid": timelineTestEventGUID,
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	if _, leaked := request.body["elementGuid"]; leaked {
		t.Errorf("elementGuid leaked into the body: %#v", request.body)
	}
}

func TestGridStateElementSetOutSendsIsOutAndNote(t *testing.T) {
	for _, test := range []struct {
		flag string
		want bool
	}{{"--is-out", true}, {"--is-out=false", false}} {
		request, err := runCodingCommand(t, "grid-state", "elements-set-out", codingTestGUID, test.flag, "--note", "Viðhald")
		if err != nil {
			t.Fatalf("elements-set-out %s: %v", test.flag, err)
		}
		if request.body["isOut"] != test.want || request.body["note"] != "Viðhald" {
			t.Errorf("%s body = %#v", test.flag, request.body)
		}
	}
}

func TestGridStateRuleCreateSendsModeAndElements(t *testing.T) {
	request, err := runCodingCommand(t, "grid-state", "rules-create", "--plant-guid", codingTestGUID, "--mode", "island",
		"--element-guids", codingTestGUID, "--element-guids", timelineTestEventGUID)
	if err != nil {
		t.Fatalf("rules-create: %v", err)
	}
	if request.body["plantGuid"] != codingTestGUID || request.body["mode"] != "island" {
		t.Errorf("body = %#v", request.body)
	}
	elements, ok := request.body["elementGuids"].([]any)
	if !ok || len(elements) != 2 {
		t.Errorf("elementGuids = %#v, want two", request.body["elementGuids"])
	}
}

func TestGridStateRuleDeleteSendsNoBody(t *testing.T) {
	request, err := runCodingCommand(t, "grid-state", "rules-delete", codingTestGUID)
	if err != nil {
		t.Fatalf("rules-delete: %v", err)
	}
	if request.method != http.MethodDelete || request.path != "/api/gridstate/rules/"+codingTestGUID {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if len(request.body) != 0 || len(request.query) != 0 {
		t.Errorf("body = %#v query = %v, want neither", request.body, request.query)
	}
}

func TestGridStateRiskClassesAndMatrixSetSendTheJsonFile(t *testing.T) {
	tests := []struct{ action, field, content, firstKey, firstValue string }{
		{"risk-classes-set", "rules", `[{"letters":"MAV","unitScope":"nonZero","riskClass":"unit"},{"letters":"M","unitScope":"any","riskClass":"plant"}]`, "letters", "MAV"},
		{"matrix-set", "cells", `[{"mode":"weakened","riskClass":"plant","tone":"forbidden"},{"mode":"island","riskClass":"unit","tone":"forbidden"}]`, "mode", "weakened"},
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			path := writeUploadFixture(t, "rows.json", test.content)
			request, err := runCodingCommand(t, "grid-state", test.action, "--file", path)
			if err != nil {
				t.Fatalf("%s: %v", test.action, err)
			}
			if request.method != http.MethodPut {
				t.Fatalf("method = %s, want PUT", request.method)
			}
			rows, ok := request.body[test.field].([]any)
			if !ok || len(rows) != 2 {
				t.Fatalf("%s = %#v, want two rows", test.field, request.body[test.field])
			}
			first, _ := rows[0].(map[string]any)
			if first[test.firstKey] != test.firstValue {
				t.Errorf("first row = %#v", first)
			}
		})
	}
}

func TestGridStateCodeOverrideSetSendsTheRiskClass(t *testing.T) {
	request, err := runCodingCommand(t, "grid-state", "code-override-set", codingTestGUID, "--risk-class", "mishap")
	if err != nil {
		t.Fatalf("code-override-set: %v", err)
	}
	if request.method != http.MethodPut || request.path != "/api/gridstate/code-overrides/"+codingTestGUID {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if request.body["riskClass"] != "mishap" {
		t.Errorf("riskClass = %#v, want mishap", request.body["riskClass"])
	}
}

func TestGridStateRejectsInvalidInputBeforeSending(t *testing.T) {
	cases := [][]string{
		{"codes"},
		{"codes", "--plant-guid", "nope"},
		{"plants-create", "--name", "Folaldaháls"},
		{"plants-update", "not-a-guid", "--name", "F", "--short-code", "FOL"},
		{"elements-create", "--name", "Lína", "--short-code", "L1", "--kind", "cable"},
		{"elements-create", "--name", "Lína", "--short-code", "L1", "--kind", "line", "--asset-guid", "nope"},
		{"elements-set-out", codingTestGUID},
		{"rules-create", "--plant-guid", codingTestGUID, "--mode", "normal", "--element-guids", codingTestGUID},
		{"rules-create", "--plant-guid", codingTestGUID, "--mode", "island"},
		{"rules-delete", "not-a-guid"},
		{"risk-classes-set"},
		{"matrix-set"},
		{"code-override-set", codingTestGUID, "--risk-class", "severe"},
		{"code-override-clear", "not-a-guid"},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "grid-state", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}

func TestGridStateVerdictSendsCodeAndDateAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "grid-state", "verdict", "--code-guid", codingTestGUID, "--date", "2026-12-14")
	if err != nil {
		t.Fatalf("verdict: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/gridstate/verdict" {
		t.Fatalf("request = %s %s, want GET /api/gridstate/verdict", request.method, request.path)
	}
	if request.query.Get("codeGuid") != codingTestGUID || request.query.Get("date") != "2026-12-14" {
		t.Errorf("query = %v, want codeGuid and date", request.query)
	}
	if len(request.body) != 0 {
		t.Errorf("body = %#v, want none", request.body)
	}
}

func TestGridStateWorkorderVerdictsSendsTheGuidsAndDateInTheBody(t *testing.T) {
	request, err := runCodingCommand(t, "grid-state", "workorder-verdicts",
		"--workorder-guids", codingTestGUID+","+timelineTestEventGUID, "--date", "2026-12-14")
	if err != nil {
		t.Fatalf("workorder-verdicts: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/gridstate/workorders/verdicts" {
		t.Fatalf("request = %s %s, want POST /api/gridstate/workorders/verdicts", request.method, request.path)
	}
	guids, ok := request.body["workorderGuids"].([]any)
	if !ok || len(guids) != 2 || guids[0] != codingTestGUID || guids[1] != timelineTestEventGUID {
		t.Errorf("workorderGuids = %#v, want both GUIDs in order", request.body["workorderGuids"])
	}
	if request.body["date"] != "2026-12-14" {
		t.Errorf("date = %#v, want 2026-12-14", request.body["date"])
	}
	if len(request.query) != 0 {
		t.Errorf("query = %v, want none", request.query)
	}
}

func TestGridStateWorkorderVerdictsAcceptsExactly200Guids(t *testing.T) {
	request, err := runCodingCommand(t, "grid-state", "workorder-verdicts", "--workorder-guids", repeatedGUIDList(200))
	if err != nil {
		t.Fatalf("200 work orders: %v", err)
	}
	if guids, _ := request.body["workorderGuids"].([]any); len(guids) != 200 {
		t.Errorf("sent %d GUIDs, want 200", len(guids))
	}
}

func TestGridStateVerdictsRejectInvalidInputBeforeSending(t *testing.T) {
	cases := [][]string{
		{"verdict"},
		{"verdict", "--code-guid", "nope"},
		{"verdict", "--code-guid", "00000000-0000-0000-0000-000000000000"},
		{"workorder-verdicts"},
		{"workorder-verdicts", "--workorder-guids", repeatedGUIDList(201)},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "grid-state", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args[0])
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args[0], request.method, request.path)
		}
	}
}

func repeatedGUIDList(count int) string {
	guids := make([]string, count)
	for index := range guids {
		guids[index] = codingTestGUID
	}
	return strings.Join(guids, ",")
}
