package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

const (
	fitJobA = "11111111-1111-4111-8111-111111111111"
	fitJobB = "22222222-2222-4222-8222-222222222222"
	fitSite = "33333333-3333-4333-8333-333333333333"
	fitPlan = "44444444-4444-4444-8444-444444444444"

	fitFresh = `{"fetchedAtUtc":"2027-01-02T06:00:00Z","isOld":false,"source":"met","attribution":"MET Norway"}`
	fitOld   = `{"fetchedAtUtc":"2027-01-01T06:00:00Z","isOld":true,"source":"met","attribution":"MET Norway"}`
)

type fitFixture struct {
	t        *testing.T
	status   int
	body     string
	format   string
	calls    int
	method   string
	path     string
	query    url.Values
	sent     map[string]any
	out, err bytes.Buffer
}

func newFitFixture(t *testing.T, body string) *fitFixture {
	t.Helper()
	t.Setenv("LC_ALL", "en_US.UTF-8")
	return &fitFixture{t: t, status: http.StatusOK, body: body, format: "table"}
}

func (f *fitFixture) run(args ...string) error {
	f.t.Helper()
	factory := newJournalImagesTestClient(f.t, func(w http.ResponseWriter, r *http.Request) {
		f.calls++
		f.method, f.path, f.query = r.Method, r.URL.Path, r.URL.Query()
		if r.Method == http.MethodPost {
			_ = json.NewDecoder(r.Body).Decode(&f.sent)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(f.status)
		_, _ = io.WriteString(w, f.body)
	})
	root := &cobra.Command{Use: "ut", SilenceUsage: true, SilenceErrors: true}
	schedule := &cobra.Command{Use: "schedule"}
	schedule.AddCommand(newScheduleFitCommands(factory, &f.format)...)
	root.AddCommand(schedule, newShutdownCommand(factory, &f.format))
	root.SetOut(&f.out)
	root.SetErr(&f.err)
	root.SetArgs(args)
	return root.Execute()
}

func (f *fitFixture) shows(wanted ...string) {
	f.t.Helper()
	for _, text := range wanted {
		if !strings.Contains(f.out.String(), text) {
			f.t.Errorf("missing %q in:\n%s", text, f.out.String())
		}
	}
}

func (f *fitFixture) hides(unwanted ...string) {
	f.t.Helper()
	for _, text := range unwanted {
		if strings.Contains(f.out.String(), text) {
			f.t.Errorf("unexpected %q in:\n%s", text, f.out.String())
		}
	}
}

func fitWindowsBody(windows, forecast string) string {
	return `{"generatedAtUtc":"2027-01-02T08:00:00Z","fromUtc":"2027-01-02T08:00:00Z","toUtc":"2027-01-09T08:00:00Z","hours":2.5,` +
		`"locationName":"Roof \u001b[31m","windows":[` + windows + `],"forecast":` + forecast + `}`
}

func TestNextWindowPrefersAGoodTimeOverAnEarlierCheck(t *testing.T) {
	f := newFitFixture(t, fitWindowsBody(
		`{"startUtc":"2027-01-03T08:00:00Z","latestStartUtc":"2027-01-03T09:00:00Z","endUtc":"2027-01-03T11:30:00Z","state":"check","checks":["gust","newCode"]},`+
			`{"startUtc":"2027-01-04T09:00:00Z","latestStartUtc":"2027-01-04T12:00:00Z","endUtc":"2027-01-04T14:30:00Z","state":"ok","checks":[]}`, fitFresh))
	if err := f.run("schedule", "next-window", strings.ToUpper(fitJobA)); err != nil {
		t.Fatal(err)
	}
	if f.method != http.MethodGet || f.path != "/api/workorder/"+fitJobA+"/fit/windows" || len(f.query) != 0 {
		t.Errorf("wrong request %s %s %v", f.method, f.path, f.query)
	}
	f.shows("Next good time: 2027-01-04 09:00 UTC", "Forecast fetched 2027-01-02 06:00 UTC. MET Norway", "gusts, newCode", "2.5 h")
	f.hides("WARNING", "--max-wind", "\x1b")
}

func TestNextWindowNeverCallsACheckAGoodTime(t *testing.T) {
	f := newFitFixture(t, fitWindowsBody(`{"startUtc":"2027-01-03T08:00:00Z","latestStartUtc":"2027-01-03T08:00:00Z","endUtc":"2027-01-03T10:30:00Z","state":"check","checks":["machineStop"]}`, "null"))
	if err := f.run("schedule", "next-window", fitJobA); err != nil {
		t.Fatal(err)
	}
	f.shows("No time is OK without a check", "the machine must be stopped", "Forecast: none was used")
	f.hides("Next good time")
}

func TestNextWindowWarnsAboutAnOldForecast(t *testing.T) {
	f := newFitFixture(t, fitWindowsBody("", fitOld))
	if err := f.run("schedule", "next-window", fitJobA); err != nil {
		t.Fatal(err)
	}
	f.shows("WARNING: the forecast is old, fetched 2027-01-01 06:00 UTC", "No good time is known")
	f.hides("Forecast fetched")

	for _, format := range []string{"json", "yaml"} {
		f = newFitFixture(t, fitWindowsBody("", fitOld))
		f.format = format
		if err := f.run("schedule", "next-window", fitJobA); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(f.err.String(), "WARNING") || strings.Contains(f.out.String(), "WARNING") {
			t.Errorf("%s: the warning must be on stderr only", format)
		}
		if format == "json" && !json.Valid(f.out.Bytes()) {
			t.Errorf("invalid JSON: %s", f.out.String())
		}
	}
}

func TestNextWindowSendsTheNeedsOfAPlace(t *testing.T) {
	f := newFitFixture(t, fitWindowsBody("", fitFresh))
	from := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	zone := time.FixedZone("", 2*60*60)
	if err := f.run("schedule", "next-window", "--location", fitSite, "--hours", "6", "--dry", "--max-wind", "10.5",
		"--from", from.In(zone).Format(time.RFC3339), "--to", from.Add(48*time.Hour).Format(time.RFC3339)); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"locationGuid": fitSite, "hours": "6", "dry": "true", "maxWindMs": "10.5",
		"fromUtc": from.Format(time.RFC3339), "toUtc": from.Add(48 * time.Hour).Format(time.RFC3339)}
	if f.path != "/api/workorder/fit/windows" || len(f.query) != len(want) {
		t.Errorf("wrong request %s %v", f.path, f.query)
	}
	for key, value := range want {
		if f.query.Get(key) != value {
			t.Errorf("%s = %q, want %q", key, f.query.Get(key), value)
		}
	}
	f.hides("No wind limit")

	f = newFitFixture(t, fitWindowsBody("", fitFresh))
	if err := f.run("schedule", "next-window", "--location", fitSite); err != nil {
		t.Fatal(err)
	}
	if f.query.Has("maxWindMs") || f.query.Get("hours") != "4" {
		t.Errorf("assumed a need: %v", f.query)
	}
	f.shows("No wind limit was given")
}

