package registry

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
)

const (
	limitsRevision = "d1111111-1111-4111-8111-111111111111"
	savedRevision  = "e1111111-1111-4111-8111-111111111111"

	openWatch = `{"asOfUtc":"2026-12-31T08:30:00Z","workPermitGuid":"` + permitGUID + `","permitStatus":"active","expiresAt":"2026-12-31T16:00:00Z","sessionGuid":"` + stopGUID + `","attendantGuid":"` + otherGUID + `","attendantName":"Anna Jónsdóttir","attendantSince":"2026-12-31T08:00:00Z","startedAt":"2026-12-31T08:00:00Z","ended":false,"lastEventGuid":"` + savedRevision + `","lastEventAt":"2026-12-31T08:20:00Z","lastEventTimeAdjusted":false,"inside":2,"countKnown":true,"people":[{"entryEventGuid":"` + savedRevision + `","personGuid":"` + otherGUID + `","name":"Karl Ólafsson","since":"2026-12-31T08:10:00Z","maybeOut":false}],"unnamed":1,"namesHidden":false,"takeOver":null,"outsideRescuer":"Slökkvilið","checkIntervalMinutes":15,"airMaxAgeMinutes":60,"limitsRevision":"` + limitsRevision + `","nextCheckAt":"2026-12-31T08:35:00Z","checkDue":false,"lastCheck":"answered","lastCheckAt":"2026-12-31T08:20:00Z","lastContactAt":"2026-12-31T08:20:00Z","air":{"meterName":"Meter 7","height":"2 m","reading":"O2 20.9 %","measuredAt":"2026-12-31T08:05:00Z","expiresAt":"2026-12-31T09:05:00Z","ageMinutes":25,"measuredBy":"Anna Jónsdóttir"},"airState":"recorded","allOutAt":null,"helpAt":null,"expiredWithPeopleInside":false,"insideWithoutActivePermit":false,"attendantMustStayOutside":true,"missing":[]}`

	noWatch = `{"asOfUtc":"2026-12-31T08:30:00Z","workPermitGuid":"` + permitGUID + `","permitStatus":"draft","sessionGuid":null,"attendantGuid":null,"attendantName":null,"ended":false,"lastEventGuid":null,"lastEventAt":null,"inside":0,"countKnown":false,"people":[],"unnamed":0,"namesHidden":false,"takeOver":null,"checkIntervalMinutes":null,"airMaxAgeMinutes":null,"limitsRevision":null,"nextCheckAt":null,"checkDue":false,"air":null,"airState":"unknown","allOutAt":null,"helpAt":null,"missing":["activePermit","attendant","airUnknown"]}`

	spaceWatch  = `{"workPermitGuid":"` + permitGUID + `","title":"Clean Tank 4","location":"Tank 4","inside":2,"countKnown":true,"lastEventAt":"2026-12-31T08:20:00Z","nextCheckAt":"2026-12-31T08:35:00Z","checkDue":true,"attendantName":"Anna Jónsdóttir","namesHidden":false}`
	openWatches = `{"asOfUtc":"2026-12-31T08:30:00Z","items":[` + spaceWatch + `],"hasMore":true}`
)

func readEntryWatch(t *testing.T, body string) safetyRun {
	t.Helper()
	read := safetyReads["entry-watch"]
	return runSafety(t, "table", map[string]safetyReply{read.route: {200, body}}, append([]string{"entry-watch"}, read.args...)...)
}

func TestSafetyEntryWatchTiesTheNumberToItsTime(t *testing.T) {
	run := readEntryWatch(t, openWatch)
	if run.err != nil {
		t.Fatal(run.err)
	}
	wantSafetyText(t, run.stdout,
		"Last recorded number inside: 2, ", "2026-12-31 08:20 UTC", "That is not a count from now. Check on site.",
		"On duty: Anna Jónsdóttir", "Rescuer outside: Slökkvilið", "Karl Ólafsson, counted in ", "At least 1 without a name",
		"O2 20.9 % at 2 m, meter Meter 7", "25 minutes old", "not a judgement of the air",
		"Limits of this watch: contact every 15 minutes, air reading at most 60 minutes old", "Revision on the permit: "+limitsRevision,
		"This is never a permission to go in.", "done by the person at the opening, in the app")
	noClearance(t, run.stdout)
}

