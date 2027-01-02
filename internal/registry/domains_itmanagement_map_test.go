package registry

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	mapWeb      = "aaaaaaaa-1111-4111-8111-111111111111"
	mapDB       = "bbbbbbbb-2222-4222-8222-222222222222"
	mapDNS      = "cccccccc-3333-4333-8333-333333333333"
	mapSwitch   = "dddddddd-4444-4444-8444-444444444444"
	mapProposal = "eeeeeeee-5555-4555-8555-555555555555"
	mapGroup    = "ffffffff-6666-4666-8666-666666666666"

	mapReply = `{"clientCount":12,"missingAgentCount":1,"truncated":true,"totalNodes":900,"canvasStateJson":"{}",
"nodes":[
 {"assetGuid":"` + mapWeb + `","name":"web\u001b[31m-01","liveStatus":"ok","badges":["dns","noAgent"]},
 {"assetGuid":"` + mapDB + `","name":"db-01","liveStatus":"critical","badges":[]},
 {"assetGuid":"` + mapDNS + `","name":"files-01","liveStatus":"ok","badges":["standby"]},
 {"assetGuid":"` + mapSwitch + `","name":"switch-01","isNetwork":true,"liveStatus":"noData","badges":["hiddenOrigin"]}],
"edges":[
 {"sourceAssetGuid":"` + mapDB + `","targetAssetGuid":"` + mapWeb + `","ports":["tcp/5432"],"evidence":{"kind":"measured","source":"agent","lastSeenAtUtc":"2026-12-30T10:20:00Z","daysSeen":4,"impactEligible":true}},
 {"sourceAssetGuid":"` + mapSwitch + `","targetAssetGuid":"` + mapWeb + `","ports":[],"evidence":{"kind":"guess","source":"ai"}},
 {"sourceAssetGuid":"` + mapSwitch + `","targetAssetGuid":"` + mapDB + `","ports":["tcp/9999"],"evidence":{"kind":"recorded","source":"assetDependency"}}],
"observedLinks":[{"sourceAssetGuid":"` + mapWeb + `","targetAssetGuid":"` + mapDNS + `","ports":["tcp/445"],"evidence":{"kind":"measured","source":"flow","daysSeen":1,"dormant":true,"hiddenOrigin":true}}],
"proposals":[{"proposalGuid":"` + mapProposal + `","sourceAssetGuid":"` + mapWeb + `","targetAssetGuid":"` + mapDNS + `","protocol":"tcp","destinationPort":8443,"status":"proposed"}],
"externals":[{"key":"ip:10.0.0.9@/subscriptions/secret-sub/vnet","assetGuid":"` + mapWeb + `","direction":"I","ports":["tcp/443"],"evidence":{"kind":"measured","source":"flow"}}],
"services":[{"groupGuid":"` + mapGroup + `","name":"Web shop","assetGuids":["` + mapWeb + `"]},
 {"groupGuid":null,"name":"$(reboot)","assetGuids":["` + mapDB + `"],"suggested":true}]}`
)

type mapRequest struct {
	line string
	body string
}

func runITMap(t *testing.T, format, reply string, args ...string) (string, []mapRequest, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	var requests []mapRequest
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, mapRequest{r.Method + " " + r.URL.RequestURI(), string(body)})
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "test-token", AuthMethod: "apikey", ExpiresAt: time.Now().Add(time.Hour), TenantGUID: "b966b8c7-04a4-45d4-aa51-519ecf2ef13a"}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{}, logger), nil
	}
	cmd := buildDomainCommand(findDomain("itmanagement"), factory, logger, &format, nil)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SetArgs(append([]string{"map"}, args...))
	err := cmd.Execute()
	return out.String(), requests, err
}

func wantText(t *testing.T, out string, want ...string) {
	t.Helper()
	// Columns are padded, so compare with single spaces.
	flat := strings.Join(strings.Fields(out), " ")
	for _, text := range want {
		if !strings.Contains(flat, text) {
			t.Errorf("output is missing %q:\n%s", text, out)
		}
	}
}