func TestNextWindowRefusesBadInputBeforeAnyRequest(t *testing.T) {
	future := time.Now().Add(time.Hour).UTC()
	for name, args := range map[string][]string{
		"nothing":        {},
		"both":           {fitJobA, "--location", fitSite},
		"number":         {"1042"},
		"empty guid":     {"00000000-0000-0000-0000-000000000000"},
		"needs on work":  {fitJobA, "--dry"},
		"hours":          {"--location", fitSite, "--hours", "0.1"},
		"hours nan":      {"--location", fitSite, "--hours", "NaN"},
		"wind":           {"--location", fitSite, "--max-wind", "0"},
		"no zone":        {fitJobA, "--from", "2027-01-11T08:00:00"},
		"past":           {fitJobA, "--to", "2020-01-01T00:00:00Z"},
		"too long":       {fitJobA, "--to", future.Add(32 * 24 * time.Hour).Format(time.RFC3339)},
		"ends too early": {fitJobA, "--from", future.Add(time.Hour).Format(time.RFC3339), "--to", future.Format(time.RFC3339)},
	} {
		f := newFitFixture(t, "{}")
		if err := f.run(append([]string{"schedule", "next-window"}, args...)...); err == nil || f.calls != 0 {
			t.Errorf("%s: err %v after %d requests", name, err, f.calls)
		}
	}
}

