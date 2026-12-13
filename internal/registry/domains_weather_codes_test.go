package registry

import (
	"net/http"
	"testing"
)

const weatherCodesTestEventGUID = "77777777-7777-4777-8777-777777777777"

func TestWeatherCodeActionsMirrorTheBackendRoutes(t *testing.T) {
	code := map[string]any{"codeGuid": codingTestGUID}
	codeURL := "/api/weather/codes/" + codingTestGUID
	tests := []struct {
		action, tool, method, path string
		args                       map[string]any
	}{
		{"codes", "UteamupWeatherCodes", "GET", "/api/weather/codes", nil},
		{"code-window", "UteamupWeatherCodeWindow", "GET", codeURL + "/window", code},
		{"code-seismic", "UteamupWeatherCodeSeismic", "GET", codeURL + "/seismic", code},
		{"code-geo", "UteamupWeatherCodeGeoGet", "GET", codeURL + "/geo", code},
		{"code-geo-set", "UteamupWeatherCodeGeoSet", "PUT", codeURL + "/geo", code},
		{"code-geo-clear", "UteamupWeatherCodeGeoClear", "DELETE", codeURL + "/geo", code},
	}
	if len(weatherCodeActions()) != len(tests) {
		t.Errorf("weatherCodeActions has %d actions, test covers %d", len(weatherCodeActions()), len(tests))
	}
	domain := findDomain("weather")
	if domain == nil {
		t.Fatal("weather domain is not registered")
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on weather", test.action)
			}
			if action.ToolName != test.tool || action.HTTPMethod != test.method || action.MCPOnly {
				t.Errorf("%s = tool %q method %q MCPOnly %v, want REST %s %q",
					test.action, action.ToolName, action.HTTPMethod, action.MCPOnly, test.method, test.tool)
			}
			args := test.args
			if args == nil {
				args = map[string]any{}
			}
			if path, _ := buildRESTPath(domain, *action, args); path != test.path {
				t.Errorf("path = %q, want %q", path, test.path)
			}
			for _, flag := range action.Flags {
				if flag.Type == "float" && flag.Default != nil {
					t.Errorf("--%s must have no default: a 0 would silently set a coordinate or limit", flag.Name)
				}
			}
		})
	}
}

func TestWeatherCodeWindowAndSeismicSendTheirQuery(t *testing.T) {
	window, err := runCodingCommand(t, "weather", "code-window", codingTestGUID,
		"--from", "2027-01-10T08:00:00Z", "--to", "2027-01-10T16:00:00Z")
	if err != nil {
		t.Fatalf("code-window: %v", err)
	}
	if window.method != http.MethodGet || window.query.Get("from") != "2027-01-10T08:00:00Z" ||
		window.query.Get("to") != "2027-01-10T16:00:00Z" {
		t.Errorf("code-window = %s %s ?%v", window.method, window.path, window.query)
	}
	if window.query.Has("codeGuid") {
		t.Errorf("codeGuid leaked into the query: %v", window.query)
	}

	defaultWindow, err := runCodingCommand(t, "weather", "code-window", codingTestGUID)
	if err != nil {
		t.Fatalf("code-window without a range: %v", err)
	}
	if len(defaultWindow.query) != 0 {
		t.Errorf("code-window without a range sent %v; the server picks the next 24 hours", defaultWindow.query)
	}

	seismic, err := runCodingCommand(t, "weather", "code-seismic", codingTestGUID, "--days", "14")
	if err != nil {
		t.Fatalf("code-seismic: %v", err)
	}
	if seismic.query.Get("days") != "14" || seismic.query.Get("radiusKm") != "50" {
		t.Errorf("code-seismic query = %v, want days 14 and the default radiusKm 50", seismic.query)
	}
}

func TestWeatherCodeGeoSetSendsThePointLimitsAndCorridor(t *testing.T) {
	path := writeUploadFixture(t, "corridor.geojson",
		`{"type":"LineString","coordinates":[[-21.3,64.1],[-21.0,64.0]]}`)
	request, err := runCodingCommand(t, "weather", "code-geo-set", codingTestGUID,
		"--latitude", "64.15", "--longitude", "-21.94", "--corridor-file", path,
		"--max-wind-ms", "18", "--max-gust-ms", "25.5", "--icing-sensitive")
	if err != nil {
		t.Fatalf("code-geo-set: %v", err)
	}
	if request.method != http.MethodPut || request.path != "/api/weather/codes/"+codingTestGUID+"/geo" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	want := map[string]any{"latitude": 64.15, "longitude": -21.94, "maxWindMs": float64(18), "maxGustMs": 25.5, "icingSensitive": true}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	corridor, ok := request.body["corridor"].(map[string]any)
	if !ok || corridor["type"] != "LineString" {
		t.Errorf("corridor = %#v, want the parsed GeoJSON", request.body["corridor"])
	}
	if _, leaked := request.body["codeGuid"]; leaked {
		t.Errorf("codeGuid leaked into the body: %#v", request.body)
	}
}

