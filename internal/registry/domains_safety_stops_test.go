package registry

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	stopGUID      = "71111111-1111-4111-8111-111111111111"
	stopPlaceGUID = "81111111-1111-4111-8111-111111111111"
	otherGUID     = "91111111-1111-4111-8111-111111111111"
	permitGUID    = "a1111111-1111-4111-8111-111111111111"

	openStop = `{"stopGuid":"` + stopGUID + `","locationGuid":"` + stopPlaceGUID + `","locationName":"Boiler room with a name longer than the sixty characters a table keeps","stoppedAtUtc":"2026-12-31T08:15:00Z","myResponse":null,"pushFailed":true,"isRecipient":false,"canResolve":false,"canResend":false,"resolverName":"Anna Jónsdóttir","recipientCount":3,"hiddenCount":1,"resolvedAtUtc":null,"resolvedByName":null,"remedy":null,"asOfUtc":"2026-12-31T08:16:00Z"}`

	placeRoute = "GET /api/location/" + stopPlaceGUID
	raiseRoute = "POST /api/safety/stops"
	placeBody  = `{"guid":"` + stopPlaceGUID + `","name":"Boiler room","formattedAddress":"Hafnargata 1, Vogar"}`
)

// noAnswer is the status of a request that the server takes and never answers.
const noAnswer = 0

type safetyReply struct {
	status int
	body   string
}

type safetyRequest struct {
	line, body, key string
}

type safetyRun struct {
	stdout, stderr, exportDir string
	requests                  []safetyRequest
	err                       error
}

func (r safetyRun) lines() []string {
	lines := []string{}
	for _, request := range r.requests {
		lines = append(lines, request.line)
	}
	return lines
}

// runSafety answers only the given routes. Anything else is a request that the command must not send.
func runSafety(t *testing.T, format string, replies map[string]safetyReply, args ...string) (run safetyRun) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		line := r.Method + " " + r.URL.RequestURI()
		run.requests = append(run.requests, safetyRequest{line: line, body: string(body), key: r.Header.Get("Idempotency-Key")})
		reply, known := replies[line]
		if !known {
			t.Errorf("unexpected request %s", line)
			reply = safetyReply{404, `{}`}
		}
		if reply.status == noAnswer {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(reply.status)
		_, _ = w.Write([]byte(reply.body))
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin: server.URL, AccessToken: "safety-token", ExpiresAt: time.Now().Add(time.Hour),
		TenantGUID: "55555555-5555-4555-8555-555555555555",
	}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	api := client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logger)
	run.exportDir = filepath.Join(home, "exports")
	command := buildDomainCommand(findDomain("safety"), func() (*client.APIClient, error) { return api, nil },
		logger, &format, &ExportConfig{Enabled: true, Dir: run.exportDir})
	command.SilenceErrors, command.SilenceUsage = true, true
	var stderr strings.Builder
	command.SetErr(&stderr)
	command.SetArgs(args)
	run.stdout = captureRegistryStdout(t, func() { run.err = command.Execute() })
	run.stderr = stderr.String()
	return run
}

func wantSafetyText(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(out, part) {
			t.Errorf("output lacks %q:\n%s", part, out)
		}
	}
}

// The words that would let somebody take an answer as permission.
var clearanceWords = regexp.MustCompile(`(?i)\b(safe|clear|cleared|ready|isolated|nobody is inside|no items)\b`)

func noClearance(t *testing.T, out string) {
	t.Helper()
	if claim := clearanceWords.FindString(out); claim != "" {
		t.Errorf("output claims %q:\n%s", claim, out)
	}
}