func whatIfPath(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "versions.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWhatIfShowsVersionsSideBySide(t *testing.T) {
	wind := `{"code":"wind","state":"notPossible","value":14.2,"limit":10,"fromUtc":"2027-01-10T09:00:00Z","untilUtc":"2027-01-10T12:00:00Z"}`
	job := func(guid, name, start, moved, state, reasons, flags string) string {
		return `{"workorderGuid":"` + guid + `","name":"` + name + `","startUtc":"` + start + `","endUtc":"2027-01-12T00:00:00Z","moved":` + moved + `,"state":"` + state + `","reasons":[` + reasons + `],` + flags + `,"forecast":` + fitFresh + `}`
	}
	none := `"late":false,"overlaps":false`
	stays := strings.Replace(job(fitJobB, "Grease", "2027-01-10T10:00:00Z", "false", "check", `{"code":"noEstimate","state":"check"}`, none), fitFresh, "null", 1)
	f := newFitFixture(t, `{"generatedAtUtc":"2027-01-02T08:00:00Z","versions":[`+
		`{"name":null,"isCurrent":true,"ok":0,"check":1,"notPossible":1,"late":0,"overlaps":0,"firstStartUtc":"2027-01-10T09:00:00Z","lastEndUtc":"2027-01-10T12:00:00Z","jobs":[`+
		job(fitJobA, "Paint roof", "2027-01-10T09:00:00Z", "false", "notPossible", wind, none)+`,`+stays+`]},`+
		`{"name":"Later","isCurrent":false,"ok":1,"check":1,"notPossible":0,"late":1,"overlaps":1,"firstStartUtc":"2027-01-10T10:00:00Z","lastEndUtc":"2027-01-11T12:00:00Z","jobs":[`+
		job(fitJobA, "Paint roof", "2027-01-11T08:00:00Z", "true", "ok", "", `"late":true,"overlaps":true`)+`,`+stays+`]}]}`)
	path := whatIfPath(t, `{"versions":[{"name":" Later ","moves":[{"workorderGuid":"`+fitJobA+`","startUtc":"2027-01-11T10:00:00+02:00"}]}]}`)
	if err := f.run("schedule", "what-if", "--from-json", path); err != nil {
		t.Fatal(err)
	}
	sent, _ := json.Marshal(f.sent)
	if want := `{"versions":[{"moves":[{"startUtc":"2027-01-11T08:00:00Z","workorderGuid":"` + fitJobA + `"}],"name":"Later"}]}`; f.path != "/api/workorder/fit/what-if" || string(sent) != want {
		t.Errorf("sent %s to %s", sent, f.path)
	}
	f.shows("Nothing was saved", "In force", "2027-01-10 09:00 · Not possible", "2027-01-11 08:00 · OK · moved · late · overlaps",
		"wind 14.2 m/s (limit 10) 2027-01-10 09:00 – 2027-01-10 12:00",
		"Forecast fetched", "2027-01-02 06:00", "none")
	f.hides("WARNING", "OLD")
	if strings.Count(f.out.String(), "no time estimate") != 1 {
		t.Errorf("a reason was repeated for work that stays put:\n%s", f.out.String())
	}
}

