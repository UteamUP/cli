package registry

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	itNoiseGUID  = "11111111-2222-3333-4444-555555555555"
	itNoiseGUID2 = "aaaaaaaa-2222-3333-4444-555555555555"

	itNoiseSummaryJSON = `{"days":14,"totalAlerts":2,"totalOccurrences":52,"snoozedAlertsCount":1,"stormAlertsCount":0,"alertsWithoutWorkorderCount":1,
 "topNoisyAlerts":[
  {"alertGuid":"` + itNoiseGUID + `","title":"CPU\u001b[31m high","fingerprint":"cpu|sql-01","peakSeverity":"warning","occurrenceCount":40,"hasWorkorder":false,"isCurrentlySnoozed":true,"snoozedUntilUtc":"2027-02-01T08:00:00Z","lastSeenAtUtc":"2027-01-01T10:00:00Z"},
  {"alertGuid":"` + itNoiseGUID2 + `","title":"Ping","peakSeverity":"info","occurrenceCount":12,"hasWorkorder":true,"isCurrentlySnoozed":false,"lastSeenAtUtc":"2027-01-01T11:00:00Z"}],
 "suggestions":[
  {"suggestionGuid":"` + itNoiseGUID + `","kind":"MuteRecurringNoise","reason":"40 sightings","alertGuid":"` + itNoiseGUID + `","targetTitle":"CPU","recommendedMuteUntilUtc":"2027-01-08T10:00:00Z"},
  {"suggestionGuid":"` + itNoiseGUID2 + `","kind":"IncreaseBreachCount","reason":"Flapping","ruleGuid":"` + itNoiseGUID2 + `","alertGuid":"` + itNoiseGUID + `","targetTitle":"Ping","recommendedBreachCount":5,"recommendedCooldownMinutes":30}]}`

	itPolicyJSON = `{"enabled":true,"escalationMinutes":15,"timeZoneId":"Atlantic/Reykjavik","workStartLocal":"08:00:00","workEndLocal":"17:00:00",
 "nightMinimumSeverity":"critical","weekendMinimumSeverity":"critical","workingHoursMinimumSeverity":"warning","morningDigestEnabled":true,"morningDigestTimeLocal":"08:00:00","fallbackUserGuid":"` + itNoiseGUID + `"}`
)

type itNoiseRequest struct {
	route string
	body  map[string]any
}

// runITNoise runs the real "it" command line against a test server.
func runITNoise(t *testing.T, response string, args ...string) (string, []itNoiseRequest, error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	var requests []itNoiseRequest
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request := itNoiseRequest{route: r.Method + " " + r.URL.RequestURI()}
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			if err := json.Unmarshal(raw, &request.body); err != nil {
				t.Errorf("request body: %v", err)
			}
		}
		requests = append(requests, request)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "noise-test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{MaxRetries: 0}, logger), nil
	}
	format := "table"
	if args[0] == "json" {
		format, args = "json", args[1:]
	}
	command := buildDomainCommand(findDomain("itmanagement"), factory, logger, &format, nil)
	command.SilenceUsage, command.SilenceErrors = true, true
	command.SetArgs(args)

	original := os.Stdout
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = write
	defer func() { os.Stdout = original }()
	runErr := command.Execute()
	_ = write.Close()
	printed, err := io.ReadAll(read)
	if err != nil {
		t.Fatal(err)
	}
	return string(printed), requests, runErr
}

func itNoiseFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func itNoiseObject(t *testing.T, content string) map[string]any {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal([]byte(content), &object); err != nil {
		t.Fatal(err)
	}
	return object
}

