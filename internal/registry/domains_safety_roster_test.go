package registry

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	rosterAssetGUID = "d981fe84-2612-4821-8040-6080205b0efe"
	rosterHead      = `{"assetGuid":"` + rosterAssetGUID + `","assetName":"Conveyor 3",`
	rosterAnna      = `{"entryGuid":"11111111-1111-4111-8111-111111111111","revision":"21111111-1111-4111-8111-111111111111","name":"Anna Jónsdóttir with a name longer than the sixty characters a table keeps","joinedAtUtc":"2026-12-31T08:15:00Z","mine":true,"state":"registered","reviewRequestedBy":null}`
	rosterReviewed  = `{"entryGuid":"31111111-1111-4111-8111-111111111111","revision":"41111111-1111-4111-8111-111111111111","name":"Björn Karlsson","joinedAtUtc":"2026-12-30T22:05:00","mine":false,"state":"unknown","reviewRequestedBy":"Karl Ólafsson"}`
	rosterNameless  = `{"entryGuid":"51111111-1111-4111-8111-111111111111","revision":"61111111-1111-4111-8111-111111111111","name":null,"joinedAtUtc":"0001-01-01T00:00:00","mine":false,"state":"unknown","reviewRequestedBy":null}`
)

func runRoster(t *testing.T, format string, status int, body string, args ...string) (stdout, exportDir string, requests []string, err error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	if saveErr := auth.SaveToken(&auth.TokenData{
		APIOrigin: server.URL, AccessToken: "roster-token", ExpiresAt: time.Now().Add(time.Hour),
		TenantGUID: "55555555-5555-4555-8555-555555555555",
	}); saveErr != nil {
		t.Fatal(saveErr)
	}
	logger := logging.New(logging.LevelError)
	api := client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logger)
	exportDir = filepath.Join(home, "exports")
	command := buildDomainCommand(findDomain("safety"), func() (*client.APIClient, error) { return api, nil },
		logger, &format, &ExportConfig{Enabled: true, Dir: exportDir})
	command.SilenceErrors, command.SilenceUsage = true, true
	command.SetArgs(args)
	stdout = captureRegistryStdout(t, func() { err = command.Execute() })
	return stdout, exportDir, requests, err
}

func TestSafetyRosterShowsEveryNameTimeAndGap(t *testing.T) {
	body := rosterHead + `"state":"unknown","people":[` + rosterAnna + `,` + rosterReviewed + `,` + rosterNameless + `]}`
	for name, heading := range map[string]string{
		"people-on": "Open entries: 3",
		"blockers":  "Open entries to resolve before start or close: 3",
	} {
		t.Run(name, func(t *testing.T) {
			out, exportDir, requests, err := runRoster(t, "table", 200, body, name, "--asset", rosterAssetGUID)
			if err != nil {
				t.Fatal(err)
			}
			if len(requests) != 1 || requests[0] != "GET /api/safety/"+name+"/"+rosterAssetGUID {
				t.Fatalf("requests = %v", requests)
			}
			for _, want := range []string{
				"Conveyor 3", heading,
				"Anna Jónsdóttir with a name longer than the sixty characters a table keeps (you), registered ", "2026-12-31 08:15 UTC",
				"Björn Karlsson, registered ", "2026-12-30 22:05 UTC", "Unknown: removal review requested by Karl Ólafsson",
				"Name not recorded, time not recorded. Unknown: name missing, time missing",
				"Some entries are uncertain. Check on site.",
				"It does not show who is there now.",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("output lacks %q:\n%s", want, out)
				}
			}
			if _, statErr := os.Stat(exportDir); !os.IsNotExist(statErr) {
				t.Error("names were written to the export directory")
			}
		})
	}
}

func TestSafetyRosterEmptyNeverSoundsLikeClearance(t *testing.T) {
	for _, name := range []string{"people-on", "blockers"} {
		out, _, _, err := runRoster(t, "table", 200, rosterHead+`"state":"empty","people":[]}`, name, "--asset", rosterAssetGUID)
		if err != nil || !strings.Contains(out, "No one has registered. Check on site.") {
			t.Fatalf("%s: err = %v, output:\n%s", name, err, out)
		}
		for _, claim := range []string{"safe", "clear", "no blockers", "ready", "isolated"} {
			if strings.Contains(strings.ToLower(out), claim) {
				t.Errorf("%s output claims %q:\n%s", name, claim, out)
			}
		}
	}
}

