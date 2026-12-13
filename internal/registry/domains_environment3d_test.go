package registry

import (
	"net/http"
	"testing"
)

const environment3DSecondGUID = "22222222-2222-4222-8222-222222222222"

func TestEnvironment3DActionsMirrorTheBackendRoutes(t *testing.T) {
	scene := map[string]any{"sceneGuid": codingTestGUID}
	layer := map[string]any{"sceneGuid": codingTestGUID, "layerGuid": environment3DSecondGUID}
	binding := map[string]any{"sceneGuid": codingTestGUID, "bindingGuid": environment3DSecondGUID}
	snapshot := map[string]any{"sceneGuid": codingTestGUID, "snapshotGuid": environment3DSecondGUID}
	base := "/api/environment3d/scenes/" + codingTestGUID
	tests := []struct {
		action, tool, method, path string
		args                       map[string]any
	}{
		{"availability", "UteamupEnvironment3DAvailability", "GET", "/api/environment3d/availability", nil},
		{"scenes-list", "UteamupEnvironment3DSceneList", "GET", "/api/environment3d/scenes", nil},
		{"scenes-get", "UteamupEnvironment3DSceneGet", "GET", base, scene},
		{"scenes-by-code", "uteamup_environment3d_scene_list_by_code", "GET", "/api/environment3d/scenes/bycode/" + environment3DSecondGUID,
			map[string]any{"codeGuid": environment3DSecondGUID}},
		{"scenes-create", "UteamupEnvironment3DSceneCreate", "POST", "/api/environment3d/scenes", nil},
		{"scenes-update", "UteamupEnvironment3DSceneUpdate", "PUT", base, scene},
		{"scenes-archive", "UteamupEnvironment3DSceneArchive", "POST", base + "/archive", scene},
		{"scenes-restore", "UteamupEnvironment3DSceneRestore", "POST", base + "/restore", scene},
		{"layers-get", "UteamupEnvironment3DLayerGet", "GET", base + "/layers/" + environment3DSecondGUID, layer},
		{"layers-add", "UteamupEnvironment3DLayerAdd", "POST", base + "/layers", scene},
		{"layers-update", "UteamupEnvironment3DLayerUpdate", "PUT", base + "/layers/" + environment3DSecondGUID, layer},
		{"layers-remove", "UteamupEnvironment3DLayerRemove", "DELETE", base + "/layers/" + environment3DSecondGUID, layer},
		{"layers-import", "UteamupEnvironment3DLayerImport", "POST", base + "/layers/import", scene},
		{"wells-set", "UteamupEnvironment3DWellsSet", "PUT", base + "/wells", scene},
		{"trajectories", "UteamupEnvironment3DTrajectories", "GET", base + "/trajectories", scene},
		{"bindings-list", "UteamupEnvironment3DBindingList", "GET", base + "/bindings", scene},
		{"bindings-add", "UteamupEnvironment3DBindingAdd", "POST", base + "/bindings", scene},
		{"bindings-update", "UteamupEnvironment3DBindingUpdate", "PUT", base + "/bindings/" + environment3DSecondGUID, binding},
		{"bindings-remove", "UteamupEnvironment3DBindingRemove", "DELETE", base + "/bindings/" + environment3DSecondGUID, binding},
		{"generate", "UteamupEnvironment3DSnapshotGenerate", "POST", base + "/generate", scene},
		{"snapshots-list", "UteamupEnvironment3DSnapshotList", "GET", base + "/snapshots", scene},
		{"snapshots-get", "UteamupEnvironment3DSnapshotGet", "GET", base + "/snapshots/" + environment3DSecondGUID, snapshot},
		{"snapshots-create", "UteamupEnvironment3DSnapshotCreate", "POST", base + "/snapshots", scene},
		{"compare", "UteamupEnvironment3DSnapshotCompare", "GET", base + "/compare", scene},
		{"collars-import", "UteamupEnvironment3DCollarImport", "POST", "/api/environment3d/boreholes/collars/import", nil},
		{"paths-import", "UteamupEnvironment3DCollarImport", "POST", "/api/environment3d/boreholes/collars/import", nil},
	}
	domain := findDomain("environment3d")
	if domain == nil {
		t.Fatal("expected environment3d domain to be registered")
	}
	if len(domain.Actions) != len(tests) {
		t.Errorf("environment3d has %d actions, want %d", len(domain.Actions), len(tests))
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on environment3d", test.action)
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

func TestEnvironment3DScenesListSendsIncludeArchived(t *testing.T) {
	request, err := runCodingCommand(t, "environment3d", "scenes-list", "--include-archived")
	if err != nil {
		t.Fatalf("scenes-list: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/environment3d/scenes" {
		t.Fatalf("request = %s %s, want GET /api/environment3d/scenes", request.method, request.path)
	}
	if got := request.query.Get("includeArchived"); got != "true" {
		t.Errorf("includeArchived = %q, want true", got)
	}
}

func TestEnvironment3DScenesByCodePutsTheCodeInTheRoute(t *testing.T) {
	request, err := runCodingCommand(t, "environment3d", "scenes-by-code", "--code-guid", environment3DSecondGUID)
	if err != nil {
		t.Fatalf("scenes-by-code: %v", err)
	}
	wantPath := "/api/environment3d/scenes/bycode/" + environment3DSecondGUID
	if request.method != http.MethodGet || request.path != wantPath {
		t.Fatalf("request = %s %s, want GET %s", request.method, request.path, wantPath)
	}
	if len(request.query) != 0 {
		t.Errorf("query = %v, want the code only in the route", request.query)
	}
}

func TestEnvironment3DScenesCreateSendsTheScene(t *testing.T) {
	request, err := runCodingCommand(t, "environment3d", "scenes-create", "--name", "Hellisheiði", "--template-key", "geothermal",
		"--coordinate-reference", "EPSG:3057", "--origin-x", "388000.5", "--origin-y", "393000", "--origin-z", "250",
		"--digital-twin-guid", environment3DSecondGUID)
	if err != nil {
		t.Fatalf("scenes-create: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/environment3d/scenes" {
		t.Fatalf("request = %s %s, want POST /api/environment3d/scenes", request.method, request.path)
	}
	want := map[string]any{
		"name": "Hellisheiði", "templateKey": "geothermal", "coordinateReference": "EPSG:3057",
		"originX": 388000.5, "originY": float64(393000), "originZ": float64(250), "digitalTwinGuid": environment3DSecondGUID,
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	if _, sent := request.body["codeGuid"]; sent {
		t.Errorf("codeGuid = %#v, want it omitted", request.body["codeGuid"])
	}
}

func TestEnvironment3DLayersUpdateSendsGeometryAsAJsonString(t *testing.T) {
	geometry := `{"type":"points","points":[[388100,393050,-1200,2.1]]}`
	request, err := runCodingCommand(t, "environment3d", "layers-update", codingTestGUID, environment3DSecondGUID,
		"--kind", "seismicity", "--name", "Microseismicity 2026", "--is-confidential", "--display-order", "5",
		"--uncertainty-m", "25", "--color-hex", "#FF8800", "--geometry-json", geometry)
	if err != nil {
		t.Fatalf("layers-update: %v", err)
	}
	wantPath := "/api/environment3d/scenes/" + codingTestGUID + "/layers/" + environment3DSecondGUID
	if request.method != http.MethodPut || request.path != wantPath {
		t.Fatalf("request = %s %s, want PUT %s", request.method, request.path, wantPath)
	}
	want := map[string]any{
		"kind": "seismicity", "name": "Microseismicity 2026", "isConfidential": true, "displayOrder": float64(5),
		"uncertaintyM": float64(25), "colorHex": "#FF8800", "geometryJson": geometry,
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	for _, leaked := range []string{"sceneGuid", "layerGuid"} {
		if _, sent := request.body[leaked]; sent {
			t.Errorf("%s leaked into the body: %#v", leaked, request.body)
		}
	}
}

func TestEnvironment3DLayersRemoveDeletesWithoutABody(t *testing.T) {
	request, err := runCodingCommand(t, "environment3d", "layers-remove", codingTestGUID, environment3DSecondGUID)
	if err != nil {
		t.Fatalf("layers-remove: %v", err)
	}
	wantPath := "/api/environment3d/scenes/" + codingTestGUID + "/layers/" + environment3DSecondGUID
	if request.method != http.MethodDelete || request.path != wantPath {
		t.Fatalf("request = %s %s, want DELETE %s", request.method, request.path, wantPath)
	}
	if len(request.body) != 0 || len(request.query) != 0 {
		t.Errorf("body = %#v query = %v, want both empty", request.body, request.query)
	}
}

func TestEnvironment3DLayersImportSendsTheFileAndOptionsAsFormFields(t *testing.T) {
	grid := "ncols 2\nnrows 2\nxllcorner 388000\nyllcorner 393000\ncellsize 25\n250 251\n249 250"
	gridPath := writeUploadFixture(t, "terrain.asc", grid)
	request, err := runUploadCommand(t, "environment3d", "layers-import", codingTestGUID, "--file", gridPath,
		"--kind", "terrain", "--name", "Terrain", "--is-confidential", "--color-hex", "#336699", "--uncertainty-m", "2.5")
	if err != nil {
		t.Fatalf("layers-import: %v", err)
	}
	wantPath := "/api/environment3d/scenes/" + codingTestGUID + "/layers/import"
	if request.method != http.MethodPost || request.path != wantPath {
		t.Fatalf("request = %s %s, want POST %s", request.method, request.path, wantPath)
	}
	if len(request.query) != 0 {
		t.Errorf("options leaked to the query string: %v", request.query)
	}
	if request.fileField != "file" || request.fileName != "terrain.asc" || request.fileContent != grid {
		t.Errorf("file part = %q %q, want file terrain.asc", request.fileField, request.fileName)
	}
	want := map[string]string{"Kind": "terrain", "Name": "Terrain", "IsConfidential": "true", "ColorHex": "#336699", "UncertaintyM": "2.5"}
	for key, value := range want {
		if got := request.fields.Get(key); got != value {
			t.Errorf("field %s = %q, want %q", key, got, value)
		}
	}
}

func TestEnvironment3DCollarImportsSendTheNamedCsvPart(t *testing.T) {
	tests := []struct{ action, field, content string }{
		{"collars-import", "collar", "WELL ID,X,Y,Z,Max Depth\nHE-21,388100,393050,260,2215"},
		{"paths-import", "path", "WELL ID,MD,Inclination,Az\nHE-21,0,0,0\nHE-21,800,32.5,145"},
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			csvPath := writeUploadFixture(t, "wells.csv", test.content)
			request, err := runUploadCommand(t, "environment3d", test.action, "--file", csvPath, "--coordinate-reference", "EPSG:3057")
			if err != nil {
				t.Fatalf("%s: %v", test.action, err)
			}
			if request.method != http.MethodPost || request.path != "/api/environment3d/boreholes/collars/import" {
				t.Fatalf("request = %s %s, want POST /api/environment3d/boreholes/collars/import", request.method, request.path)
			}
			if request.fileField != test.field || request.fileContent != test.content {
				t.Errorf("file part = %q %q, want %q", request.fileField, request.fileContent, test.field)
			}
			if got := request.fields.Get("CoordinateReference"); got != "EPSG:3057" {
				t.Errorf("CoordinateReference = %q, want EPSG:3057", got)
			}
		})
	}
}

func TestEnvironment3DWellsSetSendsTheGuidsOrAnEmptySet(t *testing.T) {
	request, err := runCodingCommand(t, "environment3d", "wells-set", codingTestGUID,
		"--borehole-profile-guids", codingTestGUID+","+environment3DSecondGUID)
	if err != nil {
		t.Fatalf("wells-set: %v", err)
	}
	wantPath := "/api/environment3d/scenes/" + codingTestGUID + "/wells"
	if request.method != http.MethodPut || request.path != wantPath {
		t.Fatalf("request = %s %s, want PUT %s", request.method, request.path, wantPath)
	}
	guids, ok := request.body["boreholeProfileGuids"].([]any)
	if !ok || len(guids) != 2 || guids[1] != environment3DSecondGUID {
		t.Errorf("boreholeProfileGuids = %#v, want both GUIDs", request.body["boreholeProfileGuids"])
	}

	cleared, err := runCodingCommand(t, "environment3d", "wells-set", codingTestGUID)
	if err != nil {
		t.Fatalf("wells-set without guids: %v", err)
	}
	if guids, ok := cleared.body["boreholeProfileGuids"].([]any); !ok || len(guids) != 0 {
		t.Errorf("boreholeProfileGuids = %#v, want an empty set", cleared.body["boreholeProfileGuids"])
	}
}

func TestEnvironment3DBindingsAddSendsTheBinding(t *testing.T) {
	request, err := runCodingCommand(t, "environment3d", "bindings-add", codingTestGUID,
		"--metric", "wellheadPressure", "--anchor-guid", environment3DSecondGUID, "--borehole-profile-guid", codingTestGUID)
	if err != nil {
		t.Fatalf("bindings-add: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/environment3d/scenes/"+codingTestGUID+"/bindings" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	want := map[string]any{"metric": "wellheadPressure", "anchorGuid": environment3DSecondGUID, "boreholeProfileGuid": codingTestGUID}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
}

func TestEnvironment3DSnapshotsCreateSendsTheWellsFromJson(t *testing.T) {
	wellsPath := writeUploadFixture(t, "wells.json",
		`[{"boreholeProfileGuid":"`+codingTestGUID+`","boilingDepthMd":850,"maxTemperatureC":301.4,"wellheadPressureBar":18.2}]`)
	request, err := runCodingCommand(t, "environment3d", "snapshots-create", codingTestGUID, "--label", "Before stimulation",
		"--taken-at", "2026-11-01T12:00:00Z", "--source", "import", "--wells-file", wellsPath)
	if err != nil {
		t.Fatalf("snapshots-create: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/environment3d/scenes/"+codingTestGUID+"/snapshots" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if request.body["label"] != "Before stimulation" || request.body["source"] != "import" || request.body["takenAt"] != "2026-11-01T12:00:00Z" {
		t.Errorf("body = %#v", request.body)
	}
	wells, ok := request.body["wells"].([]any)
	if !ok || len(wells) != 1 {
		t.Fatalf("wells = %#v, want one well", request.body["wells"])
	}
	well, _ := wells[0].(map[string]any)
	if well["boreholeProfileGuid"] != codingTestGUID || well["maxTemperatureC"] != 301.4 {
		t.Errorf("well = %#v", well)
	}
}

func TestEnvironment3DGenerateSendsTheOptionalLabels(t *testing.T) {
	request, err := runCodingCommand(t, "environment3d", "generate", codingTestGUID, "--event-label", "After flow test")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/environment3d/scenes/"+codingTestGUID+"/generate" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if request.body["eventLabel"] != "After flow test" {
		t.Errorf("eventLabel = %#v", request.body["eventLabel"])
	}
	if _, sent := request.body["label"]; sent {
		t.Errorf("label = %#v, want it omitted", request.body["label"])
	}
}

func TestEnvironment3DCompareSendsBothSnapshotsOnTheQuery(t *testing.T) {
	request, err := runCodingCommand(t, "environment3d", "compare", codingTestGUID, "--a", codingTestGUID, "--b", environment3DSecondGUID)
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/environment3d/scenes/"+codingTestGUID+"/compare" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if request.query.Get("a") != codingTestGUID || request.query.Get("b") != environment3DSecondGUID {
		t.Errorf("query = %v, want a and b", request.query)
	}
}

func TestEnvironment3DRejectsInvalidInputBeforeSending(t *testing.T) {
	cases := [][]string{
		{"scenes-create", "--template-key", "geothermal"},
		{"scenes-create", "--name", "Field"},
		{"scenes-create", "--name", "Field", "--template-key", "mine"},
		{"scenes-create", "--name", "Field", "--template-key", "plant", "--origin-x", "1,5"},
		{"scenes-create", "--name", "Field", "--template-key", "plant", "--code-guid", "nope"},
		{"scenes-get", "not-a-guid"},
		{"scenes-by-code"},
		{"scenes-by-code", "--code-guid", "not-a-guid"},
		{"scenes-by-code", "--code-guid", "00000000-0000-0000-0000-000000000000"},
		{"layers-add", codingTestGUID, "--kind", "volcano", "--name", "x"},
		{"layers-add", codingTestGUID, "--name", "x"},
		{"layers-update", codingTestGUID, "not-a-guid", "--kind", "terrain", "--name", "x"},
		{"bindings-add", codingTestGUID, "--metric", "steam", "--anchor-guid", codingTestGUID},
		{"bindings-add", codingTestGUID, "--metric", "flowRate"},
		{"snapshots-create", codingTestGUID},
		{"snapshots-create", codingTestGUID, "--label", "x", "--source", "generated"},
		{"compare", codingTestGUID, "--a", codingTestGUID},
		{"compare", codingTestGUID, "--a", codingTestGUID, "--b", "nope"},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "environment3d", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}

func TestEnvironment3DImportsRequireTheFile(t *testing.T) {
	cases := [][]string{
		{"layers-import", codingTestGUID, "--name", "Terrain"},
		{"collars-import", "--coordinate-reference", "EPSG:3057"},
		{"paths-import"},
	}
	for _, args := range cases {
		request, err := runUploadCommand(t, "environment3d", args...)
		if err == nil {
			t.Fatalf("%v: expected a missing --file error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}
