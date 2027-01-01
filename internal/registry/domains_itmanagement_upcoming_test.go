package registry

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

// runITUpcoming runs the real command against a test server and returns its output and the queries sent.
func runITUpcoming(t *testing.T, format, response string, flags ...string) (string, []url.Values, error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	var queries []url.Values
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/itmanagement/upcoming" {
			t.Errorf("wrong route: %s %s", r.Method, r.URL.Path)
		}
		queries = append(queries, r.URL.Query())
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "upcoming-test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logger), nil
	}
	command := buildActionCommand(findDomain("itmanagement"), itManagementAction(t, "upcoming"), factory, logger, &format, nil)
	command.SilenceUsage, command.SilenceErrors = true, true
	command.SetArgs(flags)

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
	return string(printed), queries, runErr
}

func TestITUpcomingSendsGroupAndPeriodInUTC(t *testing.T) {
	_, queries, err := runITUpcoming(t, "table", `{"items":[],"sources":[]}`,
		"--group", "certificates", "--from", "2027-02-01", "--to", "2027-03-01T02:00:00+02:00")
	if err != nil {
		t.Fatal(err)
	}
	want := url.Values{"group": {"certificates"}, "fromUtc": {"2027-02-01T00:00:00Z"}, "toUtc": {"2027-03-01T00:00:00Z"}}
	if len(queries) != 1 || queries[0].Encode() != want.Encode() {
		t.Fatalf("queries = %v, want %v", queries, want)
	}

	_, queries, err = runITUpcoming(t, "table", `{"items":[],"sources":[]}`)
	if err != nil || len(queries) != 1 || len(queries[0]) != 0 {
		t.Fatalf("no flags must send no filters: %v, %v", queries, err)
	}
}

func TestITUpcomingRejectsBadInputBeforeARequest(t *testing.T) {
	for name, flags := range map[string][]string{
		"unknown group":   {"--group", "servers"},
		"no timezone":     {"--from", "2027-02-01T08:00:00"},
		"not a date":      {"--to", "february"},
		"empty date":      {"--from", ""},
		"reversed period": {"--from", "2027-03-01", "--to", "2027-02-01"},
		"empty period":    {"--from", "2027-02-01", "--to", "2027-02-01"},
	} {
		t.Run(name, func(t *testing.T) {
			_, queries, err := runITUpcoming(t, "table", `{}`, flags...)
			if err == nil || len(queries) != 0 {
				t.Fatalf("error = %v, requests = %d; want an error and no request", err, len(queries))
			}
		})
	}
}

const itUpcomingMixed = `{"items":[
 {"kind":"certificate","state":"planned","name":"web-cert","systemName":"vault-1","dueAtUtc":"2027-02-20T00:00:00Z","daysLeft":50,"consequence":"certificateExpires","action":"renew"},
 {"kind":"disk","state":"soon","name":"D:","systemName":"SQL-01","dueAtUtc":"2027-01-15T00:00:00Z","dueIsEstimated":true,"daysLeft":14,"consequence":"diskFull","action":"freeSpace","workorderGuid":"11111111-2222-3333-4444-555555555555","disk":{"suggestedFreeBytes":32212254720,"suggestedDaysGained":30}},
 {"kind":"backup","state":"now","name":"files\u001b[31m","systemName":"FS-01","dueAtUtc":"2027-01-01T00:00:00Z","daysLeft":0,"consequence":"backupFailed","action":"viewError","failureCode":"UserError\tX","lastSucceededAtUtc":"2026-12-28T03:00:00Z"}
 ],
 "unclearDisks":[{"name":"E:","systemName":"SQL-02","reason":"tooShortHistory"},{"name":"F:","systemName":"SQL-02","reason":"noRecentData"}],
 "sources":[{"name":"disks","state":"ready"},{"name":"certificates","state":"incomplete"},{"name":"backups","state":"unavailable"},{"name":"support","state":"somethingNew"}],
 "truncated":true}`

