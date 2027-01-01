package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
)

const (
	peopleTestCheckin = "708be9c7-a5f4-430f-ae7e-e010c7779a68"
	peopleTestOwner   = "fb4bde96-2cdd-4599-9dd0-43280cb65406"
	peopleTestPrimary = "11111111-1111-4111-8111-111111111111"
	peopleTestBackup  = "22222222-2222-4222-8222-222222222222"
)

type peopleFactory = func() (*client.APIClient, error)

// newPeopleTestClient is the shared test server with a signed-in person instead of an API key.
func newPeopleTestClient(t *testing.T, handler http.HandlerFunc) peopleFactory {
	t.Helper()
	factory := newJournalImagesTestClient(t, handler)
	token, err := auth.LoadToken()
	if err != nil || token == nil {
		t.Fatalf("test token: %v", err)
	}
	token.AuthMethod = "login"
	if err := auth.SaveToken(token); err != nil {
		t.Fatal(err)
	}
	return factory
}

func runPeople(t *testing.T, build func(peopleFactory, *string) *cobra.Command, factory peopleFactory, in string, args ...string) (string, string, error) {
	t.Helper()
	format := "table"
	cmd := build(factory, &format)
	var out, errOut bytes.Buffer
	cmd.SetIn(strings.NewReader(in))
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), errOut.String(), err
}

func checkinFixture(state string) map[string]any {
	return map[string]any{
		"checkinGuid": peopleTestCheckin, "ownerGuid": peopleTestOwner, "ownerName": "Anna\x1b[31m", "dueAtUtc": "2027-01-01T12:30:00Z",
		"state": state, "isOwner": true, "canAcknowledge": false, "contactGuids": []string{peopleTestPrimary, peopleTestBackup},
	}
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func TestCheckinStartSendsOneConsentedTimer(t *testing.T) {
	for _, given := range []string{"", peopleTestCheckin} {
		count, sent := 0, ""
		factory := newPeopleTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			count++
			if r.Method != "POST" || r.URL.RequestURI() != "/api/people/checkins" {
				t.Errorf("wrong request %s %s", r.Method, r.URL)
			}
			var b struct {
				CheckinGuid  string
				Minutes      int
				ContactGuids []string
				Consent      bool
			}
			if json.NewDecoder(r.Body).Decode(&b) != nil || b.Minutes != 30 || !b.Consent ||
				strings.Join(b.ContactGuids, " ") != peopleTestPrimary+" "+peopleTestBackup {
				t.Errorf("unexpected body %+v", b)
			}
			sent = b.CheckinGuid
			result := checkinFixture("scheduled")
			result["checkinGuid"] = sent
			reply(w, http.StatusOK, result)
		})
		args := []string{"start", "--minutes", "30", "--primary", peopleTestPrimary, "--backup", peopleTestBackup, "--consent"}
		if given != "" {
			args = append(args, "--checkin-guid", given)
		}
		out, notes, err := runPeople(t, newCheckinCommand, factory, "", args...)
		if err != nil || count != 1 {
			t.Fatalf("count=%d err=%v", count, err)
		}
		if !regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$").MatchString(sent) || given != "" && sent != given {
			t.Errorf("unexpected GUID %q", sent)
		}
		if !strings.Contains(out, sent) || strings.Contains(out, "\x1b") || !strings.Contains(notes, "does not promise rescue") ||
			!strings.Contains(notes, "/people?checkin="+sent) {
			t.Errorf("incomplete output %q %q", out, notes)
		}
	}
}

func TestCheckinStartFailureKeepsTheGUIDForARepeat(t *testing.T) {
	for name, status := range map[string]int{"server error": 500, "forbidden": 403, "other check-in": 200} {
		t.Run(name, func(t *testing.T) {
			count, sent := 0, ""
			factory := newPeopleTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/people/checkins" {
					return
				}
				count++
				var b struct{ CheckinGuid string }
				_ = json.NewDecoder(r.Body).Decode(&b)
				sent = b.CheckinGuid
				reply(w, status, checkinFixture("scheduled"))
			})
			out, _, err := runPeople(t, newCheckinCommand, factory, "", "start", "--primary", peopleTestPrimary, "--backup", peopleTestBackup, "--consent")
			if err == nil || count != 1 || out != "" || sent == "" || !strings.Contains(err.Error(), "--checkin-guid "+sent) {
				t.Fatalf("count=%d out=%q err=%v", count, out, err)
			}
		})
	}
}