func TestITMapRequests(t *testing.T) {
	impact := `{"rootGuid":"` + mapDB + `","affectedAssets":[],"summary":{}}`
	decided := func(status string) string {
		return `{"proposalGuid":"` + mapProposal + `","status":"` + status + `"}`
	}
	const base = "/api/itmanagement/servicemap"
	for _, tc := range []struct {
		name, reply, line string
		body              map[string]any
		args              []string
	}{
		{"show", mapReply, "GET " + base + "?maxNodes=300&view=all&windowHours=24", nil, []string{"show"}},
		{"show focus", mapReply, "GET " + base + "?assetGuid=" + mapWeb + "&maxNodes=50&view=network&windowHours=168", nil,
			[]string{"show", "--view", "network", "--asset-guid", mapWeb, "--window-hours", "168", "--max-nodes", "50"}},
		{"links", mapReply, "GET " + base + "?assetGuid=" + mapWeb + "&maxNodes=300&view=all&windowHours=24", nil, []string{"links", mapWeb}},
		{"impact", impact, "GET " + base + "/impact/" + mapDB, nil, []string{"impact", mapDB}},
		{"confirm", decided("accepted"), "POST " + base + "/proposals/" + mapProposal + "/accept", nil, []string{"confirm", mapProposal, "--confirm"}},
		{"reject", decided("rejected"), "POST " + base + "/proposals/" + mapProposal + "/reject", map[string]any{"reasonCode": "temporary"},
			[]string{"reject", mapProposal, "--reason", "temporary", "--confirm"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, requests, err := runITMap(t, "table", tc.reply, tc.args...)
			if err != nil {
				t.Fatal(err)
			}
			if len(requests) != 1 || requests[0].line != tc.line {
				t.Fatalf("requests = %v, want %s", requests, tc.line)
			}
			var body map[string]any
			_ = json.Unmarshal([]byte(requests[0].body), &body)
			if len(body) != len(tc.body) || body["reasonCode"] != tc.body["reasonCode"] {
				t.Errorf("body = %v, want %v", body, tc.body)
			}
		})
	}
}

func TestITMapRefusesBadInputBeforeAnyRequest(t *testing.T) {
	for _, args := range [][]string{
		{"links"},
		{"links", "42"},
		{"impact", emptyUUIDValue},
		{"show", "--view", "clients"},
		{"show", "--asset-guid", "42"},
		{"confirm", mapProposal},
		{"confirm", mapProposal, "--confirm=false"},
		{"confirm", mapProposal, mapDB, "--confirm"},
		{"reject", mapProposal},
		{"reject", mapProposal, "--reason", "spam", "--confirm"},
	} {
		if _, requests, err := runITMap(t, "table", `{}`, args...); err == nil || len(requests) != 0 {
			t.Errorf("%v: err = %v, requests = %v; want a refusal before any request", args, err, requests)
		}
	}
}

func TestITMapShowListsAssetsServicesAndCoverage(t *testing.T) {
	out, _, err := runITMap(t, "table", mapReply, "show")
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, out,
		"Assets: 4 Links: 3 Waiting for review: 1 Without agent: 1 Clients not shown: 12",
		`web\u001b[31m-01 service ok DNS, no agent `+mapWeb,
		"switch-01 network noData hidden origin "+mapSwitch,
		"Web shop 1 "+mapGroup,
		"$(reboot) db-01 "+mapDB,
		"nothing is saved until you create the group",
		"--name <name>",
		"cut short (4 of 900 assets shown)")
	if strings.Contains(out, "\x1b") {
		t.Error("a name reached the terminal as a control sequence")
	}
	if strings.Contains(out, "--name $(reboot)") {
		t.Error("a suggested name must not be placed in a command to copy")
	}
}

func TestITMapLinksSeparatesMeasuredLinksFromGuesses(t *testing.T) {
	out, _, err := runITMap(t, "table", mapReply, "links", strings.ToUpper(mapWeb))
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, out,
		"on the map: 3",
		`db-01 web\u001b[31m-01 tcp/5432 Measured (agent), seen on 4 days, last 2026-12-30 10:20 UTC yes`,
		`web\u001b[31m-01 files-01 tcp/445 Measured (flow), seen on 1 day, dormant, hidden origin`,
		`web\u001b[31m-01 files-01 tcp/8443 Unknown `+mapProposal,
		`never used for impact) FROM TO PORTS EVIDENCE switch-01 web\u001b[31m-01 - Guess (ai)`,
		"from ip:10.0.0.9 tcp/443 Measured (flow)",
		"cut short")
	if strings.Contains(out, "tcp/9999") {
		t.Error("a link between two neighbours is not a link of the focused asset")
	}
	if strings.Contains(out, "secret-sub") {
		t.Error("network resource IDs must not be shown")
	}
}