// Each read with its exact route and one full answer.
var safetyReads = map[string]struct {
	args    []string
	route   string
	body    string
	unknown string
}{
	"stops":         {nil, "GET /api/safety/stops", `[` + openStop + `]`, "unknown where work is stopped. Check on site"},
	"stop-show":     {[]string{"--stop", stopGUID}, "GET /api/safety/stops/" + stopGUID, openStop, "unknown whether it is open"},
	"supervisor":    {[]string{"--location", stopPlaceGUID}, "GET /api/location/" + stopPlaceGUID + "/safety-supervisor", chosenSupervisor, "unknown who may allow work again"},
	"my-alert":      {nil, "GET /api/emergency-help/mine", openAlert, "unknown whether one is open"},
	"entry-watch":   {[]string{"--permit", permitGUID}, "GET /api/workpermit/by-guid/" + permitGUID + "/entry", openWatch, "unknown whether anybody is inside. Check on site"},
	"entry-watches": {nil, "GET /api/workpermit/entry/spaces?page=1", openWatches, "unknown whether anybody is inside. Check on site"},
}

func TestSafetyReadsUseTheirRouteAndWriteNoNamesToFiles(t *testing.T) {
	for name, read := range safetyReads {
		for _, format := range []string{"table", "json"} {
			t.Run(name+"/"+format, func(t *testing.T) {
				run := runSafety(t, format, map[string]safetyReply{read.route: {200, read.body}}, append([]string{name}, read.args...)...)
				if run.err != nil || run.stdout == "" {
					t.Fatalf("err = %v, output:\n%s", run.err, run.stdout)
				}
				if len(run.requests) != 1 || run.requests[0].body != "" || run.requests[0].key != "" {
					t.Fatalf("requests = %+v", run.requests)
				}
				if _, err := os.Stat(run.exportDir); !os.IsNotExist(err) {
					t.Error("names were written to the export directory")
				}
			})
		}
	}
}

func TestSafetyReadsFailClosed(t *testing.T) {
	replies := map[string]safetyReply{
		"denied": {403, `{"code":"no_permission"}`}, "switched off": {403, `{"code":"feature_off"}`}, "not found": {404, `{}`},
		"server error": {500, `{}`}, "empty object": {200, `{}`}, "null": {200, `null`}, "no body": {200, ``}, "not JSON": {200, `<html></html>`},
	}
	for name, read := range safetyReads {
		for label, reply := range replies {
			for _, format := range []string{"table", "json"} {
				t.Run(name+"/"+label+"/"+format, func(t *testing.T) {
					run := runSafety(t, format, map[string]safetyReply{read.route: reply}, append([]string{name}, read.args...)...)
					if run.err == nil || !strings.Contains(run.err.Error(), read.unknown) {
						t.Fatalf("err = %v", run.err)
					}
					if run.stdout != "" {
						t.Fatalf("a failed read printed:\n%s", run.stdout)
					}
				})
			}
		}
	}
}

func TestSafetyCommandsRejectInputBeforeAnyRequest(t *testing.T) {
	limits := []string{"entry-limits-set", "--permit", permitGUID}
	for _, args := range [][]string{
		{"stops", "extra"}, {"stops", "--location", "21"}, {"stops", "--location", emptyUUIDValue}, {"stops", "--all"},
		{"stop-show"}, {"stop-show", "--stop", ""}, {"stop-show", stopGUID}, {"stop-show", "--stop", stopGUID, "--lift"},
		{"stop-here"}, {"stop-here", "--confirm"}, {"stop-here", "--location", "Boiler room", "--confirm"},
		{"stop-here", "--location", stopPlaceGUID, "--confirm", "--idempotency-key", "again"},
		{"stop-here", stopPlaceGUID, "--confirm"},
		{"supervisor"}, {"supervisor", "--location", emptyUUIDValue}, {"supervisor", "--location", stopPlaceGUID, "--user", otherGUID},
		{"my-alert", "extra"}, {"my-alert", "--answer", "seen"},
		{"entry-watch"}, {"entry-watch", "--permit", "7"},
		{"entry-watches", "--page", "0"}, {"entry-watches", "--page", "-1"}, {"entry-watches", "--page", "100001"}, {"entry-watches", "--page", "one"},
		limits,
		append(slices.Clone(limits), "--check-minutes", "10"),
		append(slices.Clone(limits), "--air-minutes", "10"),
		append(slices.Clone(limits), "--check-minutes", "0", "--air-minutes", "10"),
		append(slices.Clone(limits), "--check-minutes", "10", "--air-minutes", "1441"),
		append(slices.Clone(limits), "--check-minutes", "10", "--air-minutes", "20", "--revision", "latest"),
	} {
		if run := runSafety(t, "table", nil, args...); run.err == nil || len(run.requests) != 0 {
			t.Errorf("%v: err = %v, requests = %v", args, run.err, run.lines())
		}
	}
}