func TestCheckinChangesNeedAMatchingReceipt(t *testing.T) {
	for _, tc := range []struct {
		verb, state string
		ok          bool
	}{
		{"ok", "ok", true}, {"cancel", "cancelled", true}, {"acknowledge", "acknowledged", true},
		{"ok", "escalated", false}, {"acknowledge", "exhausted", false},
	} {
		factory := newPeopleTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if r.Method != "POST" || r.URL.RequestURI() != "/api/people/checkins/"+peopleTestCheckin+"/"+tc.verb || len(body) != 0 {
				t.Errorf("wrong request %s %s %q", r.Method, r.URL, body)
			}
			reply(w, http.StatusOK, checkinFixture(tc.state))
		})
		out, _, err := runPeople(t, newCheckinCommand, factory, "", tc.verb, peopleTestCheckin)
		if (err == nil) != tc.ok || (out != "") != tc.ok {
			t.Errorf("%s with state %s: out=%q err=%v", tc.verb, tc.state, out, err)
		}
	}
}

func TestPeopleReads(t *testing.T) {
	alert := checkinFixture("escalated")
	alert["isOwner"], alert["canAcknowledge"] = false, true
	delete(alert, "contactGuids")
	draft := map[string]any{"draftGuid": peopleTestCheckin, "title": "Dæla", "content": "Skref 1\nSkref 2\x1b[2J", "expiresAtUtc": "2027-01-08T00:00:00Z"}
	for name, tc := range map[string]struct {
		build func(peopleFactory, *string) *cobra.Command
		args  []string
		uri   string
		body  any
		want  []string
	}{
		"contacts":     {newCheckinCommand, []string{"contacts", "--search", " anna b "}, "/contacts?search=anna+b", []any{map[string]any{"userGuid": peopleTestPrimary, "name": "Anna"}}, []string{peopleTestPrimary, "Anna"}},
		"no contacts":  {newCheckinCommand, []string{"contacts"}, "/contacts", []any{}, []string{"No colleagues found."}},
		"own check-in": {newCheckinCommand, []string{"list"}, "/checkins", []any{checkinFixture("exhausted")}, []string{"exhausted", "ok, cancel"}},
		"alert":        {newCheckinCommand, []string{"list"}, "/checkins", []any{alert}, []string{"escalated", "  acknowledge"}},
		"finished":     {newCheckinCommand, []string{"list"}, "/checkins", []any{checkinFixture("cancelled")}, []string{"cancelled"}},
		"no check-ins": {newCheckinCommand, []string{"list"}, "/checkins", []any{}, []string{"No check-ins."}},
		"own data":     {newMeCommand, []string{"data"}, "/me/data", map[string]any{"userGuid": peopleTestOwner, "items": []any{map[string]any{"category": "Nafn", "values": []string{"Anna", "A.B."}, "audience": "Þú"}, map[string]any{"category": "Sími", "values": []string{}, "audience": "Þú"}}}, []string{"Nafn", "A.B.", "—", "Þú"}},
		"stored draft": {newInterviewCommand, []string{"get", peopleTestCheckin}, "/interview/" + peopleTestCheckin, draft, []string{"Dæla", "Skref 1\nSkref 2", "2027-01-08"}},
	} {
		t.Run(name, func(t *testing.T) {
			factory := newPeopleTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				got := strings.ReplaceAll(r.URL.RequestURI(), "%20", "+")
				if r.Method != "GET" || got != "/api/people"+tc.uri || r.Header.Get("X-Tenant-Guid") == "" {
					t.Errorf("wrong request %s %s", r.Method, got)
				}
				reply(w, http.StatusOK, tc.body)
			})
			out, _, err := runPeople(t, tc.build, factory, "", tc.args...)
			if err != nil || strings.Contains(out, "\x1b") {
				t.Fatalf("out=%q err=%v", out, err)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in %q", want, out)
				}
			}
			if name == "finished" && strings.Contains(out, "ok, cancel") {
				t.Error("offered to stop a finished check-in")
			}
		})
	}
}

func TestPeopleReadsRejectUnexpectedReplies(t *testing.T) {
	for _, tc := range []struct {
		build func(peopleFactory, *string) *cobra.Command
		args  []string
		body  string
	}{
		{newCheckinCommand, []string{"list"}, "null"},
		{newCheckinCommand, []string{"list"}, `[{"state":"scheduled"}]`},
		{newCheckinCommand, []string{"contacts"}, `[{"userGuid":"7","name":"Anna"}]`},
		{newMeCommand, []string{"data"}, "{}"},
		{newInterviewCommand, []string{"get", peopleTestCheckin}, `{"draftGuid":"` + peopleTestOwner + `","title":"a","content":"b","expiresAtUtc":"2027-01-08T00:00:00Z"}`},
	} {
		factory := newPeopleTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, tc.body)
		})
		if out, _, err := runPeople(t, tc.build, factory, "", tc.args...); err == nil || out != "" {
			t.Errorf("%v accepted %s: %q", tc.args, tc.body, out)
		}
	}
}

