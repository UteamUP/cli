package registry

import (
	"net/http"
	"testing"
)

func TestBoreholeProfileActionsMirrorTheBackendRoutes(t *testing.T) {
	profile := map[string]any{"profileGuid": codingTestGUID}
	tests := []struct {
		action, tool, method, path string
		args                       map[string]any
	}{
		{"list", "UteamupBoreholeProfileList", "GET", "/api/boreholes/profiles", nil},
		{"get", "UteamupBoreholeProfileGet", "GET", "/api/boreholes/profiles/" + codingTestGUID, profile},
		{"create", "UteamupBoreholeProfileCreate", "POST", "/api/boreholes/profiles", nil},
		{"update", "UteamupBoreholeProfileUpdate", "PUT", "/api/boreholes/profiles/" + codingTestGUID, profile},
		{"archive", "UteamupBoreholeProfileArchive", "POST", "/api/boreholes/profiles/" + codingTestGUID + "/archive", profile},
		{"restore", "UteamupBoreholeProfileRestore", "POST", "/api/boreholes/profiles/" + codingTestGUID + "/restore", profile},
		{"intervals-set", "UteamupBoreholeProfileIntervalsSet", "PUT", "/api/boreholes/profiles/" + codingTestGUID + "/intervals", profile},
		{"sync-uos", "UteamupBoreholeProfileSyncUos", "POST", "/api/boreholes/profiles/" + codingTestGUID + "/sync-uos", profile},
		{"import-summary", "UteamupBoreholeProfileImport", "POST", "/api/boreholes/profiles/import", nil},
		{"import-intervals", "UteamupBoreholeProfileImport", "POST", "/api/boreholes/profiles/import", nil},
	}
	domain := findDomain("borehole-profile")
	if domain == nil {
		t.Fatal("expected borehole-profile domain to be registered")
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on borehole-profile", test.action)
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

func TestBoreholeProfileListSendsIncludeArchived(t *testing.T) {
	request, err := runCodingCommand(t, "borehole-profile", "list", "--include-archived")
	if err != nil {
		t.Fatalf("borehole-profile list: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/boreholes/profiles" {
		t.Fatalf("request = %s %s, want GET /api/boreholes/profiles", request.method, request.path)
	}
	if got := request.query.Get("includeArchived"); got != "true" {
		t.Errorf("includeArchived = %q, want true", got)
	}
}

func TestBoreholeProfileListSendsTheCodeFilter(t *testing.T) {
	request, err := runCodingCommand(t, "borehole-profile", "list", "--code-guid", codingTestGUID)
	if err != nil {
		t.Fatalf("borehole-profile list --code-guid: %v", err)
	}
	if got := request.query.Get("codeGuid"); got != codingTestGUID {
		t.Errorf("codeGuid = %q, want %q", got, codingTestGUID)
	}
	if _, err := runCodingCommand(t, "borehole-profile", "list", "--code-guid", "not-a-guid"); err == nil {
		t.Error("a code GUID that is not a GUID must be refused before the request is sent")
	}
}

func TestBoreholeProfileCreateSendsTheProfile(t *testing.T) {
	request, err := runCodingCommand(t, "borehole-profile", "create", "--name", "HE-21", "--status", "shutIn",
		"--borehole-uid", "4021", "--code-guid", codingTestGUID, "--orifice-mm", "175.5",
		"--total-depth-md", "2215", "--max-temperature-c", "301.4", "--drilling-ended", "2008-05-14")
	if err != nil {
		t.Fatalf("borehole-profile create: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/boreholes/profiles" {
		t.Fatalf("request = %s %s, want POST /api/boreholes/profiles", request.method, request.path)
	}
	want := map[string]any{
		"name": "HE-21", "status": "shutIn", "boreholeUid": float64(4021), "codeGuid": codingTestGUID,
		"orificeMm": 175.5, "totalDepthMd": float64(2215), "maxTemperatureC": 301.4, "drillingEnded": "2008-05-14",
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	if _, sent := request.body["statusNote"]; sent {
		t.Errorf("statusNote = %#v, want it omitted", request.body["statusNote"])
	}
}

func TestBoreholeProfileCreateRejectsInvalidInputBeforeSending(t *testing.T) {
	cases := [][]string{
		{"create", "--status", "producing"},
		{"create", "--name", "HE-21"},
		{"create", "--name", "HE-21", "--status", "drilling"},
		{"create", "--name", "HE-21", "--status", "producing", "--code-guid", "nope"},
		{"create", "--name", "HE-21", "--status", "producing", "--orifice-mm", "1e3"},
		{"update", "not-a-guid", "--name", "HE-21", "--status", "producing"},
		{"sync-uos", "not-a-guid"},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "borehole-profile", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}

func TestBoreholeProfileIntervalsSetSendsTheIntervalsFromJson(t *testing.T) {
	intervalsPath := writeUploadFixture(t, "intervals.json",
		`[{"kind":"casing","fromMd":0,"toMd":350,"diameterInch":13.375},{"kind":"openHole","fromMd":800,"toMd":2215}]`)
	request, err := runCodingCommand(t, "borehole-profile", "intervals-set", codingTestGUID, "--intervals-file", intervalsPath)
	if err != nil {
		t.Fatalf("intervals-set: %v", err)
	}
	wantPath := "/api/boreholes/profiles/" + codingTestGUID + "/intervals"
	if request.method != http.MethodPut || request.path != wantPath {
		t.Fatalf("request = %s %s, want PUT %s", request.method, request.path, wantPath)
	}
	intervals, ok := request.body["intervals"].([]any)
	if !ok || len(intervals) != 2 {
		t.Fatalf("intervals = %#v, want two intervals", request.body["intervals"])
	}
	first, _ := intervals[0].(map[string]any)
	if first["kind"] != "casing" || first["toMd"] != float64(350) || first["diameterInch"] != 13.375 {
		t.Errorf("first interval = %#v", first)
	}
	if _, leaked := request.body["profileGuid"]; leaked {
		t.Errorf("profileGuid leaked into the body: %#v", request.body)
	}
}

func TestBoreholeProfileIntervalsSetRequiresTheFile(t *testing.T) {
	request, err := runCodingCommand(t, "borehole-profile", "intervals-set", codingTestGUID)
	if err == nil {
		t.Fatal("expected a missing --intervals-file error")
	}
	if request != nil {
		t.Fatalf("sent %s %s without intervals", request.method, request.path)
	}
}

func TestBoreholeProfileSyncUosPostsWithoutABody(t *testing.T) {
	request, err := runCodingCommand(t, "borehole-profile", "sync-uos", codingTestGUID)
	if err != nil {
		t.Fatalf("sync-uos: %v", err)
	}
	wantPath := "/api/boreholes/profiles/" + codingTestGUID + "/sync-uos"
	if request.method != http.MethodPost || request.path != wantPath {
		t.Fatalf("request = %s %s, want POST %s", request.method, request.path, wantPath)
	}
	if len(request.body) != 0 {
		t.Errorf("body = %#v, want empty", request.body)
	}
}

func TestBoreholeProfileImportsSendTheNamedCsvPart(t *testing.T) {
	tests := []struct{ action, field, content string }{
		{"import-summary", "summary", "WELL ID,Status,Orifice_mm\nHE-21,Producing,175"},
		{"import-intervals", "intervals", "WELL ID,from,to,casing,diameter_in\nHE-21,0,350,casing,13.375"},
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			csvPath := writeUploadFixture(t, "wells.csv", test.content)
			request, err := runUploadCommand(t, "borehole-profile", test.action, "--file", csvPath)
			if err != nil {
				t.Fatalf("%s: %v", test.action, err)
			}
			if request.method != http.MethodPost || request.path != "/api/boreholes/profiles/import" {
				t.Fatalf("request = %s %s, want POST /api/boreholes/profiles/import", request.method, request.path)
			}
			if request.fileField != test.field || request.fileContent != test.content {
				t.Errorf("file part = %q %q, want %q", request.fileField, request.fileContent, test.field)
			}
		})
	}
}