func TestITNoiseCommandsSendTheReviewedRequests(t *testing.T) {
	summary, policy := itNoiseFile(t, itNoiseSummaryJSON), itNoiseFile(t, itPolicyJSON)
	approval := itNoiseFile(t, `{"batchGuid":"`+itNoiseGUID+`","appliedCount":1,"undoToken":"token-1"}`)
	suggestions := itNoiseObject(t, itNoiseSummaryJSON)["suggestions"].([]any)
	until := time.Now().Add(72 * time.Hour).Truncate(time.Second)
	untilUTC, untilLocal := until.UTC().Format(time.RFC3339), until.In(time.FixedZone("", 2*3600)).Format(time.RFC3339)

	for name, tc := range map[string]struct {
		args  []string
		route string
		body  map[string]any
	}{
		"summary defaults": {[]string{"noise"}, "GET /api/itmanagement/noise/summary?days=30&top=10", nil},
		"summary period":   {[]string{"noise", "--days", "365", "--top", "50"}, "GET /api/itmanagement/noise/summary?days=365&top=50", nil},
		"approve one": {[]string{"noise", "approve", "--summary-file", summary, "--suggestion-guid", strings.ToUpper(itNoiseGUID2), "--confirm"},
			"POST /api/itmanagement/noise/approve", map[string]any{"days": 14.0, "suggestions": []any{suggestions[1]}}},
		"approve all": {[]string{"noise", "approve", "--summary-file", summary, "--all", "--confirm"},
			"POST /api/itmanagement/noise/approve", map[string]any{"days": 14.0, "suggestions": suggestions}},
		"undo from file":  {[]string{"noise", "undo", "--approval-file", approval, "--confirm"}, "POST /api/itmanagement/noise/revert", map[string]any{"undoToken": "token-1"}},
		"undo from token": {[]string{"noise", "undo", "--undo-token", "token-2", "--confirm"}, "POST /api/itmanagement/noise/revert", map[string]any{"undoToken": "token-2"}},
		"policy":          {[]string{"noise", "policy"}, "GET /api/itmanagement/noise/policy", nil},
		"policy save":     {[]string{"noise", "policy-save", "--policy-file", policy, "--confirm"}, "PUT /api/itmanagement/noise/policy", itNoiseObject(t, itPolicyJSON)},
		"policy preview":  {[]string{"noise", "policy-preview", "--policy-file", policy}, "POST /api/itmanagement/noise/evaluate-quiet-hours?severity=warning", itNoiseObject(t, itPolicyJSON)},
		"preview critical": {[]string{"noise", "policy-preview", "--policy-file", policy, "--severity", "critical"},
			"POST /api/itmanagement/noise/evaluate-quiet-hours?severity=critical", itNoiseObject(t, itPolicyJSON)},
		"oncall": {[]string{"oncall"}, "GET /api/itmanagement/noise/oncall", nil},
		"oncall with fallback": {[]string{"oncall", "--schedule-guid", itNoiseGUID, "--fallback-user-guid", itNoiseGUID2},
			"GET /api/itmanagement/noise/oncall?fallbackUserGuid=" + itNoiseGUID2 + "&scheduleGuid=" + itNoiseGUID, nil},
		"mute alert": {[]string{"mute", "--alert-guid", itNoiseGUID, "--until", untilLocal, "--confirm"},
			"POST /api/itmanagement/noise/mute", map[string]any{"alertGuid": itNoiseGUID, "mutedUntilUtc": untilUTC}},
		"mute rule": {[]string{"mute", "--rule-guid", itNoiseGUID, "--until", untilUTC, "--confirm"},
			"POST /api/itmanagement/noise/mute", map[string]any{"ruleGuid": itNoiseGUID, "mutedUntilUtc": untilUTC}},
		"mute fingerprint": {[]string{"mute", "--fingerprint", " cpu|sql-01 ", "--until", untilUTC, "--confirm"},
			"POST /api/itmanagement/noise/mute", map[string]any{"fingerprint": "cpu|sql-01", "mutedUntilUtc": untilUTC}},
	} {
		t.Run(name, func(t *testing.T) {
			_, requests, err := runITNoise(t, `{}`, tc.args...)
			if err != nil || len(requests) != 1 {
				t.Fatalf("error = %v, requests = %v", err, requests)
			}
			if requests[0].route != tc.route || !reflect.DeepEqual(requests[0].body, tc.body) {
				t.Fatalf("sent %s %v\nwant %s %v", requests[0].route, requests[0].body, tc.route, tc.body)
			}
		})
	}
}

