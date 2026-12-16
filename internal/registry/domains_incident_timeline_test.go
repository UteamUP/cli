package registry

import (
	"net/http"
	"testing"
)

const timelineTestEventGUID = "22222222-2222-4222-8222-222222222222"

func TestIncidentTimelineAndCodeLessonActionsMirrorTheBackendRoutes(t *testing.T) {
	rcaAndEvent := map[string]any{"rcaGuid": codingTestGUID, "eventGuid": timelineTestEventGUID}
	tests := []struct {
		domain, action, tool, method, path string
		args                               map[string]any
	}{
		{"incident-timeline", "list", "UteamupRcaTimelineList", "GET", "/api/rootcauseanalysis/timelines", nil},
		{"incident-timeline", "events-by-code", "UteamupIncidentTimelineEventListByCode", "GET",
			"/api/rootcauseanalysis/timeline-events/by-code/" + codingTestGUID, map[string]any{"codeGuid": codingTestGUID}},
		{"incident-timeline", "get", "UteamupRcaTimelineGet", "GET",
			"/api/rootcauseanalysis/" + codingTestGUID + "/timeline", map[string]any{"rcaGuid": codingTestGUID}},
		{"incident-timeline", "event-add", "UteamupRcaTimelineEventAdd", "POST",
			"/api/rootcauseanalysis/" + codingTestGUID + "/timeline/events", map[string]any{"rcaGuid": codingTestGUID}},
		{"incident-timeline", "event-update", "UteamupRcaTimelineEventUpdate", "PUT",
			"/api/rootcauseanalysis/" + codingTestGUID + "/timeline/events/" + timelineTestEventGUID, rcaAndEvent},
		{"incident-timeline", "event-remove", "UteamupRcaTimelineEventRemove", "DELETE",
			"/api/rootcauseanalysis/" + codingTestGUID + "/timeline/events/" + timelineTestEventGUID, rcaAndEvent},
		{"code-lesson", "list", "UteamupCodeLessonList", "GET", "/api/codelessons", nil},
		{"code-lesson", "add", "UteamupCodeLessonAdd", "POST", "/api/codelessons", nil},
		{"code-lesson", "update", "UteamupCodeLessonUpdate", "PUT",
			"/api/codelessons/" + codingTestGUID, map[string]any{"lessonGuid": codingTestGUID}},
		{"code-lesson", "archive", "UteamupCodeLessonArchive", "POST",
			"/api/codelessons/" + codingTestGUID + "/archive", map[string]any{"lessonGuid": codingTestGUID}},
		{"code-lesson", "restore", "UteamupCodeLessonRestore", "POST",
			"/api/codelessons/" + codingTestGUID + "/restore", map[string]any{"lessonGuid": codingTestGUID}},
	}
	for _, test := range tests {
		t.Run(test.domain+"/"+test.action, func(t *testing.T) {
			domain := findDomain(test.domain)
			if domain == nil {
				t.Fatalf("expected %s domain to be registered", test.domain)
			}
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on %s", test.action, test.domain)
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

func TestTimelineEventAddSendsTheEventFields(t *testing.T) {
	request, err := runCodingCommand(t, "incident-timeline", "event-add", codingTestGUID,
		"--short-label", "Trip", "--title", "Turbine tripped on low oil pressure",
		"--code-guid", timelineTestEventGUID, "--occurred-at", "2026-03-04T15:14:00Z",
		"--time-text", "15:14 / 15:26", "--timing-discrepancy-note", "PLC clock 12 min fast",
		"--cause-event-guid", "33333333-3333-4333-8333-333333333333", "--cause-why", "Oil pump stopped",
		"--source-reference", "SCADA log p. 2", "--ongoing", "--sort-order", "3")
	if err != nil {
		t.Fatalf("event-add: %v", err)
	}
	wantPath := "/api/rootcauseanalysis/" + codingTestGUID + "/timeline/events"
	if request.method != http.MethodPost || request.path != wantPath {
		t.Fatalf("request = %s %s, want POST %s", request.method, request.path, wantPath)
	}
	want := map[string]any{
		"shortLabel": "Trip", "title": "Turbine tripped on low oil pressure", "codeGuid": timelineTestEventGUID,
		"occurredAt": "2026-03-04T15:14:00Z", "timeText": "15:14 / 15:26", "timingDiscrepancyNote": "PLC clock 12 min fast",
		"causeEventGuid": "33333333-3333-4333-8333-333333333333", "causeWhy": "Oil pump stopped",
		"sourceReference": "SCADA log p. 2", "ongoing": true, "sortOrder": float64(3),
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	if _, leaked := request.body["rcaGuid"]; leaked {
		t.Errorf("rcaGuid leaked into the body: %#v", request.body)
	}
	if _, sent := request.body["isFuture"]; sent {
		t.Errorf("isFuture = %#v, want it omitted when --future is not passed", request.body["isFuture"])
	}
}

func TestTimelineEventAddWithRowLabelSendsTheProvisionalFlag(t *testing.T) {
	request, err := runCodingCommand(t, "incident-timeline", "event-add", codingTestGUID,
		"--short-label", "Grid", "--title", "Grid operator call", "--row-label", "KRO-RARIK",
		"--provisional-code", "--future", "--due-by", "2026-12-31")
	if err != nil {
		t.Fatalf("event-add: %v", err)
	}
	want := map[string]any{"rowLabel": "KRO-RARIK", "isProvisionalCode": true, "isFuture": true, "dueBy": "2026-12-31"}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
}

func TestTimelineEventAddRequiresTitleAndShortLabel(t *testing.T) {
	request, err := runCodingCommand(t, "incident-timeline", "event-add", codingTestGUID, "--row-label", "KRO-RARIK")
	if err == nil {
		t.Fatal("expected a missing required flag error")
	}
	if request != nil {
		t.Fatalf("sent %s %s without the required fields", request.method, request.path)
	}
}

func TestTimelineEventActionsRejectInvalidGuidsBeforeSending(t *testing.T) {
	cases := [][]string{
		{"get", "not-a-guid"},
		{"event-add", "not-a-guid", "--short-label", "A", "--title", "B"},
		{"event-update", codingTestGUID, "not-a-guid", "--short-label", "A", "--title", "B"},
		{"event-remove", "not-a-guid", timelineTestEventGUID},
		{"event-add", codingTestGUID, "--short-label", "A", "--title", "B", "--cause-event-guid", "nope"},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "incident-timeline", args...)
		if err == nil {
			t.Fatalf("%v: expected a GUID validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s despite the invalid GUID", args, request.method, request.path)
		}
	}
}

func TestTimelineEventRemoveSendsDeleteWithoutABody(t *testing.T) {
	request, err := runCodingCommand(t, "incident-timeline", "event-remove", codingTestGUID, timelineTestEventGUID)
	if err != nil {
		t.Fatalf("event-remove: %v", err)
	}
	wantPath := "/api/rootcauseanalysis/" + codingTestGUID + "/timeline/events/" + timelineTestEventGUID
	if request.method != http.MethodDelete || request.path != wantPath {
		t.Fatalf("request = %s %s, want DELETE %s", request.method, request.path, wantPath)
	}
	if len(request.query) != 0 {
		t.Errorf("query = %v, want none", request.query)
	}
}

func TestCodeLessonListSendsFiltersAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "code-lesson", "list",
		"--code-guid", codingTestGUID, "--include-child-codes", "--include-archived")
	if err != nil {
		t.Fatalf("code-lesson list: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/codelessons" {
		t.Fatalf("request = %s %s, want GET /api/codelessons", request.method, request.path)
	}
	want := map[string]string{"codeGuid": codingTestGUID, "includeChildCodes": "true", "includeArchived": "true"}
	for key, value := range want {
		if got := request.query.Get(key); got != value {
			t.Errorf("query %s = %q, want %q", key, got, value)
		}
	}
}

func TestCodeLessonAddSendsTheLesson(t *testing.T) {
	request, err := runCodingCommand(t, "code-lesson", "add", "--code-guid", codingTestGUID,
		"--text", "Check the oil pump breaker after every trip", "--rca-guid", timelineTestEventGUID)
	if err != nil {
		t.Fatalf("code-lesson add: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/codelessons" {
		t.Fatalf("request = %s %s, want POST /api/codelessons", request.method, request.path)
	}
	want := map[string]any{"codeGuid": codingTestGUID, "text": "Check the oil pump breaker after every trip", "rcaGuid": timelineTestEventGUID}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	if _, sent := request.body["eventGuid"]; sent {
		t.Errorf("eventGuid = %#v, want it omitted", request.body["eventGuid"])
	}
}

func TestCodeLessonAddRequiresCodeAndText(t *testing.T) {
	for _, args := range [][]string{{"add", "--text", "x"}, {"add", "--code-guid", codingTestGUID}, {"add", "--code-guid", "bad", "--text", "x"}} {
		request, err := runCodingCommand(t, "code-lesson", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}

func TestCodeLessonUpdateSendsOnlyTheText(t *testing.T) {
	request, err := runCodingCommand(t, "code-lesson", "update", codingTestGUID, "--text", "Updated lesson")
	if err != nil {
		t.Fatalf("code-lesson update: %v", err)
	}
	if request.method != http.MethodPut || request.path != "/api/codelessons/"+codingTestGUID {
		t.Fatalf("request = %s %s, want PUT /api/codelessons/%s", request.method, request.path, codingTestGUID)
	}
	if len(request.body) != 1 || request.body["text"] != "Updated lesson" {
		t.Errorf("body = %#v, want only text", request.body)
	}
}

func TestTimelineEventsByCodeSendsAGetForTheCode(t *testing.T) {
	request, err := runCodingCommand(t, "incident-timeline", "events-by-code", codingTestGUID)
	if err != nil {
		t.Fatalf("events-by-code: %v", err)
	}
	want := "/api/rootcauseanalysis/timeline-events/by-code/" + codingTestGUID
	if request.method != http.MethodGet || request.path != want {
		t.Fatalf("request = %s %s, want GET %s", request.method, request.path, want)
	}
	if len(request.query) != 0 {
		t.Errorf("unexpected query: %v", request.query)
	}
}

func TestTimelineEventsByCodeRejectsANonGuidCodeBeforeSending(t *testing.T) {
	request, err := runCodingCommand(t, "incident-timeline", "events-by-code", "1' OR 1=1")
	if err == nil {
		t.Fatal("expected a GUID validation error")
	}
	if request != nil {
		t.Fatalf("sent %s %s despite the invalid GUID", request.method, request.path)
	}
}