func TestITUpcomingTableShowsDateOrderConsequenceNextStepAndGaps(t *testing.T) {
	out, _, err := runITUpcoming(t, "table", itUpcomingMixed)
	if err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, row := range [][]string{
		{"2027-01-01", "now", "files", "FS-01", "Backup failed", "last good 2026-12-28", "Check the error"},
		{"~2027-01-15", "14", "D:", "SQL-01", "Disk fills up", "Free up 30.0 GB to gain 30 days (has a work order)"},
		{"2027-02-20", "50", "web-cert", "vault-1", "Certificate expires", "Renew it"},
	} {
		at := strings.Index(out, row[0])
		if at <= last {
			t.Fatalf("%s is missing or out of date order:\n%s", row[0], out)
		}
		last = at
		line, _, _ := strings.Cut(out[at:], "\n")
		for _, part := range row {
			if !strings.Contains(line, part) {
				t.Errorf("line %q lacks %q", line, part)
			}
		}
	}
	for _, text := range []string{
		"~ marks an estimated date", "The list was cut short",
		"SQL-02 E: - too little history to forecast", "SQL-02 F: - no recent data",
		"certificates: only partly read", "backups: could not be read right now", "support: somethingNew",
	} {
		if !strings.Contains(out, text) {
			t.Errorf("output lacks %q:\n%s", text, out)
		}
	}
	if strings.Contains(out, "disks: ") {
		t.Errorf("a source that was read must not be listed as a gap:\n%s", out)
	}
	if strings.ContainsAny(out, "\x1b\t") {
		t.Errorf("provider text must not reach the terminal as control characters: %q", out)
	}
}

func TestITUpcomingEmptyListStillNamesUnreadSources(t *testing.T) {
	out, _, err := runITUpcoming(t, "table", `{"items":[],"unclearDisks":[],"sources":[{"name":"disks","state":"needsIoT"},{"name":"certificates","state":"notCollected"},{"name":"backups","state":"noConnection"},{"name":"support","state":"ready"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Nothing found in the data that could be read", "Not fully read", "disks: needs the IoT Integration feature", "certificates: the data is not collected", "backups: no Azure connection is active"} {
		if !strings.Contains(out, text) {
			t.Errorf("output lacks %q:\n%s", text, out)
		}
	}

	out, _, err = runITUpcoming(t, "table", `{"items":[],"sources":[{"name":"disks","state":"ready"}]}`)
	if err != nil || strings.Contains(out, "Not fully read") {
		t.Errorf("every source was read, err %v:\n%s", err, out)
	}
	out, _, err = runITUpcoming(t, "table", `{}`)
	if err != nil || !strings.Contains(out, "did not say which sources") {
		t.Errorf("missing sources must not look like an all-clear, err %v:\n%s", err, out)
	}
}

func TestITUpcomingJSONKeepsTheWholeResponse(t *testing.T) {
	out, _, err := runITUpcoming(t, "json", itUpcomingMixed)
	if err != nil {
		t.Fatal(err)
	}
	var want, got bytes.Buffer
	if err := json.Compact(&want, []byte(itUpcomingMixed)); err != nil {
		t.Fatal(err)
	}
	if err := json.Compact(&got, []byte(out)); err != nil {
		t.Fatalf("stdout is not one JSON value: %v\n%s", err, out)
	}
	if got.String() != want.String() {
		t.Errorf("JSON output changed the response:\n%s", out)
	}
}

// Every code in ITUpcomingModels.cs must be explained, and a passed date must not be claimed from an estimate.
func TestITUpcomingTexts(t *testing.T) {
	for _, code := range []string{"diskFull", "suddenGrowth", "certificateExpires", "secretExpires", "renewsItself", "renewalStarted",
		"renewalFailed", "azureConnectionStops", "backupFailed", "backupEmpty", "noSecurityUpdates"} {
		if itConsequences[code][0] == "" || itConsequences[code][1] == "" {
			t.Errorf("consequence %q has no text", code)
		}
	}
	for _, code := range []string{"freeSpace", "investigate", "renew", "view", "viewError", "plan"} {
		if itNextSteps[code] == "" {
			t.Errorf("action %q has no text", code)
		}
	}
	for _, test := range []struct {
		item itUpcomingItem
		want string
	}{
		{itUpcomingItem{State: "now", Consequence: "certificateExpires"}, "Certificate has expired"},
		{itUpcomingItem{State: "now", DueIsEstimated: true, Consequence: "certificateExpires"}, "Certificate expires"},
		{itUpcomingItem{State: "now", Kind: "backup", Consequence: "backupEmpty"}, "Backup saved no data, no recent good backup known"},
		{itUpcomingItem{Consequence: "newCode"}, "newCode"},
	} {
		if got := test.item.consequenceText(); got != test.want {
			t.Errorf("consequence = %q, want %q", got, test.want)
		}
	}
}
