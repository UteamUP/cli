package registry

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	stopAssetGUID  = "7ef9a020-a404-4e2c-a0e6-4e8187b906a7"
	stopFirstGUID  = "741f09da-4ec4-442e-8673-c869b9710afe"
	stopSecondGUID = "31cee12b-12be-4562-9a0c-babaa4dc6b13"
)

func TestAssetStopCommandsSendTheContract(t *testing.T) {
	optionArgs, optionQuery := []string{"options", stopFirstGUID}, url.Values{}
	for flag, param := range map[string]string{
		"own-stock-hours": "ownStockHours", "own-stock-price": "ownStockPrice",
		"other-site-hours": "otherSiteHours", "other-site-price": "otherSitePrice",
		"substitute-hours": "substituteHours", "substitute-price": "substitutePrice",
		"express-hours": "expressHours", "express-price": "expressPrice",
		"temporary-hours": "temporaryHours", "temporary-price": "temporaryPrice",
	} {
		optionArgs = append(optionArgs, "--"+flag, "12.50")
		optionQuery.Set(param, "12.50")
	}
	for name, test := range map[string]struct {
		domain, method, path string
		args                 []string
		query                url.Values
		body                 map[string]any
	}{
		"work": {"asset", "GET", "/api/workorder/stop-work/" + stopAssetGUID, []string{"stop-work", stopAssetGUID}, url.Values{}, nil},
		"work with minutes": {"asset", "GET", "/api/workorder/stop-work/" + stopAssetGUID,
			[]string{"stop-work", stopAssetGUID, "--minutes", "120"}, url.Values{"minutes": {"120"}}, nil},
		"zero minutes is sent": {"asset", "GET", "/api/workorder/stop-work/" + stopAssetGUID,
			[]string{"stop-work", stopAssetGUID, "--minutes", "0"}, url.Values{"minutes": {"0"}}, nil},
		// The whole body is compared, so acceptLongerStop can never be sent unnoticed.
		"add": {"asset", "POST", "/api/workorder/stop-work/" + stopAssetGUID + "/workorders",
			[]string{"stop-add", stopAssetGUID, "--workorder", stopFirstGUID, "--workorder", stopSecondGUID},
			url.Values{}, map[string]any{"workorderGuids": []any{stopFirstGUID, stopSecondGUID}}},
		"overview": {"asset", "GET", "/api/workorder/stops/overview", []string{"stop-overview"}, url.Values{}, nil},
		"overview period": {"asset", "GET", "/api/workorder/stops/overview",
			[]string{"stop-overview", "--from", "2026-01-01", "--to", "2026-02-01T02:00:00+02:00"},
			url.Values{"fromUtc": {"2026-01-01T00:00:00Z"}, "toUtc": {"2026-02-01T00:00:00Z"}}, nil},
		"options without figures": {"workorder", "GET", "/api/workorder/" + stopFirstGUID + "/options",
			[]string{"options", stopFirstGUID}, url.Values{}, nil},
		"options": {"workorder", "GET", "/api/workorder/" + stopFirstGUID + "/options", optionArgs, optionQuery, nil},
	} {
		t.Run(name, func(t *testing.T) {
			calls, err := runRegisteredDomainCommand(t, test.domain, test.args...)
			if err != nil || len(calls) != 1 {
				t.Fatalf("calls = %v, error = %v", calls, err)
			}
			call := calls[0]
			if call.method != test.method || call.path != test.path {
				t.Fatalf("request = %s %s", call.method, call.path)
			}
			if got := url.Values(call.query); got.Encode() != test.query.Encode() {
				t.Fatalf("query = %v, want %v", got, test.query)
			}
			if len(call.body)+len(test.body) > 0 && !reflect.DeepEqual(call.body, test.body) {
				t.Fatalf("body = %v, want %v", call.body, test.body)
			}
		})
	}
}

func TestAssetStopCommandsRejectBadInputBeforeAnyRequest(t *testing.T) {
	for _, args := range [][]string{
		{"asset", "stop-work"},
		{"asset", "stop-work", "42"},
		{"asset", "stop-work", emptyUUIDValue},
		{"asset", "stop-work", stopAssetGUID, "--minutes", "-1"},
		{"asset", "stop-work", stopAssetGUID, "--minutes", "525601"},
		{"asset", "stop-add", stopAssetGUID},
		{"asset", "stop-add", stopAssetGUID, "--workorder", ""},
		{"asset", "stop-add", stopAssetGUID, "--workorder", "42"},
		{"asset", "stop-add", stopAssetGUID, "--workorder", emptyUUIDValue},
		{"asset", "stop-add", stopAssetGUID, "--workorder", stopFirstGUID + "," + strings.ToUpper(stopFirstGUID)},
		{"asset", "stop-add", stopAssetGUID, "--workorder", strings.TrimSuffix(strings.Repeat(stopFirstGUID+",", 26), ",")},
		{"asset", "stop-add", stopAssetGUID, "--workorder", stopFirstGUID, "--accept-longer-stop"},
		{"asset", "stop-overview", "--from", "yesterday"},
		{"asset", "stop-overview", "--from", "2026-02-01", "--to", "2026-02-01"},
		{"workorder", "options", "42"},
		{"workorder", "options", stopFirstGUID, "--express-hours", "-1"},
		{"workorder", "options", stopFirstGUID, "--express-hours", "8760.1"},
		{"workorder", "options", stopFirstGUID, "--express-price", "1000000001"},
		{"workorder", "options", stopFirstGUID, "--express-price", "cheap"},
	} {
		if calls, err := runRegisteredDomainCommand(t, args[0], args[1:]...); err == nil || len(calls) != 0 {
			t.Errorf("%v: calls = %v, error = %v", args, calls, err)
		}
	}
}