func TestSafetyEntryWatchSaysUnknownAsUnknown(t *testing.T) {
	change := func(pairs ...string) string { return strings.NewReplacer(pairs...).Replace(openWatch) }
	for name, tc := range map[string]struct {
		body  string
		wants []string
		never string
	}{
		"no watch": {noWatch, []string{"No watch is recorded on this permit. Whether anybody is inside is unknown. Check on site.",
			"Air: unknown. No reading is recorded.", "Limits: not set", "safety entry-limits-set", "- the permit is not in force", "- the air is unknown"}, "number inside"},
		"watch ended": {change(`"ended":false`, `"ended":true`, `"countKnown":true`, `"countKnown":false`, `"inside":2`, `"inside":0`, `"airState":"recorded"`, `"airState":"staleUnknown"`),
			[]string{"The last watch ended, last event ", "Whether anybody is inside is unknown. Check on site.", "Limits for the next watch", "Air: unknown now."}, "number inside"},
		"count unknown": {change(`"countKnown":true`, `"countKnown":false`, `"missing":[]`, `"missing":["count"]`),
			[]string{"How many are inside is unknown. Last recorded number: 2", "- the number inside is unknown"}, "number inside:"},
		"count unknown at nought": {change(`"countKnown":true`, `"countKnown":false`, `"inside":2`, `"inside":0`, `"missing":[]`, `"missing":["count"]`),
			[]string{"How many are inside is unknown. Last recorded number: 0"}, "number inside:"},
		"old air": {change(`"airState":"recorded"`, `"airState":"staleUnknown"`, `"missing":[]`, `"missing":["airUnknown"]`),
			[]string{"Air: unknown now. The last reading is too old"}, "not a judgement"},
		"new air state": {change(`"airState":"recorded"`, `"airState":"fine"`), []string{"Air: unknown now."}, "fine"},
		"names hidden": {change(`"namesHidden":false`, `"namesHidden":true`, `"name":"Karl Ólafsson"`, `"name":null`, `"attendantName":"Anna Jónsdóttir"`, `"attendantName":null`),
			[]string{"The names of those inside are not shown.", "On duty: name not shown"}, "Karl"},
		"told to come out": {change(`"allOutAt":null`, `"allOutAt":"2026-12-31T08:25:00Z"`, `"missing":[]`, `"missing":["allOut"]`),
			[]string{"Everybody was told to come out. That does not say that they are out"}, "everybody came out"},
		"help and late contact": {change(`"helpAt":null`, `"helpAt":"2026-12-31T08:25:00Z"`, `"checkDue":false`, `"checkDue":true`, `"missing":[]`, `"missing":["help","contactDue"]`),
			[]string{"The mark alerted nobody. In an emergency call 112.", "Contact is overdue"}, ""},
		"no permit in force": {change(`"insideWithoutActivePermit":false`, `"insideWithoutActivePermit":true`), []string{"The permit is not in force and somebody may be inside."}, ""},
		"watch taken over": {change(`"takeOver":null`, `"takeOver":{"at":"2026-12-31T08:12:00Z","previousInside":3,"declaredInside":2}`),
			[]string{"Watch taken over", "Number before: 3. Number from the new person: 2"}, ""},
		"clock corrected": {change(`"lastEventTimeAdjusted":false`, `"lastEventTimeAdjusted":true`), []string{"a corrected time"}, ""},
		"new code":        {change(`"missing":[]`, `"missing":["ladder"]`), []string{"- ladder"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			run := readEntryWatch(t, tc.body)
			if run.err != nil {
				t.Fatal(run.err)
			}
			wantSafetyText(t, run.stdout, append(tc.wants, "This is never a permission to go in.")...)
			if tc.never != "" && strings.Contains(run.stdout, tc.never) {
				t.Errorf("output has %q:\n%s", tc.never, run.stdout)
			}
			noClearance(t, run.stdout)
		})
	}
}