func TestITMapLinksDoesNotClaimImpactForIneligibleLinks(t *testing.T) {
	reply := `{"nodes":[{"assetGuid":"` + mapWeb + `","name":"web-01"},{"assetGuid":"` + mapDB + `","name":"db-01"},{"assetGuid":"` + mapDNS + `","name":"files-01"}],
"edges":[
 {"sourceAssetGuid":"` + mapDB + `","targetAssetGuid":"` + mapWeb + `","ports":["tcp/5432"],"evidence":{"kind":"recorded","source":"cloud","impactEligible":false}},
 {"sourceAssetGuid":"` + mapDNS + `","targetAssetGuid":"` + mapWeb + `","ports":["tcp/445"],"evidence":{"kind":"measured","source":"flow","dormant":true,"impactEligible":false}}]}`
	out, _, err := runITMap(t, "table", reply, "links", mapWeb)
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, out,
		"SOURCE TARGET PORTS EVIDENCE USED FOR IMPACT",
		"db-01 web-01 tcp/5432 Recorded (cloud) no",
		"files-01 web-01 tcp/445 Measured (flow), dormant no")
	for _, claim := range []string{"FAILS", "AFFECTED", "is affected"} {
		if strings.Contains(out, claim) {
			t.Errorf("a link that is not used for impact was shown with %q:\n%s", claim, out)
		}
	}
}

func TestITMapLinksExplainsAnAssetOutsideTheVisibleMap(t *testing.T) {
	if _, _, err := runITMap(t, "table", `{"nodes":[]}`, "links", mapWeb); err == nil || !strings.Contains(err.Error(), "not on the map you can see") {
		t.Errorf("err = %v", err)
	}
}

func TestITMapImpactNeverHidesACutShortResult(t *testing.T) {
	reply := `{"rootGuid":"` + mapDB + `","rootName":"db-01","affectedAssets":[{"assetGuid":"` + mapWeb + `","name":"web-01","impact":"safetyRisk","depth":2,"delayMinutes":15}],"summary":{"truncated":true}}`
	out, _, err := runITMap(t, "table", reply, "impact", mapDB)
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, out, "WARNING: the result is cut short", "if db-01 fails: 1", "web-01 Safety risk 2 15 min "+mapWeb, "Only confirmed, measured links are used")

	out, _, err = runITMap(t, "table", `{"rootGuid":"`+mapDB+`","rootName":"db-01","affectedAssets":[],"summary":{"truncated":false}}`, "impact", mapDB)
	if err != nil {
		t.Fatal(err)
	}
	wantText(t, out, "if db-01 fails: 0", "Links that nobody has confirmed are not included")
	if strings.Contains(out, "WARNING") {
		t.Errorf("a complete result was marked as cut short:\n%s", out)
	}
}

func TestITMapDecisionReportsOnlyWhatTheServerStored(t *testing.T) {
	out, _, err := runITMap(t, "table", `{"proposalGuid":"`+mapProposal+`","status":"accepted"}`, "confirm", strings.ToUpper(mapProposal), "--confirm")
	if err != nil || !strings.Contains(out, "Confirmed link "+mapProposal) {
		t.Errorf("out = %q, err = %v", out, err)
	}
	for _, reply := range []string{`{}`, `{"proposalGuid":"` + mapDB + `","status":"accepted"}`, `{"proposalGuid":"` + mapProposal + `","status":"proposed"}`} {
		if out, _, err := runITMap(t, "table", reply, "confirm", mapProposal, "--confirm"); err == nil {
			t.Errorf("reply %s was reported as a success: %q", reply, out)
		}
	}
}

func TestITMapRejectsAnUnexpectedResponse(t *testing.T) {
	for _, args := range [][]string{{"show"}, {"links", mapWeb}, {"impact", mapDB}} {
		if _, _, err := runITMap(t, "table", `{"error":"x"}`, args...); err == nil {
			t.Errorf("%v accepted a response without a map", args)
		}
	}
}