func TestWhatIfWarnsAboutAnOldForecast(t *testing.T) {
	job := func(guid, forecast string) string {
		return `{"workorderGuid":"` + guid + `","name":"Paint","startUtc":"2027-01-10T09:00:00Z","state":"check","reasons":[],"forecast":` + forecast + `}`
	}
	version := `"jobs":[` + job(fitJobB, fitFresh) + `,` + job(fitJobA, fitOld) + `]}`
	body := `{"versions":[{"isCurrent":true,` + version + `,{"isCurrent":false,` + version + `]}`
	f := newFitFixture(t, body)
	path := whatIfPath(t, `{"versions":[{"moves":[{"workorderGuid":"`+fitJobA+`","startUtc":"2027-01-11T08:00:00Z"}]}]}`)
	if err := f.run("schedule", "what-if", "--from-json", path); err != nil {
		t.Fatal(err)
	}
	f.shows("WARNING: the forecast is old, fetched 2027-01-01 06:00 UTC", "Version 1", "2027-01-01 06:00 · OLD", "2027-01-02 06:00")

	f = newFitFixture(t, body)
	f.format = "json"
	if err := f.run("schedule", "what-if", "--from-json", path); err != nil {
		t.Fatal(err)
	}
	if !json.Valid(f.out.Bytes()) || !strings.Contains(f.err.String(), "WARNING") {
		t.Errorf("the warning must be on stderr only: %s", f.err.String())
	}
}

func TestWhatIfRefusesABadFileBeforeAnyRequest(t *testing.T) {
	move := `{"workorderGuid":"` + fitJobA + `","startUtc":"2027-01-11T08:00:00Z"}`
	version := `{"moves":[` + move + `]}`
	for name, content := range map[string]string{
		"no versions":   `{"versions":[]}`,
		"four versions": `{"versions":[` + strings.Join([]string{version, version, version, version}, ",") + `]}`,
		"no moves":      `{"versions":[{"name":"A","moves":[]}]}`,
		"too many":      `{"versions":[{"moves":[` + strings.Repeat(move+",", 100) + move + `]}]}`,
		"twice":         `{"versions":[{"moves":[` + move + `,` + move + `]}]}`,
		"number":        `{"versions":[{"moves":[{"workorderGuid":"1042","startUtc":"2027-01-11T08:00:00Z"}]}]}`,
		"no time":       `{"versions":[{"moves":[{"workorderGuid":"` + fitJobA + `"}]}]}`,
		"no zone":       `{"versions":[{"moves":[{"workorderGuid":"` + fitJobA + `","startUtc":"2027-01-11T08:00:00"}]}]}`,
		"misspelled":    `{"versions":[{"moves":[` + move + `],"move":[]}]}`,
		"more content":  `{"versions":[` + version + `]} {}`,
		"long name":     `{"versions":[{"name":"` + strings.Repeat("a", 101) + `","moves":[` + move + `]}]}`,
	} {
		f := newFitFixture(t, "{}")
		if err := f.run("schedule", "what-if", "--from-json", whatIfPath(t, content)); err == nil || f.calls != 0 {
			t.Errorf("%s: err %v after %d requests", name, err, f.calls)
		}
	}
}

func TestShutdownListShowsTheGUID(t *testing.T) {
	f := newFitFixture(t, `[{"guid":"`+fitPlan+`","title":"Spring stop","plannedStartUtc":"2027-04-01T06:00:00Z","plannedEndUtc":"2027-04-05T18:00:00Z","status":"InProgress"}]`)
	if err := f.run("shutdown", "list"); err != nil {
		t.Fatal(err)
	}
	if f.path != "/api/workorder/shutdowns" {
		t.Errorf("wrong path %s", f.path)
	}
	f.shows(fitPlan, "Spring stop", "2027-04-01 06:00", "In progress")

	f = newFitFixture(t, `[]`)
	if err := f.run("shutdown", "list"); err != nil {
		t.Fatal(err)
	}
	f.shows("No major shutdowns.")
}

func readinessBody(onTime, end, rest string) string {
	return `{"plan":{"guid":"` + fitPlan + `","title":"Spring stop","plannedStartUtc":"2027-04-01T06:00:00Z","plannedEndUtc":"2027-04-05T18:00:00Z","status":"Planned"},` +
		`"generatedAtUtc":"2027-01-02T08:00:00Z","expectedEndUtc":` + end + `,"onTime":` + onTime + `,` + rest + `}`
}