func TestWeatherCodeGeoSetOmitsUnsetCoordinates(t *testing.T) {
	request, err := runCodingCommand(t, "weather", "code-geo-set", codingTestGUID, "--location-guid", weatherCodesTestEventGUID)
	if err != nil {
		t.Fatalf("code-geo-set: %v", err)
	}
	if request.body["locationGuid"] != weatherCodesTestEventGUID {
		t.Errorf("locationGuid = %#v", request.body["locationGuid"])
	}
	for _, key := range []string{"latitude", "longitude", "maxWindMs", "maxGustMs"} {
		if _, sent := request.body[key]; sent {
			t.Errorf("%s sent without its flag: %#v", key, request.body)
		}
	}
}

func TestWeatherCodeGeoClearDeletesWithoutABody(t *testing.T) {
	request, err := runCodingCommand(t, "weather", "code-geo-clear", codingTestGUID)
	if err != nil {
		t.Fatalf("code-geo-clear: %v", err)
	}
	if request.method != http.MethodDelete || request.path != "/api/weather/codes/"+codingTestGUID+"/geo" {
		t.Fatalf("request = %s %s", request.method, request.path)
	}
	if len(request.body) != 0 || len(request.query) != 0 {
		t.Errorf("code-geo-clear sent body %#v query %v", request.body, request.query)
	}
}

func TestIncidentTimelineWeatherSnapshotPostsToTheEvent(t *testing.T) {
	domain := findDomain("incident-timeline")
	action := findAction(domain, "weather-snapshot")
	if action == nil {
		t.Fatal("expected weather-snapshot action on incident-timeline")
	}
	if action.ToolName != "UteamupIncidentTimelineWeatherSnapshot" {
		t.Errorf("ToolName = %q", action.ToolName)
	}
	request, err := runCodingCommand(t, "incident-timeline", "weather-snapshot", codingTestGUID, weatherCodesTestEventGUID)
	if err != nil {
		t.Fatalf("weather-snapshot: %v", err)
	}
	want := "/api/rootcauseanalysis/" + codingTestGUID + "/timeline/events/" + weatherCodesTestEventGUID + "/weather-snapshot"
	if request.method != http.MethodPost || request.path != want {
		t.Fatalf("request = %s %s, want POST %s", request.method, request.path, want)
	}
	for _, key := range []string{"rcaGuid", "guid", "eventGuid"} {
		if _, leaked := request.body[key]; leaked {
			t.Errorf("%s leaked into the body: %#v", key, request.body)
		}
	}
}

func TestWeatherCodeAndSnapshotRejectInvalidInputBeforeSending(t *testing.T) {
	cases := []struct {
		domain string
		args   []string
	}{
		{"weather", []string{"code-window", "not-a-guid"}},
		{"weather", []string{"code-window", "00000000-0000-0000-0000-000000000000"}},
		{"weather", []string{"code-seismic", codingTestGUID, "--days", "many"}},
		{"weather", []string{"code-geo", "nope"}},
		{"weather", []string{"code-geo-set", codingTestGUID, "--latitude", "north"}},
		{"weather", []string{"code-geo-set", codingTestGUID, "--location-guid", "nope"}},
		{"weather", []string{"code-geo-clear"}},
		{"incident-timeline", []string{"weather-snapshot", codingTestGUID}},
		{"incident-timeline", []string{"weather-snapshot", codingTestGUID, "not-a-guid"}},
	}
	for _, test := range cases {
		request, err := runCodingCommand(t, test.domain, test.args...)
		if err == nil {
			t.Fatalf("%s %v: expected a validation error", test.domain, test.args)
		}
		if request != nil {
			t.Fatalf("%s %v: sent %s %s", test.domain, test.args, request.method, request.path)
		}
	}
}