func TestSafetyCommandsEscapeTerminalControls(t *testing.T) {
	const clearScreen = `\u001b[2J`
	for name, change := range map[string][2]string{
		"stops":         {"Boiler room", clearScreen + "Boiler room"},
		"supervisor":    {"Anna", clearScreen + "Anna"},
		"my-alert":      {"Björn", clearScreen + "Björn"},
		"entry-watch":   {"Karl", clearScreen + "Karl"},
		"entry-watches": {"Tank 4", clearScreen + "Tank 4"},
	} {
		read := safetyReads[name]
		body := strings.Replace(read.body, change[0], change[1], 1)
		if body == read.body {
			t.Fatalf("%s: the sample has no %q", name, change[0])
		}
		run := runSafety(t, "table", map[string]safetyReply{read.route: {200, body}}, append([]string{name}, read.args...)...)
		if run.err != nil || strings.Contains(run.stdout, "\x1b") || !strings.Contains(run.stdout, change[0]) {
			t.Errorf("%s: err = %v, output: %q", name, run.err, run.stdout)
		}
	}
}

// What a person must do on the spot, or with their own name, has no command.
func TestSafetyHasNoCommandForWhatStaysWithThePerson(t *testing.T) {
	for _, action := range findDomain("safety").Actions {
		path := action.RESTBasePath + "/" + action.RESTPath
		for _, part := range []string{"/resolve", "/respond", "/resend", "/checkin", "/cancel", "/close", "/trigger", "/events", "/approve", "phone"} {
			if strings.Contains(path, part) {
				t.Errorf("%s reaches %s", action.Name, path)
			}
		}
		if strings.Contains(path, "safety-supervisor") && action.HTTPMethod != "GET" {
			t.Errorf("%s changes the supervisor", action.Name)
		}
		if strings.HasPrefix(path, "/api/emergency-help") && action.HTTPMethod != "GET" {
			t.Errorf("%s changes an alert", action.Name)
		}
		if strings.HasPrefix(path, "/api/safety/") && action.HTTPMethod != "GET" && action.Name != "stop-here" {
			t.Errorf("%s changes a stop or a roster", action.Name)
		}
	}
}

func TestSafetyHelpSaysWhatIsDoneInTheApp(t *testing.T) {
	for name, wants := range map[string][]string{
		"stops":            {"never a clearance", "Lifting a stop", "in the app or on the web", "SafetyStop.View"},
		"stop-show":        {"Lifting a stop", "in the app or on the web", "SafetyStop.View"},
		"stop-here":        {"--confirm", "It does not stop machines", "call 112", "Only the supervisor of the place or the company owner can lift it", "Requires SafetyStop.Create.", "Location.View is only needed to show the name of the place", "A new stop needs a new GUID"},
		"supervisor":       {"Only the company owner chooses the supervisor", "in the app or on the web", "Location.View"},
		"my-alert":         {"answering, ending an alert and confirming a phone number", "in the app or on the web", "call 112"},
		"entry-watch":      {"Never a permission to go in", "Counting in or out", "taking over the watch", "in the app", "WorkPermit.Read"},
		"entry-watches":    {"does not say that the spaces are empty", "Counting in or out", "in the app"},
		"entry-limits-set": {"there is no default", "Counting in or out", "WorkPermit.Update", "--revision"},
	} {
		format := "table"
		command := buildDomainCommand(findDomain("safety"), nil, logging.New(logging.LevelError), &format, &ExportConfig{})
		var help strings.Builder
		command.SetOut(&help)
		command.SetArgs([]string{name, "--help"})
		if err := command.Execute(); err != nil {
			t.Fatal(err)
		}
		wantSafetyText(t, help.String(), wants...)
	}
}