func TestShutdownReadinessNeverTurnsUnknownIntoOnTime(t *testing.T) {
	counts := `"total":3,"done":1,"ready":1,"blocked":1,"locks":2,"permits":1,"unknown":1,"truncated":false,`
	lists := `"lateParts":[{"workorderGuid":"` + fitJobA + `","name":"Seal","missing":2.500,"expectedAtUtc":null}],` +
		`"jobs":[{"workorderGuid":"` + fitJobA + `","name":"Swap pump","startUtc":"2027-04-01T08:00:00Z","expectedEndUtc":null,"done":false,"state":"blocked","missing":["part","shutdown"]}]`
	f := newFitFixture(t, readinessBody("null", `"2027-04-03T12:00:00Z"`, counts+lists))
	if err := f.run("shutdown", "readiness", fitPlan); err != nil {
		t.Fatal(err)
	}
	if f.path != "/api/workorder/shutdowns/"+fitPlan+"/readiness" {
		t.Errorf("wrong path %s", f.path)
	}
	f.shows("not known, open work without a known end: 1", "2027-04-03 12:00 at the earliest", "3 total, 1 done, 1 ready, 1 blocked",
		"Seal", "2.500", "Swap pump", "part, lockout to confirm")
	f.hides("yes")

	empty := `"total":0,"lateParts":[],"jobs":[]`
	for onTime, want := range map[string]string{"true": "yes", "false": "NO", "null": "not known, no work is in the plan"} {
		f = newFitFixture(t, readinessBody(onTime, "null", empty))
		if err := f.run("shutdown", "readiness", fitPlan); err != nil {
			t.Fatal(err)
		}
		f.shows("Restart on time      " + want)
	}

	t.Run("Icelandic", func(t *testing.T) {
		f := newFitFixture(t, readinessBody("null", "null", empty))
		t.Setenv("LC_ALL", "is_IS.UTF-8")
		if err := f.run("shutdown", "readiness", fitPlan); err != nil {
			t.Fatal(err)
		}
		f.shows("Gangsetning á réttum tíma  ekki vitað")
	})

	f = newFitFixture(t, readinessBody("null", "null", empty))
	f.format = "json"
	if err := f.run("shutdown", "readiness", fitPlan); err != nil {
		t.Fatal(err)
	}
	f.shows(`"onTime": null`)
}

func TestWorkFitExplainsRefusals(t *testing.T) {
	path := whatIfPath(t, `{"versions":[{"moves":[{"workorderGuid":"`+fitJobA+`","startUtc":"2027-01-11T08:00:00Z"}]}]}`)
	for _, test := range []struct {
		status     int
		body, want string
	}{
		{http.StatusForbidden, ``, "Needed: Schedule.View, WorkOrder.View"},
		{http.StatusNotFound, ``, "Check the GUID"},
		{http.StatusConflict, `{"code":"changed"}`, "Try again"},
		{http.StatusBadRequest, `Work that has started cannot be moved.`, "(Work that has started cannot be moved.)"},
		{http.StatusBadRequest, `"Work that has started cannot be moved."`, "(Work that has started cannot be moved.)"},
		{http.StatusBadRequest, `{"errors":{}}`, "did not accept the request."},
		{http.StatusServiceUnavailable, `{"code":"tooSlow"}`, "Send fewer jobs"},
		{http.StatusServiceUnavailable, `maintenance`, "503"},
		{http.StatusOK, `{"versions":[]}`, "does not understand"},
	} {
		f := newFitFixture(t, test.body)
		f.status = test.status
		if err := f.run("schedule", "what-if", "--from-json", path); err == nil || !strings.Contains(err.Error(), test.want) || f.calls != 1 {
			t.Errorf("%d %s: %v after %d requests", test.status, test.body, err, f.calls)
		}
	}
}

func TestWorkFitCommandsAreRegistered(t *testing.T) {
	for _, path := range [][]string{{"schedule", "next-window"}, {"schedule", "what-if"}, {"schedule", "my"}, {"shutdown", "list"}, {"shutdown", "readiness"}, {"shutdown-rule", "list"}} {
		found, _, err := rootCmd.Find(path)
		if err != nil || found.Name() != path[len(path)-1] {
			t.Errorf("%v: %v", path, err)
		}
	}
}