func TestInterviewAsksAgainAndSavesOnlyAfterYes(t *testing.T) {
	long := strings.Repeat("🚀", 91) // 182 UTF-16 units
	answers := long + "\nDæla\n\nSkref 1\n\nSkref 2\n.\n.\nLoft\n.\nÞrýstingur\n.\n"
	// The blank line before "Skref 1" belongs to the steps and is trimmed. The lone "." is an empty answer.
	for _, last := range []string{"yes\n", "YES", "no\n", ""} {
		count := 0
		factory := newPeopleTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			count++
			var b map[string]any
			if r.Method != "POST" || r.URL.RequestURI() != "/api/people/interview" || json.NewDecoder(r.Body).Decode(&b) != nil || len(b) != 5 ||
				b["title"] != "Dæla" || b["steps"] != "Skref 1\n\nSkref 2" || b["pitfalls"] != "Loft" || b["verification"] != "Þrýstingur" || b["consent"] != true {
				t.Errorf("unexpected interview %s %v", r.URL, b)
			}
			reply(w, http.StatusOK, map[string]any{"draftGuid": peopleTestCheckin, "title": "Dæla", "content": "Skref", "expiresAtUtc": "2027-01-08T00:00:00Z"})
		})
		out, notes, err := runPeople(t, newInterviewCommand, factory, answers+last, "start")
		saved := strings.EqualFold(strings.TrimSpace(last), "yes")
		if (err == nil) != saved || (count == 1) != saved || (out != "") != saved {
			t.Fatalf("answer %q: count=%d out=%q err=%v", last, count, out, err)
		}
		if !strings.Contains(notes, "182 characters") || !strings.Contains(notes, "Please write an answer.") ||
			strings.Contains(notes, "https://localhost:3000/people?draft="+peopleTestCheckin) != saved {
			t.Errorf("unexpected prompts %q", notes)
		}
	}
}

func TestPeopleCommandsRefuseAPIKeysWithoutARequest(t *testing.T) {
	for _, tc := range []struct {
		build func(peopleFactory, *string) *cobra.Command
		args  []string
	}{
		{newCheckinCommand, []string{"list"}}, {newCheckinCommand, []string{"contacts"}}, {newCheckinCommand, []string{"ok", peopleTestCheckin}},
		{newCheckinCommand, []string{"start", "--primary", peopleTestPrimary, "--backup", peopleTestBackup, "--consent"}},
		{newMeCommand, []string{"data"}}, {newInterviewCommand, []string{"start"}}, {newInterviewCommand, []string{"get", peopleTestCheckin}},
	} {
		factory := newJournalImagesTestClient(t, func(http.ResponseWriter, *http.Request) { t.Error("sent a request") })
		if _, notes, err := runPeople(t, tc.build, factory, "", tc.args...); err == nil || !strings.Contains(err.Error(), "sign in as yourself") || notes != "" {
			t.Errorf("%v: notes=%q err=%v", tc.args, notes, err)
		}
	}
}

func TestPeopleChecksBeforeAccess(t *testing.T) {
	start := []string{"start", "--primary", peopleTestPrimary, "--backup", peopleTestBackup}
	for _, args := range [][]string{
		start,
		append(start[:len(start):len(start)], "--consent", "--minutes", "0"),
		append(start[:len(start):len(start)], "--consent", "--minutes", "1441"),
		append(start[:len(start):len(start)], "--consent", "--checkin-guid", "7"),
		{"start", "--primary", peopleTestPrimary, "--consent"},
		{"start", "--primary", peopleTestPrimary, "--backup", peopleTestPrimary, "--consent"},
		{"ok", "7"}, {"cancel"}, {"acknowledge", "00000000-0000-0000-0000-000000000000"},
	} {
		if _, _, err := runPeople(t, newCheckinCommand, func() (*client.APIClient, error) { t.Fatal("called factory"); return nil, nil }, "", args...); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestInterviewHasNoApproveCommand(t *testing.T) {
	format := "table"
	for _, sub := range newInterviewCommand(nil, &format).Commands() {
		if name := sub.Name(); name != "start" && name != "get" {
			t.Errorf("unexpected interview command %q", name)
		}
	}
}
