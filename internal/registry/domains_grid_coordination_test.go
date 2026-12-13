package registry

import (
	"net/http"
	"testing"
)

const gridCoordinationTestItemGUID = "33333333-3333-4333-8333-333333333333"

func TestGridCoordinationActionsMirrorTheBackendRoutes(t *testing.T) {
	const base = "/api/gridcoordination"
	space := map[string]any{"spaceGuid": codingTestGUID}
	spaceURL := base + "/spaces/" + codingTestGUID
	outage := map[string]any{"spaceGuid": codingTestGUID, "outageGuid": gridCoordinationTestItemGUID}
	job := map[string]any{"spaceGuid": codingTestGUID, "jobGuid": gridCoordinationTestItemGUID}
	request := map[string]any{"requestGuid": gridCoordinationTestItemGUID}
	tests := []struct {
		action, tool, method, path string
		args                       map[string]any
	}{
		{"spaces", "UteamupGridCoordinationSpaceList", "GET", base + "/spaces", nil},
		{"space-create", "UteamupGridCoordinationSpaceCreate", "POST", base + "/spaces", nil},
		{"space-get", "UteamupGridCoordinationSpaceGet", "GET", spaceURL, space},
		{"space-update", "UteamupGridCoordinationSpaceUpdate", "PUT", spaceURL, space},
		{"invite", "UteamupGridCoordinationMemberInvite", "POST", spaceURL + "/members", space},
		{"accept-membership", "UteamupGridCoordinationMembershipAccept", "POST", spaceURL + "/membership/accept", space},
		{"decline-membership", "UteamupGridCoordinationMembershipDecline", "POST", spaceURL + "/membership/decline", space},
		{"leave", "UteamupGridCoordinationMembershipLeave", "POST", spaceURL + "/membership/leave", space},
		{"lines-import", "UteamupGridCoordinationLineImport", "POST", spaceURL + "/lines/import", space},
		{"outage-add", "UteamupGridCoordinationOutageAdd", "POST", spaceURL + "/outages", space},
		{"outage-update", "UteamupGridCoordinationOutageUpdate", "PUT", spaceURL + "/outages/" + gridCoordinationTestItemGUID, outage},
		{"outage-cancel", "UteamupGridCoordinationOutageCancel", "POST", spaceURL + "/outages/" + gridCoordinationTestItemGUID + "/cancel", outage},
		{"job-add", "UteamupGridCoordinationJobAdd", "POST", spaceURL + "/jobs", space},
		{"job-update", "UteamupGridCoordinationJobUpdate", "PUT", spaceURL + "/jobs/" + gridCoordinationTestItemGUID, job},
		{"job-cancel", "UteamupGridCoordinationJobCancel", "POST", spaceURL + "/jobs/" + gridCoordinationTestItemGUID + "/cancel", job},
		{"request-send", "UteamupGridCoordinationRequestSend", "POST", spaceURL + "/requests", space},
		{"request-accept", "UteamupGridCoordinationRequestAccept", "POST", base + "/requests/" + gridCoordinationTestItemGUID + "/accept", request},
		{"request-decline", "UteamupGridCoordinationRequestDecline", "POST", base + "/requests/" + gridCoordinationTestItemGUID + "/decline", request},
		{"log", "UteamupGridCoordinationLog", "GET", spaceURL + "/log", space},
	}
	domain := findDomain("grid-coordination")
	if domain == nil {
		t.Fatal("expected grid-coordination domain to be registered")
	}
	if len(domain.Actions) != len(tests) {
		t.Errorf("grid-coordination has %d actions, test covers %d", len(domain.Actions), len(tests))
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on grid-coordination", test.action)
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

func TestGridCoordinationSpaceGetSendsTheDate(t *testing.T) {
	request, err := runCodingCommand(t, "grid-coordination", "space-get", codingTestGUID, "--date", "2026-12-14")
	if err != nil {
		t.Fatalf("space-get: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/gridcoordination/spaces/"+codingTestGUID {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if got := request.query.Get("date"); got != "2026-12-14" {
		t.Errorf("date = %q, want 2026-12-14", got)
	}
	if request.query.Has("spaceGuid") {
		t.Errorf("spaceGuid leaked into the query: %v", request.query)
	}
}

func TestGridCoordinationSpaceCreateAndInviteSendTheRole(t *testing.T) {
	created, err := runCodingCommand(t, "grid-coordination", "space-create", "--name", "Suðurland", "--role", "tso")
	if err != nil {
		t.Fatalf("space-create: %v", err)
	}
	if created.body["name"] != "Suðurland" || created.body["role"] != "tso" {
		t.Errorf("space-create body = %#v", created.body)
	}
	invited, err := runCodingCommand(t, "grid-coordination", "invite", codingTestGUID,
		"--tenant-guid", gridCoordinationTestItemGUID, "--role", "generator")
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	if invited.path != "/api/gridcoordination/spaces/"+codingTestGUID+"/members" {
		t.Errorf("invite path = %s", invited.path)
	}
	if invited.body["tenantGuid"] != gridCoordinationTestItemGUID || invited.body["role"] != "generator" {
		t.Errorf("invite body = %#v", invited.body)
	}
	if _, leaked := invited.body["spaceGuid"]; leaked {
		t.Errorf("spaceGuid leaked into the body: %#v", invited.body)
	}
}

func TestGridCoordinationSpaceUpdateSendsBoundsAndPlan(t *testing.T) {
	request, err := runCodingCommand(t, "grid-coordination", "space-update", codingTestGUID, "--name", "Suðurland",
		"--map-bounds-json", "[-20.5,63.8,-18.5,64.4]", "--plan-from-date", "2026-12-14", "--plan-days", "21")
	if err != nil {
		t.Fatalf("space-update: %v", err)
	}
	want := map[string]any{
		"name": "Suðurland", "mapBoundsJson": "[-20.5,63.8,-18.5,64.4]", "planFromDate": "2026-12-14", "planDays": float64(21),
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
}

func TestGridCoordinationLinesImportSendsTheGeoJson(t *testing.T) {
	path := writeUploadFixture(t, "lines.geojson", `{"type":"FeatureCollection","features":[{"type":"Feature",`+
		`"properties":{"name":"Sigöldulína 4","voltage":"220","operator":"Landsnet","ref":"way/123"},`+
		`"geometry":{"type":"LineString","coordinates":[[-19.1,64.1],[-19.0,64.0]]}}]}`)
	request, err := runCodingCommand(t, "grid-coordination", "lines-import", codingTestGUID, "--file", path)
	if err != nil {
		t.Fatalf("lines-import: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/gridcoordination/spaces/"+codingTestGUID+"/lines/import" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	collection, ok := request.body["geoJson"].(map[string]any)
	if !ok || collection["type"] != "FeatureCollection" {
		t.Fatalf("geoJson = %#v, want the FeatureCollection", request.body["geoJson"])
	}
	if features, _ := collection["features"].([]any); len(features) != 1 {
		t.Errorf("features = %#v, want one", collection["features"])
	}
}

func TestGridCoordinationOutageUpdateSendsTheOutage(t *testing.T) {
	request, err := runCodingCommand(t, "grid-coordination", "outage-update", codingTestGUID, gridCoordinationTestItemGUID,
		"--line-guid", timelineTestEventGUID, "--date", "2026-12-15", "--start", "08:00", "--end", "16:00", "--note", "Einangrarar")
	if err != nil {
		t.Fatalf("outage-update: %v", err)
	}
	wantPath := "/api/gridcoordination/spaces/" + codingTestGUID + "/outages/" + gridCoordinationTestItemGUID
	if request.method != http.MethodPut || request.path != wantPath {
		t.Fatalf("request = %s %s, want PUT %s", request.method, request.path, wantPath)
	}
	want := map[string]any{"lineGuid": timelineTestEventGUID, "date": "2026-12-15", "start": "08:00", "end": "16:00", "note": "Einangrarar"}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	for _, leaked := range []string{"spaceGuid", "outageGuid"} {
		if _, sent := request.body[leaked]; sent {
			t.Errorf("%s leaked into the body: %#v", leaked, request.body)
		}
	}
}

func TestGridCoordinationJobAddSendsTheJob(t *testing.T) {
	request, err := runCodingCommand(t, "grid-coordination", "job-add", codingTestGUID, "--title", "Skipta um legu",
		"--date", "2026-12-15", "--start", "09:00", "--end", "12:00", "--code-guid", timelineTestEventGUID,
		"--plant-short-code", "FOL", "--workorder-guid", gridCoordinationTestItemGUID)
	if err != nil {
		t.Fatalf("job-add: %v", err)
	}
	want := map[string]any{
		"title": "Skipta um legu", "date": "2026-12-15", "start": "09:00", "end": "12:00",
		"codeGuid": timelineTestEventGUID, "plantShortCode": "FOL", "workorderGuid": gridCoordinationTestItemGUID,
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	if _, sent := request.body["codeText"]; sent {
		t.Errorf("codeText = %#v, want it omitted", request.body["codeText"])
	}
}

func TestGridCoordinationRequestSendAndDecide(t *testing.T) {
	sent, err := runCodingCommand(t, "grid-coordination", "request-send", codingTestGUID, "--kind", "moveJob",
		"--job-guid", gridCoordinationTestItemGUID, "--proposed-date", "2026-12-16", "--reason", "Línan úti")
	if err != nil {
		t.Fatalf("request-send: %v", err)
	}
	want := map[string]any{"kind": "moveJob", "jobGuid": gridCoordinationTestItemGUID, "proposedDate": "2026-12-16", "reason": "Línan úti"}
	for key, value := range want {
		if sent.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, sent.body[key], value)
		}
	}
	for _, action := range []string{"accept", "decline"} {
		decided, err := runCodingCommand(t, "grid-coordination", "request-"+action, gridCoordinationTestItemGUID)
		if err != nil {
			t.Fatalf("request-%s: %v", action, err)
		}
		wantPath := "/api/gridcoordination/requests/" + gridCoordinationTestItemGUID + "/" + action
		if decided.method != http.MethodPost || decided.path != wantPath {
			t.Errorf("request-%s = %s %s, want POST %s", action, decided.method, decided.path, wantPath)
		}
		if len(decided.body) != 0 {
			t.Errorf("request-%s body = %#v, want empty", action, decided.body)
		}
	}
}

func TestGridCoordinationLogSendsPaging(t *testing.T) {
	request, err := runCodingCommand(t, "grid-coordination", "log", codingTestGUID, "--before", "2026-12-14T10:00:00Z", "--take", "200")
	if err != nil {
		t.Fatalf("log: %v", err)
	}
	if request.query.Get("before") != "2026-12-14T10:00:00Z" || request.query.Get("take") != "200" {
		t.Errorf("query = %v", request.query)
	}
}

func TestGridCoordinationRejectsInvalidInputBeforeSending(t *testing.T) {
	cases := [][]string{
		{"space-create", "--name", "Suðurland"},
		{"space-create", "--name", "Suðurland", "--role", "owner"},
		{"space-get", "not-a-guid"},
		{"invite", codingTestGUID, "--tenant-guid", "nope", "--role", "tso"},
		{"lines-import", codingTestGUID},
		{"outage-add", codingTestGUID, "--line-guid", timelineTestEventGUID, "--date", "2026-12-15", "--start", "08:00"},
		{"outage-cancel", codingTestGUID, "not-a-guid"},
		{"job-add", codingTestGUID, "--date", "2026-12-15", "--start", "09:00", "--end", "12:00"},
		{"job-add", codingTestGUID, "--title", "T", "--date", "2026-12-15", "--start", "09:00", "--end", "12:00", "--workorder-guid", "nope"},
		{"request-send", codingTestGUID, "--kind", "moveSite"},
		{"request-accept", "not-a-guid"},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "grid-coordination", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}