func TestNoCommandRecordsTheStopPrice(t *testing.T) {
	for _, domain := range DefaultRegistry.Domains() {
		for _, action := range domain.Actions {
			if strings.Contains(action.RESTBasePath+action.RESTPath, "stop-rate") || strings.Contains(action.ToolName, "StopRate") {
				t.Errorf("%s %s reaches the stop price", domain.Name, action.Name)
			}
		}
	}
}

// runStopCommand answers one command with a fixed response and returns what was printed.
func runStopCommand(t *testing.T, format string, status int, response string, args ...string) (string, int, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	requests := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "isolated-test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	command := buildDomainCommand(findDomain(args[0]), func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logger), nil
	}, logger, &format, &ExportConfig{})
	command.SilenceErrors, command.SilenceUsage = true, true
	command.SetArgs(args[1:])
	var err error
	out := captureRegistryStdout(t, func() { err = command.Execute() })
	return out, requests, err
}

func TestAssetStopAddExplainsRefusals(t *testing.T) {
	for name, test := range map[string]struct {
		status int
		body   string
		want   []string
	}{
		"longer":      {409, `{"code":"stopLonger","minutes":45}`, []string{"nothing was added", "45 minutes longer", "A person must accept a longer stop in UteamUP"}},
		"not stopped": {409, `{"code":"notStopped"}`, []string{"nothing was added", "not recorded as stopped"}},
		"not ready":   {409, `{"code":"notReady"}`, []string{"nothing was added", "not ready"}},
		"changed":     {409, `{"code":"changed"}`, []string{"nothing was added", "changed"}},
		"unknown":     {409, `{"code":"other"}`, []string{"API error 409"}},
		"denied":      {403, `{}`, []string{"API error 403"}},
	} {
		t.Run(name, func(t *testing.T) {
			out, requests, err := runStopCommand(t, "table", test.status, test.body, "asset", "stop-add", stopAssetGUID, "--workorder", stopFirstGUID)
			if err == nil || requests != 1 || out != "" {
				t.Fatalf("requests = %d, output = %q, error = %v", requests, out, err)
			}
			for _, want := range test.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q is missing %q", err, want)
				}
			}
		})
	}
	for _, args := range [][]string{{"asset", "stop-work", stopAssetGUID}, {"asset", "stop-overview"}, {"workorder", "options", stopFirstGUID}} {
		if out, _, err := runStopCommand(t, "table", 403, `{}`, args...); err == nil || out != "" {
			t.Errorf("%v: output = %q, error = %v", args, out, err)
		}
	}
}

// stopLine returns the table line that starts with label, with runs of spaces collapsed.
func stopLine(t *testing.T, out, label string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if line = strings.Join(strings.Fields(line), " "); strings.HasPrefix(line, label) {
			return line
		}
	}
	t.Fatalf("no line starts with %q in:\n%s", label, out)
	return ""
}

func assertStopLines(t *testing.T, out string, want map[string]string) {
	t.Helper()
	for label, text := range want {
		if got := stopLine(t, out, label); got != label+" "+text {
			t.Errorf("line = %q, want %q", got, label+" "+text)
		}
	}
}