func TestSafetyStopsShowWhatIsKnownAndWhatIsNot(t *testing.T) {
	run := runSafety(t, "table", map[string]safetyReply{"GET /api/safety/stops": {200, `[` + openStop + `]`}}, "stops")
	if run.err != nil {
		t.Fatal(run.err)
	}
	wantSafetyText(t, run.stdout,
		"Open stops: 1", "Boiler room with a name longer than the sixty characters a table keeps", stopGUID, "2026-12-31 08:15 UTC",
		"May allow work again: Anna Jónsdóttir", "People on the list: 3", "Somebody may not know about the stop",
		"Your answer: none recorded", "It does not stop machines. Check on site.", "in the app or on the web")

	handedOver := strings.NewReplacer(`"pushFailed":true`, `"pushFailed":false`, `"myResponse":null`, `"myResponse":"cannotStop"`,
		`"resolverName":"Anna Jónsdóttir"`, `"resolverName":null`).Replace(openStop)
	run = runSafety(t, "table", map[string]safetyReply{"GET /api/safety/stops": {200, `[` + handedOver + `]`}}, "stops")
	wantSafetyText(t, run.stdout, "That does not say that anybody has read it", "you said that you cannot stop", "May allow work again: not known")

	nobodyOnList := strings.NewReplacer(`"pushFailed":true`, `"pushFailed":false`, `"recipientCount":3`, `"recipientCount":0`).Replace(openStop)
	run = runSafety(t, "table", map[string]safetyReply{"GET /api/safety/stops": {200, `[` + nobodyOnList + `]`}}, "stops")
	wantSafetyText(t, run.stdout, "there was nobody on the list to send it to. Tell the people there yourself")
}

func TestSafetyStopsAtOnePlace(t *testing.T) {
	route := "GET /api/safety/stops?locationGuid=" + stopPlaceGUID
	run := runSafety(t, "table", map[string]safetyReply{route: {200, `[]`}}, "stops", "--location", stopPlaceGUID)
	if run.err != nil {
		t.Fatal(run.err)
	}
	wantSafetyText(t, run.stdout, "No open stop is recorded.", "unknown", "Check on site")
	noClearance(t, run.stdout)
}

func TestSafetyStopsRefuseAnUnclearAnswer(t *testing.T) {
	change := func(from, to string) string { return strings.Replace(openStop, from, to, 1) }
	for name, stop := range map[string]string{
		"no GUID":         change(stopGUID, emptyUUIDValue),
		"no place":        change("Boiler room with a name longer than the sixty characters a table keeps", " "),
		"no time":         change("2026-12-31T08:15:00Z", "0001-01-01T00:00:00Z"),
		"state left out":  change(`"resolvedAtUtc":null,`, ``),
		"lifted":          change(`"resolvedAtUtc":null`, `"resolvedAtUtc":"2026-12-31T09:00:00Z"`),
		"lifted, no time": change(`"resolvedAtUtc":null`, `"resolvedAtUtc":""`),
		"another place":   change(stopPlaceGUID, otherGUID),
	} {
		t.Run(name, func(t *testing.T) {
			route := "GET /api/safety/stops?locationGuid=" + stopPlaceGUID
			run := runSafety(t, "table", map[string]safetyReply{route: {200, `[` + stop + `]`}}, "stops", "--location", stopPlaceGUID)
			if run.err == nil || run.stdout != "" {
				t.Fatalf("err = %v, output:\n%s", run.err, run.stdout)
			}
		})
	}
}