func TestITNoiseCommandsRejectBadInputBeforeARequest(t *testing.T) {
	summary, policy := itNoiseFile(t, itNoiseSummaryJSON), itNoiseFile(t, itPolicyJSON)
	approval := itNoiseFile(t, `{"undoToken":"token-1"}`)
	soon := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	edited := func(from, to string) []string {
		if !strings.Contains(itPolicyJSON, from) {
			t.Fatalf("policy fixture has no %s", from)
		}
		return []string{"noise", "policy-save", "--confirm", "--policy-file", itNoiseFile(t, strings.Replace(itPolicyJSON, from, to, 1))}
	}
	mute := func(args ...string) []string { return append([]string{"mute", "--confirm"}, args...) }
	approve := func(args ...string) []string {
		return append([]string{"noise", "approve", "--confirm", "--summary-file"}, args...)
	}

	for name, args := range map[string][]string{
		"mistyped subcommand":        {"noise", "aprove"},
		"days too low":               {"noise", "--days", "0"},
		"days too high":              {"noise", "--days", "366"},
		"top too high":               {"noise", "--top", "51"},
		"approve unconfirmed":        {"noise", "approve", "--summary-file", summary, "--all"},
		"approve confirm false":      {"noise", "approve", "--summary-file", summary, "--all", "--confirm=false"},
		"approve without a choice":   approve(summary),
		"approve both choices":       approve(summary, "--all", "--suggestion-guid", itNoiseGUID),
		"approve unknown suggestion": approve(summary, "--suggestion-guid", "bbbbbbbb-2222-3333-4444-555555555555"),
		"approve same one twice":     approve(summary, "--suggestion-guid", itNoiseGUID, "--suggestion-guid", itNoiseGUID),
		"approve wrong file":         approve(policy, "--all"),
		"approve nothing to apply":   approve(itNoiseFile(t, `{"days":30,"suggestions":[]}`), "--all"),
		"approve too many":           approve(itNoiseFile(t, `{"days":30,"suggestions":[`+strings.Repeat(`{},`, 15)+`{}]}`), "--all"),
		"undo unconfirmed":           {"noise", "undo", "--approval-file", approval},
		"undo without a token":       {"noise", "undo", "--confirm"},
		"undo both inputs":           {"noise", "undo", "--confirm", "--approval-file", approval, "--undo-token", "x"},
		"undo wrong file":            {"noise", "undo", "--confirm", "--approval-file", policy},
		"undo empty token":           {"noise", "undo", "--confirm", "--undo-token", " "},
		"policy save unconfirmed":    {"noise", "policy-save", "--policy-file", policy},
		"policy night not critical":  edited(`"nightMinimumSeverity":"critical"`, `"nightMinimumSeverity":"error"`),
		"policy missing field":       edited(`"enabled":true,`, ``),
		"policy unknown field":       edited(`"enabled":true`, `"enabled":true,"enabledd":true`),
		"policy bad time":            edited(`"08:00:00"`, `"8:00"`),
		"policy bad zone":            edited(`Atlantic/Reykjavik`, `Iceland Time`),
		"policy bad severity":        edited(`"workingHoursMinimumSeverity":"warning"`, `"workingHoursMinimumSeverity":"loud"`),
		"policy escalation too long": edited(`"escalationMinutes":15`, `"escalationMinutes":1441`),
		"policy escalation fraction": edited(`"escalationMinutes":15`, `"escalationMinutes":1.5`),
		"policy bad GUID":            edited(itNoiseGUID, "someone"),
		"preview bad severity":       {"noise", "policy-preview", "--policy-file", policy, "--severity", "loud"},
		"oncall bad GUID":            {"oncall", "--schedule-guid", "night"},
		"mute unconfirmed":           {"mute", "--alert-guid", itNoiseGUID, "--until", soon},
		"mute without an end":        mute("--alert-guid", itNoiseGUID),
		"mute without a target":      mute("--until", soon),
		"mute two targets":           mute("--until", soon, "--alert-guid", itNoiseGUID, "--rule-guid", itNoiseGUID),
		"mute empty fingerprint":     mute("--until", soon, "--fingerprint", " "),
		"mute in the past":           mute("--alert-guid", itNoiseGUID, "--until", "2026-01-01T00:00:00Z"),
		"mute without a timezone":    mute("--alert-guid", itNoiseGUID, "--until", "2027-02-01T08:00:00"),
		"mute over 90 days":          mute("--alert-guid", itNoiseGUID, "--until", time.Now().AddDate(0, 0, 91).UTC().Format(time.RFC3339)),
	} {
		t.Run(name, func(t *testing.T) {
			_, requests, err := runITNoise(t, `{}`, args...)
			if err == nil || len(requests) != 0 {
				t.Fatalf("error = %v, requests = %v; want an error and no request", err, requests)
			}
		})
	}
}

func TestITNoiseTablesShowMutedAlertsSuggestionsAndTheWholeUndoToken(t *testing.T) {
	out, _, err := runITNoise(t, itNoiseSummaryJSON, "noise")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"2 alerts seen 52 times. 1 muted now", "2027-02-01 08:00", "mute until 2027-01-08 10:00 UTC",
		"wait for 5 breaches, pause 30 minutes between actions", itNoiseGUID2} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Error("an alert title reached the terminal with control characters")
	}

	token := strings.Repeat("t", 5000)
	response := `{"batchGuid":"` + itNoiseGUID + `","appliedCount":1,"undoToken":"` + token + `"}`
	approve := []string{"noise", "approve", "--summary-file", itNoiseFile(t, itNoiseSummaryJSON), "--all", "--confirm"}
	out, _, err = runITNoise(t, response, approve...)
	if err != nil || !strings.Contains(out, "--undo-token "+token+"\n") {
		t.Fatalf("the undo token must be printed whole: %v\n%.200s", err, out)
	}

	out, _, err = runITNoise(t, response, append([]string{"json"}, approve...)...)
	if err != nil || !reflect.DeepEqual(itNoiseObject(t, out), itNoiseObject(t, response)) {
		t.Fatalf("JSON must stay as received: %v\n%.200s", err, out)
	}
}