func TestSafetyRosterJSONKeepsTheServerFields(t *testing.T) {
	out, _, _, err := runRoster(t, "json", 200, rosterHead+`"state":"registered","people":[`+rosterAnna+`]}`, "people-on", "--asset", rosterAssetGUID)
	if err != nil || !strings.Contains(out, `"revision": "21111111-1111-4111-8111-111111111111"`) || !strings.Contains(out, `"state": "registered"`) {
		t.Fatalf("err = %v, output:\n%s", err, out)
	}
}

func TestSafetyRosterFailsClosed(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
	}{
		"denied":             {403, `{}`},
		"not found":          {404, `{}`},
		"server error":       {500, `{}`},
		"empty object":       {200, `{}`},
		"null":               {200, `null`},
		"no body":            {200, ``},
		"not JSON":           {200, `<html></html>`},
		"people missing":     {200, rosterHead + `"state":"empty"}`},
		"people null":        {200, rosterHead + `"state":"empty","people":null}`},
		"other asset":        {200, `{"assetGuid":"11111111-1111-4111-8111-111111111111","assetName":"Pump","state":"empty","people":[]}`},
		"unknown but empty":  {200, rosterHead + `"state":"unknown","people":[]}`},
		"empty with people":  {200, rosterHead + `"state":"empty","people":[` + rosterAnna + `]}`},
		"hidden uncertainty": {200, rosterHead + `"state":"registered","people":[` + rosterReviewed + `]}`},
		"new person state":   {200, rosterHead + `"state":"registered","people":[` + strings.Replace(rosterAnna, `"registered"`, `"cleared"`, 1) + `]}`},
		"registered no time": {200, rosterHead + `"state":"registered","people":[` + strings.Replace(rosterAnna, "2026-12-31T08:15:00Z", "", 1) + `]}`},
	}
	for name, tc := range cases {
		for _, format := range []string{"table", "json"} {
			t.Run(name+"/"+format, func(t *testing.T) {
				out, _, _, err := runRoster(t, format, tc.status, tc.body, "people-on", "--asset", rosterAssetGUID)
				if err == nil || !strings.Contains(err.Error(), "unknown who is on the machine. Check on site") {
					t.Fatalf("err = %v", err)
				}
				if out != "" {
					t.Fatalf("a failed read printed:\n%s", out)
				}
			})
		}
	}
}

func TestSafetyRosterRejectsInputBeforeAnyRequest(t *testing.T) {
	for _, name := range []string{"people-on", "blockers"} {
		for _, args := range [][]string{
			{}, {"--asset", "21"}, {"--asset", ""}, {"--asset", emptyUUIDValue}, {rosterAssetGUID},
			{"--asset", rosterAssetGUID, "extra"}, {"--asset", rosterAssetGUID, "--sign-off"}, {"--asset", rosterAssetGUID, "--all"},
		} {
			_, _, requests, err := runRoster(t, "table", 200, `{}`, append([]string{name}, args...)...)
			if err == nil || len(requests) != 0 {
				t.Errorf("%s %v: err = %v, requests = %v", name, args, err, requests)
			}
		}
	}
}

func TestSafetyRosterEscapesTerminalControls(t *testing.T) {
	person := strings.Replace(rosterAnna, "Anna", `\u001b[2JAnna`, 1)
	out, _, _, err := runRoster(t, "table", 200, rosterHead+`"state":"registered","people":[`+person+`]}`, "people-on", "--asset", rosterAssetGUID)
	if err != nil || strings.Contains(out, "\x1b") || !strings.Contains(out, "Anna") {
		t.Fatalf("err = %v, output: %q", err, out)
	}
}

func TestSafetyRosterHelp(t *testing.T) {
	for name, want := range map[string]string{
		"people-on": "An empty list means no one has registered: check on site",
		"blockers":  "never a clearance",
	} {
		format := "table"
		command := buildDomainCommand(findDomain("safety"), nil, logging.New(logging.LevelError), &format, &ExportConfig{})
		var help strings.Builder
		command.SetOut(&help)
		command.SetArgs([]string{name, "--help"})
		if err := command.Execute(); err != nil {
			t.Fatal(err)
		}
		for _, part := range []string{want, "--asset", "Asset GUID", "Asset.View"} {
			if !strings.Contains(help.String(), part) {
				t.Errorf("%s help lacks %q:\n%s", name, part, help.String())
			}
		}
	}
}