func TestSafetyStopShowLiftedStop(t *testing.T) {
	route := "GET /api/safety/stops/" + stopGUID
	lifted := strings.NewReplacer(`"resolvedAtUtc":null`, `"resolvedAtUtc":"2026-12-31T09:30:00Z"`,
		`"resolvedByName":null`, `"resolvedByName":"Karl Ólafsson"`, `"remedy":null`, `"remedy":"The valve was changed"`).Replace(openStop)
	run := runSafety(t, "table", map[string]safetyReply{route: {200, lifted}}, "stop-show", "--stop", stopGUID)
	if run.err != nil {
		t.Fatal(run.err)
	}
	wantSafetyText(t, run.stdout, "Lifted stop at", "2026-12-31 09:30 UTC", "by Karl Ólafsson", "The valve was changed", "How the place is now is unknown. Check on site.")
	noClearance(t, run.stdout)

	run = runSafety(t, "table", map[string]safetyReply{route: {200, strings.Replace(openStop, stopGUID, otherGUID, 1)}}, "stop-show", "--stop", stopGUID)
	if run.err == nil || run.stdout != "" {
		t.Fatalf("another stop was shown: err = %v, output:\n%s", run.err, run.stdout)
	}
}

func TestSafetyStopHereShowsThePlaceAndWaitsForConfirm(t *testing.T) {
	run := runSafety(t, "table", map[string]safetyReply{placeRoute: {200, placeBody}}, "stop-here", "--location", stopPlaceGUID)
	if run.err == nil || !strings.Contains(run.err.Error(), "nothing was recorded or sent") || !strings.Contains(run.err.Error(), "--confirm") {
		t.Fatalf("err = %v", run.err)
	}
	if got := run.lines(); !slices.Equal(got, []string{placeRoute}) {
		t.Fatalf("requests = %v", got)
	}
	wantSafetyText(t, run.stderr, "Place: Boiler room, Hafnargata 1, Vogar ("+stopPlaceGUID+")")
	if run.stdout != "" {
		t.Fatalf("nothing was raised, but it printed:\n%s", run.stdout)
	}
}

func TestSafetyStopHereSendsOneStopWithAKey(t *testing.T) {
	const given = "b1111111-1111-4111-8111-111111111111"
	for name, extra := range map[string][]string{"made key": nil, "given key": {"--idempotency-key", given}} {
		t.Run(name, func(t *testing.T) {
			run := runSafety(t, "table", map[string]safetyReply{placeRoute: {200, placeBody}, raiseRoute: {200, openStop}},
				append([]string{"stop-here", "--location", stopPlaceGUID, "--confirm"}, extra...)...)
			if run.err != nil {
				t.Fatal(run.err)
			}
			if got := run.lines(); !slices.Equal(got, []string{placeRoute, raiseRoute}) {
				t.Fatalf("requests = %v", got)
			}
			var sent map[string]any
			if err := json.Unmarshal([]byte(run.requests[1].body), &sent); err != nil || len(sent) != 1 || sent["locationGuid"] != stopPlaceGUID {
				t.Fatalf("body = %s, err = %v", run.requests[1].body, err)
			}
			key := run.requests[1].key
			if !realGUID(key) || extra != nil && key != given {
				t.Fatalf("Idempotency-Key = %q", key)
			}
			wantSafetyText(t, run.stderr, "Place: Boiler room", key)
			wantSafetyText(t, run.stdout, "The stop is recorded.", stopGUID, "If a stop was already open there",
				"It does not stop machines and does not call for help. In an emergency call 112.", "in the app or on the web")
			noClearance(t, run.stdout)
			if _, err := os.Stat(run.exportDir); !os.IsNotExist(err) {
				t.Error("names were written to the export directory")
			}
		})
	}
}