func TestSafetyEntryWatchRefusesAnUnclearAnswer(t *testing.T) {
	for name, pair := range map[string][2]string{
		"another permit":             {permitGUID, otherGUID},
		"watch left out":             {`"sessionGuid":"` + stopGUID + `",`, ``},
		"ended left out":             {`"ended":false,`, ``},
		"number left out":            {`"inside":2,`, ``},
		"number below nought":        {`"inside":2`, `"inside":-1`},
		"certainty left out":         {`"countKnown":true,`, ``},
		"gaps left out":              {`,"missing":[]`, ``},
		"certain without a watch":    {`"sessionGuid":"` + stopGUID + `"`, `"sessionGuid":null`},
		"certain after it ended":     {`"ended":false`, `"ended":true`},
		"certain and missing number": {`"missing":[]`, `"missing":["count"]`},
		"no time":                    {`"lastEventAt":"2026-12-31T08:20:00Z"`, `"lastEventAt":null`},
	} {
		body := strings.Replace(openWatch, pair[0], pair[1], 1)
		if body == openWatch {
			t.Fatalf("%s: the sample was not changed", name)
		}
		if run := readEntryWatch(t, body); run.err == nil || run.stdout != "" {
			t.Errorf("%s: err = %v, output:\n%s", name, run.err, run.stdout)
		}
	}
}

func TestSafetyEntryWatchesAreNeverACountFromNow(t *testing.T) {
	read := func(body string, args ...string) safetyRun {
		page := "1"
		if len(args) == 2 {
			page = args[1]
		}
		route := "GET /api/workpermit/entry/spaces?page=" + page
		return runSafety(t, "table", map[string]safetyReply{route: {200, body}}, append([]string{"entry-watches"}, args...)...)
	}
	unsure := strings.NewReplacer(`"countKnown":true`, `"countKnown":false`, `"inside":2`, `"inside":0`,
		`"attendantName":"Anna Jónsdóttir"`, `"attendantName":null`, `"nextCheckAt":"2026-12-31T08:35:00Z"`, `"nextCheckAt":null`,
		`"checkDue":true`, `"checkDue":false`).Replace(spaceWatch)
	run := read(`{"items":[` + spaceWatch + `,` + unsure + `],"hasMore":true}`)
	if run.err != nil {
		t.Fatal(run.err)
	}
	wantSafetyText(t, run.stdout, "Open watches on page 1: 2", "Clean Tank 4, Tank 4", permitGUID, "Last recorded number inside: 2, ", "2026-12-31 08:20 UTC",
		"Contact is overdue", "How many are inside is unknown. Last recorded number: 0", "On duty: name not shown", "Next contact: none set",
		"There are more watches on the next page.", "Every number is from its last event, not from now. Check on site.")
	noClearance(t, run.stdout)

	run = read(`{"items":[],"hasMore":false}`, "--page", "3")
	if run.err != nil {
		t.Fatal(run.err)
	}
	wantSafetyText(t, run.stdout, "No open watch is recorded on page 3. Whether anybody is inside is unknown. Check on site.")
	noClearance(t, run.stdout)

	for name, body := range map[string]string{
		"list null":           `{"items":null,"hasMore":false}`,
		"more left out":       `{"items":[]}`,
		"no permit GUID":      `{"items":[` + strings.Replace(spaceWatch, permitGUID, emptyUUIDValue, 1) + `],"hasMore":false}`,
		"number left out":     `{"items":[` + strings.Replace(spaceWatch, `"inside":2,`, ``, 1) + `],"hasMore":false}`,
		"certainty left out":  `{"items":[` + strings.Replace(spaceWatch, `"countKnown":true,`, ``, 1) + `],"hasMore":false}`,
		"time cannot be read": `{"items":[` + strings.Replace(spaceWatch, "2026-12-31T08:20:00Z", "today", 1) + `],"hasMore":false}`,
	} {
		if run := read(body); run.err == nil || run.stdout != "" {
			t.Errorf("%s: err = %v, output:\n%s", name, run.err, run.stdout)
		}
	}
}