func TestStopWorkTableShowsUnknownAndNeverInventsReady(t *testing.T) {
	const response = `{"assetName":"Press","isStopped":true,"startedAtUtc":"2026-12-31T10:00:00Z","expectedEndAtUtc":null,
		"remainingMinutes":null,"plannedMinutes":30,"overrunMinutes":null,"withoutEstimate":1,"notChecked":2,
		"machines":[{"name":"Feeder","delayMinutes":5,"recordedAsStopped":false}],
		"jobs":[{"name":"A","state":"ready","ticket":"WO-1","estimatedMinutes":30,"inStop":true,"fits":true},
			{"name":"B","state":"confirmShutdown","reasons":["shutdown"]},{"name":"C","state":"missing","reasons":["part","permit"]},
			{"name":"D","state":"unchecked"},{"name":"E","state":"later"}],
		"blocked":[{"reason":"part","count":3}],
		"cost":{"perHour":150000.50,"currency":"ISK","soFar":null,"expected":null,"missing":"currency"}}`
	out, _, err := runStopCommand(t, "table", 200, response, "asset", "stop-work", stopAssetGUID)
	if err != nil {
		t.Fatal(err)
	}
	assertStopLines(t, out, map[string]string{
		"Stopped:": "yes", "Expected end:": "unknown", "Time left:": "unknown", "Planned work:": "30 min",
		"Longer than the time left by:": "unknown", "Work orders not checked:": "2",
		"Cost per hour:": "150000.50 ISK", "Cost so far:": "unknown", "Expected cost:": "unknown",
		"Why the cost is missing:": "the prices are in different currencies",
		"Feeder":                   "5 min no", "part": "3",
		"ready": "yes 30 min yes WO-1 A",
		"NOT READY: a person must confirm the shutdown": "unknown unknown unknown - B shutdown",
		"NOT READY: something is missing":               "unknown unknown unknown - C part, permit",
		"NOT CHECKED":                                   "unknown unknown unknown - D",
		"NOT READY: unknown":                            "unknown unknown unknown - E",
	})

	out, _, err = runStopCommand(t, "table", 200, `{"assetName":"Press","isStopped":false,"cost":null}`, "asset", "stop-work", stopAssetGUID)
	if err != nil {
		t.Fatal(err)
	}
	assertStopLines(t, out, map[string]string{"Stopped:": "no", "Cost:": "not shown (needs AssetCost.View)", "Work:": "none"})

	out, _, err = runStopCommand(t, "json", 200, response, "asset", "stop-work", stopAssetGUID)
	var got, want any
	if err != nil || json.Unmarshal([]byte(out), &got) != nil || json.Unmarshal([]byte(response), &want) != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("JSON output changed: %v\n%s", err, out)
	}
}

func TestStopOverviewTableKeepsCurrenciesApart(t *testing.T) {
	out, _, err := runStopCommand(t, "table", 200, `{"fromUtc":"2026-01-01T00:00:00Z","toUtc":null,"stops":4,"stoppedMinutes":90,
		"stopsSaved":1,"stopsWithoutCost":2,"costs":[{"currency":"ISK","cost":1000,"stops":1},{"currency":"EUR","cost":20.5,"stops":1}]}`, "asset", "stop-overview")
	if err != nil {
		t.Fatal(err)
	}
	assertStopLines(t, out, map[string]string{"To:": "unknown", "Stopped time:": "90 min", "Stops saved:": "1",
		"Stops with unknown cost:": "2", "1000 ISK": "stops: 1", "20.5 EUR": "stops: 1"})
	if strings.Contains(out, "1020") {
		t.Fatalf("currencies were added together:\n%s", out)
	}
	out, _, err = runStopCommand(t, "table", 200, `{"stops":4,"costs":null}`, "asset", "stop-overview")
	if err != nil {
		t.Fatal(err)
	}
	assertStopLines(t, out, map[string]string{"Cost:": "not shown (needs AssetCost.View)", "Stopped time:": "unknown"})
}

func TestWorkorderOptionsTableShowsUnknown(t *testing.T) {
	out, _, err := runStopCommand(t, "table", 200, `{"name":"Bearing","costPerHour":null,"currency":null,"missingCost":"rate",
		"parts":[{"name":"Seal","needed":2,"ownStock":0,"otherSites":1.5,"substitutes":[{"name":"Seal B","free":4,"partGuid":"`+stopSecondGUID+`"}]}],
		"routes":[{"route":"ownStock","available":false,"hours":6,"price":0,"stopCost":60,"total":60,"missing":[],"cheapest":true},
			{"route":"express","available":null,"hours":null,"price":null,"stopCost":null,"total":null,"missing":["hours","price","rate"],"cheapest":false}]}`,
		"workorder", "options", stopFirstGUID)
	if err != nil {
		t.Fatal(err)
	}
	assertStopLines(t, out, map[string]string{
		"Cost per stopped hour:": "unknown", "ownStock": "no 6 0 60 60 yes",
		"Why the cost is missing:": "no price per hour is recorded; a signed-in person records it in UteamUP",
		"express":                  "unknown unknown unknown unknown unknown hours, price, rate",
		"Seal":                     "2 0 1.5", "possible substitute:": "Seal B free: 4 " + stopSecondGUID,
		"A person decides": "whether a substitute fits.",
	})
	out, _, err = runStopCommand(t, "table", 200, `{"name":"Bearing","parts":null,"routes":[]}`, "workorder", "options", stopFirstGUID)
	if err != nil {
		t.Fatal(err)
	}
	assertStopLines(t, out, map[string]string{"Parts:": "not shown (you cannot see stock)"})
}