// The person has confirmed the place by its GUID, and the server checks it. A name that cannot be read must never be the
// reason that nobody is told to stop.
func TestSafetyStopHereIsRaisedAlthoughTheNameOfThePlaceCannotBeRead(t *testing.T) {
	usual := stopPlaceWait
	stopPlaceWait = 200 * time.Millisecond
	t.Cleanup(func() { stopPlaceWait = usual })
	for name, reply := range map[string]safetyReply{
		"denied": {403, `{}`}, "not found": {404, `{}`}, "server error": {500, `{}`}, "null": {200, `null`}, "no body": {200, ``},
		"empty object": {200, `{}`}, "not JSON": {200, `<html></html>`}, "no answer": {noAnswer, ``},
		"no name": {200, `{"guid":"` + stopPlaceGUID + `","name":" "}`},
	} {
		t.Run(name, func(t *testing.T) {
			run := runSafety(t, "table", map[string]safetyReply{placeRoute: reply, raiseRoute: {200, openStop}},
				"stop-here", "--location", stopPlaceGUID, "--confirm")
			if run.err != nil {
				t.Fatal(run.err)
			}
			if got := run.lines(); !slices.Equal(got, []string{placeRoute, raiseRoute}) {
				t.Fatalf("requests = %v", got)
			}
			if !strings.Contains(run.requests[1].body, stopPlaceGUID) || !realGUID(run.requests[1].key) {
				t.Fatalf("request = %+v", run.requests[1])
			}
			wantSafetyText(t, run.stderr, "Place: the name could not be read ("+stopPlaceGUID+"). The server checks the place.", run.requests[1].key)
			wantSafetyText(t, run.stdout, "The stop is recorded.", "Boiler room", stopGUID)
			noClearance(t, run.stdout)

			run = runSafety(t, "table", map[string]safetyReply{placeRoute: reply}, "stop-here", "--location", stopPlaceGUID)
			if run.err == nil || !strings.Contains(run.err.Error(), "no stop was raised") || !strings.Contains(run.err.Error(), "--confirm") || run.stdout != "" {
				t.Fatalf("without --confirm: err = %v, output:\n%s", run.err, run.stdout)
			}
			if got := run.lines(); !slices.Equal(got, []string{placeRoute}) {
				t.Fatalf("without --confirm: requests = %v", got)
			}
		})
	}
}

func TestSafetyStopHereIsNotRaisedWhenTheAnswerIsAboutAnotherPlace(t *testing.T) {
	another := safetyReply{200, strings.Replace(placeBody, stopPlaceGUID, otherGUID, 1)}
	for _, args := range [][]string{{"stop-here", "--location", stopPlaceGUID}, {"stop-here", "--location", stopPlaceGUID, "--confirm"}} {
		run := runSafety(t, "table", map[string]safetyReply{placeRoute: another}, args...)
		if run.err == nil || !strings.Contains(run.err.Error(), "no stop was raised") || !strings.Contains(run.err.Error(), "another place") || run.stdout != "" {
			t.Fatalf("%v: err = %v, output:\n%s", args, run.err, run.stdout)
		}
		if got := run.lines(); !slices.Equal(got, []string{placeRoute}) {
			t.Fatalf("%v: requests = %v", args, got)
		}
	}
}

// A repeat with the same key gives the stop it raised, also after that stop was lifted. That must never look as if work
// were stopped now, and not as if it were unknown either.
func TestSafetyStopHereSaysThatTheStopOfARepeatWasLifted(t *testing.T) {
	const given = "b1111111-1111-4111-8111-111111111111"
	lifted := strings.NewReplacer(`"resolvedAtUtc":null`, `"resolvedAtUtc":"2026-12-31T09:30:00Z"`,
		`"resolvedByName":null`, `"resolvedByName":"Karl Ólafsson"`).Replace(openStop)
	for _, format := range []string{"table", "json"} {
		t.Run(format, func(t *testing.T) {
			run := runSafety(t, format, map[string]safetyReply{placeRoute: {200, placeBody}, raiseRoute: {200, lifted}},
				"stop-here", "--location", stopPlaceGUID, "--confirm", "--idempotency-key", given)
			if run.err == nil || run.stdout != "" {
				t.Fatalf("err = %v, output:\n%s", run.err, run.stdout)
			}
			if len(run.requests) != 2 || run.requests[1].key != given {
				t.Fatalf("requests = %+v", run.requests)
			}
			message := run.err.Error()
			wantSafetyText(t, message, "that stop was lifted: ", "2026-12-31 09:30 UTC", "Nothing new was recorded or sent",
				"does not hold work back any more", "new --idempotency-key", "safety stop-show --stop "+stopGUID)
			for _, wrong := range []string{"not known", "did not raise", "Karl"} {
				if strings.Contains(message, wrong) {
					t.Errorf("the error says %q: %s", wrong, message)
				}
			}
			noClearance(t, message)
		})
	}
}