const limitsRoute = "PUT /api/workpermit/by-guid/" + permitGUID + "/entry/limits"

func saveLimits(t *testing.T, format string, reply safetyReply, extra ...string) safetyRun {
	t.Helper()
	return runSafety(t, format, map[string]safetyReply{limitsRoute: reply},
		append([]string{"entry-limits-set", "--permit", permitGUID, "--check-minutes", "15", "--air-minutes", "60"}, extra...)...)
}

func TestSafetyEntryLimitsAreSavedWithTheRevision(t *testing.T) {
	saved := safetyReply{200, `{"asOfUtc":"2026-12-31T08:30:00Z","checkIntervalMinutes":15,"airMaxAgeMinutes":60,"revision":"` + savedRevision + `"}`}
	for name, tc := range map[string]struct {
		extra []string
		want  map[string]any
	}{
		"first time": {nil, map[string]any{"checkIntervalMinutes": 15.0, "airMaxAgeMinutes": 60.0}},
		"change": {[]string{"--revision", limitsRevision},
			map[string]any{"checkIntervalMinutes": 15.0, "airMaxAgeMinutes": 60.0, "revision": limitsRevision}},
	} {
		t.Run(name, func(t *testing.T) {
			run := saveLimits(t, "table", saved, tc.extra...)
			if run.err != nil {
				t.Fatal(run.err)
			}
			if got := run.lines(); !slices.Equal(got, []string{limitsRoute}) {
				t.Fatalf("requests = %v", got)
			}
			var sent map[string]any
			if err := json.Unmarshal([]byte(run.requests[0].body), &sent); err != nil || !maps.Equal(sent, tc.want) {
				t.Fatalf("body = %s, err = %v", run.requests[0].body, err)
			}
			wantSafetyText(t, run.stdout, "Saved: contact every 15 minutes, air reading at most 60 minutes old.", "Revision: "+savedRevision,
				"A watch that is open keeps its own.")
			noClearance(t, run.stdout)
		})
	}
}

func TestSafetyEntryLimitsNeverGuessWhetherTheyWereSaved(t *testing.T) {
	const refused, unknown = "the limits were not saved", "not known whether the limits were saved"
	for name, tc := range map[string]struct {
		reply safetyReply
		want  string
	}{
		"changed by somebody": {safetyReply{409, `{"code":"changed"}`}, refused},
		"not accepted":        {safetyReply{400, `{"code":"invalid_entry_limits"}`}, refused},
		"denied":              {safetyReply{403, `{"code":"no_permission"}`}, refused},
		"not found":           {safetyReply{404, `{"code":"not_found"}`}, refused},
		"server error":        {safetyReply{500, `{}`}, unknown},
		"no body":             {safetyReply{200, ``}, unknown},
		"null":                {safetyReply{200, `null`}, unknown},
		"other numbers":       {safetyReply{200, `{"checkIntervalMinutes":60,"airMaxAgeMinutes":15,"revision":"` + savedRevision + `"}`}, unknown},
		"no revision":         {safetyReply{200, `{"checkIntervalMinutes":15,"airMaxAgeMinutes":60}`}, unknown},
	} {
		for _, format := range []string{"table", "json"} {
			t.Run(name+"/"+format, func(t *testing.T) {
				run := saveLimits(t, format, tc.reply, "--revision", limitsRevision)
				if run.err == nil || !strings.Contains(run.err.Error(), tc.want) ||
					!strings.Contains(run.err.Error(), "safety entry-watch --permit "+permitGUID) {
					t.Fatalf("err = %v", run.err)
				}
				if run.stdout != "" || len(run.requests) != 1 {
					t.Fatalf("requests = %v, output:\n%s", run.lines(), run.stdout)
				}
			})
		}
	}
}