func TestSafetyStopHereNeverGuessesWhetherItWasRecorded(t *testing.T) {
	const refused, unknown = "did not raise a stop", "not known whether the stop was recorded"
	for name, tc := range map[string]struct {
		reply safetyReply
		want  string
	}{
		"denied":          {safetyReply{403, `{"code":"no_permission"}`}, refused},
		"switched off":    {safetyReply{403, `{"code":"feature_off"}`}, refused},
		"not in use":      {safetyReply{404, `{}`}, refused},
		"timeout":         {safetyReply{408, `{}`}, unknown},
		"server error":    {safetyReply{500, `{}`}, unknown},
		"gateway":         {safetyReply{502, `<html></html>`}, unknown},
		"no body":         {safetyReply{200, ``}, unknown},
		"empty object":    {safetyReply{200, `{}`}, unknown},
		"another place":   {safetyReply{200, strings.Replace(openStop, stopPlaceGUID, otherGUID, 1)}, unknown},
		"lifted, no time": {safetyReply{200, strings.Replace(openStop, `"resolvedAtUtc":null`, `"resolvedAtUtc":""`, 1)}, unknown},
	} {
		t.Run(name, func(t *testing.T) {
			run := runSafety(t, "table", map[string]safetyReply{placeRoute: {200, placeBody}, raiseRoute: tc.reply},
				"stop-here", "--location", stopPlaceGUID, "--confirm")
			if run.err == nil || !strings.Contains(run.err.Error(), tc.want) || !strings.Contains(run.err.Error(), "Tell the people there yourself") {
				t.Fatalf("err = %v", run.err)
			}
			if tc.want == unknown && !strings.Contains(run.err.Error(), "safety stops --location "+stopPlaceGUID) {
				t.Errorf("the error does not say where to look: %v", run.err)
			}
			if run.stdout != "" || len(run.requests) != 2 {
				t.Fatalf("requests = %v, output:\n%s", run.lines(), run.stdout)
			}
		})
	}
}

const chosenSupervisor = `{"locationGuid":"` + stopPlaceGUID + `","supervisor":{"userGuid":"` + otherGUID + `","name":"Anna Jónsdóttir","jobTitle":"Foreman"},"isActive":true,"canChange":false,"changedAtUtc":"2026-12-30T10:00:00Z","changedByName":"Karl","asOfUtc":"2026-12-31T08:16:00Z"}`

func TestSafetySupervisorSaysWhoMayAllowWorkAgain(t *testing.T) {
	read := safetyReads["supervisor"]
	for name, tc := range map[string]struct {
		body  string
		wants []string
	}{
		"chosen": {chosenSupervisor, []string{"Supervisor: Anna Jónsdóttir, Foreman", "2026-12-30 10:00 UTC", "This person or the company owner"}},
		"can no longer act": {strings.Replace(chosenSupervisor, `"isActive":true`, `"isActive":false`, 1),
			[]string{"Anna Jónsdóttir", "This person can no longer act. The company owner may allow work again"}},
		"nobody chosen": {`{"locationGuid":"` + stopPlaceGUID + `","supervisor":null,"isActive":false,"canChange":true,"changedAtUtc":null,"changedByName":null}`,
			[]string{"No supervisor is chosen for this place. The company owner may allow work again", "Who looks after the place today is unknown"}},
	} {
		t.Run(name, func(t *testing.T) {
			run := runSafety(t, "table", map[string]safetyReply{read.route: {200, tc.body}}, "supervisor", "--location", stopPlaceGUID)
			if run.err != nil {
				t.Fatal(run.err)
			}
			wantSafetyText(t, run.stdout, append(tc.wants, "Check on site", "Only the company owner chooses the supervisor")...)
			noClearance(t, run.stdout)
		})
	}
	for name, body := range map[string]string{
		"left out":           `{"locationGuid":"` + stopPlaceGUID + `","isActive":false}`,
		"activity left out":  strings.Replace(chosenSupervisor, `"isActive":true,`, ``, 1),
		"active but nobody":  `{"locationGuid":"` + stopPlaceGUID + `","supervisor":null,"isActive":true}`,
		"for another place":  strings.Replace(chosenSupervisor, stopPlaceGUID, otherGUID, 1),
		"answer is an array": `[]`,
	} {
		run := runSafety(t, "table", map[string]safetyReply{read.route: {200, body}}, "supervisor", "--location", stopPlaceGUID)
		if run.err == nil || run.stdout != "" {
			t.Errorf("%s: err = %v, output:\n%s", name, run.err, run.stdout)
		}
	}
}

const (
	alertBjorn = `{"responderGuid":"c1111111-1111-4111-8111-111111111111","responderName":"Björn Karlsson","attemptedAtUtc":"2026-12-31T08:00:05Z","push":"submitted","sms":"sms_limit","answer":null,"answeredAtUtc":null}`
	openAlert  = `{"incidentGuid":"` + otherGUID + `","isDrill":false,"state":"alerting","checkInDueAtUtc":null,"deliveries":[` + alertBjorn + `],"anyoneReceived":false,"reachedNobody":false,"pagingStopped":false,"someoneWithThem":null,"calledAtUtc":null,"calledByName":null,"canEnd":true,"endedAtUtc":null,"asOfUtc":"2026-12-31T08:01:00Z"}`
)

func TestSafetyMyAlertNeverSaysThatAMessageArrived(t *testing.T) {
	const route = "GET /api/emergency-help/mine"
	answered := strings.NewReplacer(`"answer":null,"answeredAtUtc":null`, `"answer":"on_the_way","answeredAtUtc":"2026-12-31T08:02:00Z"`,
		`"calledAtUtc":null,"calledByName":null`, `"calledAtUtc":"2026-12-31T08:03:00Z","calledByName":"Björn Karlsson"`).Replace(openAlert)
	for name, tc := range map[string]struct {
		body  string
		wants []string
	}{
		"no answer yet": {openAlert, []string{"a real alert, not a drill", "State: open", "People on the list: 1. Answered: 0",
			"Björn Karlsson: no answer recorded. App message: handed on, not known whether it arrived. SMS: not sent, the limit is reached",
			"It is unknown whether anybody has seen the alert", "It is not recorded that anybody is with you", "It is not recorded that anybody has called 112"}},
		"answered":       {answered, []string{"Answered: 1", "Björn Karlsson is on the way", "2026-12-31 08:02 UTC", "said that they had called 112"}},
		"reached nobody": {strings.Replace(openAlert, `"reachedNobody":false`, `"reachedNobody":true`, 1), []string{"No message could be handed on", "Call somebody yourself"}},
		"new codes": {strings.NewReplacer(`"push":"submitted"`, `"push":"teleported"`, `"state":"alerting"`, `"state":"paused"`).Replace(openAlert),
			[]string{"State: paused", "App message: not known"}},
		"check-in runs": {`{"incidentGuid":"` + otherGUID + `","isDrill":true,"state":"waiting","checkInDueAtUtc":"2026-12-31T09:00:00Z","deliveries":[]}`,
			[]string{"a drill", "waiting for your check-in", "2026-12-31 09:00 UTC"}},
		"people left out": {`{"incidentGuid":"` + otherGUID + `","state":"alerting"}`, []string{"not known whether it is a drill", "Who is on the list is unknown."}},
		"none open":       {`{"incidentGuid":null,"asOfUtc":"2026-12-31T08:01:00Z"}`, []string{"No open alert of yours is recorded", "Whether anybody needs help is unknown"}},
	} {
		t.Run(name, func(t *testing.T) {
			run := runSafety(t, "table", map[string]safetyReply{route: {200, tc.body}}, "my-alert")
			if run.err != nil {
				t.Fatal(run.err)
			}
			wantSafetyText(t, run.stdout, append(tc.wants, "In an emergency call 112")...)
			noClearance(t, run.stdout)
			for _, claim := range []string{"delivered", "received"} {
				if strings.Contains(run.stdout, claim) {
					t.Errorf("output claims %q:\n%s", claim, run.stdout)
				}
			}
		})
	}
}
