package registry

import (
	"encoding/json"
	"fmt"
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
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/logging"
)

const (
	testPackGUID      = "71500000-0000-4000-8000-000000000001"
	testConnectorGUID = "71500000-0000-4000-8000-000000000002"
	testWorkGUID      = "71500000-0000-4000-8000-000000000003"
	testDepartureGUID = "71500000-0000-4000-8000-000000000004"
	testAlertGUID     = "71500000-0000-4000-8000-000000000005"
	testTenantGUID    = "52e73fd7-cd7b-45c6-9872-b6be9415203c"
)

type icelandRequest struct {
	Method, Path, Query, Tenant string
	Range, IfMatch              string
	Reply                       http.Header // headers of the answer
	Raw                         []byte
	Body                        map[string]any
}

// runIceland runs a command through the full command tree and answers with reply, which gets the
// number of the request from 1.
func runIceland(t *testing.T, method, format string, reply func(n int, r icelandRequest) (int, string), args ...string) (string, []icelandRequest, error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	previous := vesselPackRepeatDelay
	vesselPackRepeatDelay = time.Millisecond
	t.Cleanup(func() { vesselPackRepeatDelay = previous })
	var requests []icelandRequest
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		request := icelandRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Tenant: r.Header.Get("X-Tenant-Guid"), Raw: raw,
			Range: r.Header.Get("Range"), IfMatch: r.Header.Get("If-Match"), Reply: w.Header()}
		_ = json.Unmarshal(raw, &request.Body)
		requests = append(requests, request)
		status, body := reply(len(requests), request)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "test-token", AuthMethod: method, TenantGUID: testTenantGUID, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{}, logger), nil
	}
	command := buildDomainCommand(findDomain(args[0]), factory, logger, &format, nil)
	command.SilenceUsage, command.SilenceErrors = true, true
	command.SetErr(io.Discard)
	command.SetArgs(args[1:])
	var err error
	out := captureLargeStdout(t, func() { err = command.Execute() })
	return out, requests, err
}

// captureLargeStdout reads while the command writes, so a long answer cannot fill the pipe and hang.
func captureLargeStdout(t *testing.T, run func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = original }()
	captured := make(chan string)
	go func() {
		data, _ := io.ReadAll(reader)
		captured <- string(data)
	}()
	run()
	_ = writer.Close()
	return <-captured
}

func always(status int, body string) func(int, icelandRequest) (int, string) {
	return func(int, icelandRequest) (int, string) { return status, body }
}

func wantIcelandText(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q in:\n%s", part, text)
		}
	}
}

const outagePage = `{"fromUtc":"2026-11-01T00:00:00Z","toUtcExclusive":"2026-12-01T00:00:00Z","canSubmit":false,"missingFields":["utilityTemplate"],
"nextAfterGuid":"71500000-0000-4000-8000-0000000000bb","rows":[
{"changeGuid":"71500000-0000-4000-8000-0000000000aa","assetGuid":"71500000-0000-4000-8000-0000000000ac","assetName":"Spennir 4","changedAt":"2026-10-31T23:00:00Z","endedAt":"2026-11-01T01:00:00Z","durationMinutes":120,"reason":"Jarðstrengur","crossesMonth":true,"missingFields":["affectedCustomers","unservedEnergyKwh"]},
{"changeGuid":"71500000-0000-4000-8000-0000000000bb","assetGuid":"71500000-0000-4000-8000-0000000000ac","assetName":"Zero","changedAt":"2026-11-02T00:00:00Z","endedAt":"2026-11-02T00:00:00Z","durationMinutes":0,"reason":"Rofi","crossesMonth":false,"missingFields":["affectedCustomers","unservedEnergyKwh"]},
{"changeGuid":"71500000-0000-4000-8000-0000000000bc","assetGuid":"71500000-0000-4000-8000-0000000000ac","assetName":"Open","changedAt":"2026-11-03T00:00:00Z","endedAt":null,"durationMinutes":null,"reason":null,"crossesMonth":false,"missingFields":["endedAt","durationMinutes","reason","affectedCustomers","unservedEnergyKwh"]}]}`

func TestOutageReportShowsADraftWithMissingFigures(t *testing.T) {
	out, requests, err := runIceland(t, "login", "table", always(200, outagePage),
		"outage", "report", "--year", "2026", "--month", "11", "--after-guid", testPackGUID)
	if err != nil {
		t.Fatal(err)
	}
	if got := requests[0]; got.Method != "GET" || got.Path != "/api/outage/report" || got.Tenant != testTenantGUID ||
		got.Query != "afterGuid="+testPackGUID+"&month=11&year=2026" {
		t.Errorf("unexpected request %+v", got)
	}
	wantIcelandText(t, out, "PREVIEW DRAFT", "cannot be submitted", "utilityTemplate", "WHOLE EVENT", "not this month's part",
		"--after-guid 71500000-0000-4000-8000-0000000000bb")
	rows := map[string][]string{}
	for _, line := range strings.Split(out, "\n") {
		if fields := strings.Fields(line); len(fields) > 0 {
			rows[fields[0]] = fields
		}
	}
	// Zero minutes is a valid duration; customers and energy are still missing.
	if want := []string{"Zero", "2026-11-02T00:00:00Z", "2026-11-02T00:00:00Z", "0", "Missing", "Missing", "no", "Rofi", "71500000-0000-4000-8000-0000000000bb"}; !reflect.DeepEqual(rows["Zero"], want) {
		t.Errorf("zero row = %v", rows["Zero"])
	}
	if want := []string{"Open", "2026-11-03T00:00:00Z", "Missing", "Missing", "Missing", "Missing", "no", "Missing", "71500000-0000-4000-8000-0000000000bc"}; !reflect.DeepEqual(rows["Open"], want) {
		t.Errorf("open row = %v", rows["Open"])
	}
	if strings.Contains(strings.ToLower(out), "total") {
		t.Error("the draft must not show a total")
	}
}

func TestOutageReportJSONIsUnchangedAndRefusalsExplainThePreview(t *testing.T) {
	out, _, err := runIceland(t, "apikey", "json", always(200, outagePage), "outage", "report", "--year", "2026", "--month", "11")
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if json.Unmarshal([]byte(out), &got) != nil || json.Unmarshal([]byte(outagePage), &want) != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("JSON output changed the response:\n%s", out)
	}
	_, _, err = runIceland(t, "login", "table", always(403, ``), "outage", "report", "--year", "2026", "--month", "11")
	if err == nil {
		t.Fatal("expected a refusal")
	}
	wantIcelandText(t, err.Error(), "403", "Preview is off unless")
}

func TestIcelandCommandsRefuseBadInputBeforeAnyRequest(t *testing.T) {
	file := func(content string) string {
		path := filepath.Join(t.TempDir(), "changes.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	change := func(edit string) string {
		return file(`[{"operationGuid":"` + testAlertGUID + `","workorderGuid":"` + testWorkGUID + `","capturedAt":"2027-01-20T14:30:00Z",` + edit + `}]`)
	}
	create := []string{"vessel", "pack", "create", "--connector-guid", testConnectorGUID, "--planned-return-at"}
	send := []string{"vessel", "pack", "return", testPackGUID}
	cases := map[string][]string{
		"month 13":             {"outage", "report", "--year", "2026", "--month", "13"},
		"month missing":        {"outage", "report", "--year", "2026"},
		"empty continuation":   {"outage", "report", "--year", "2026", "--month", "1", "--after-guid", emptyUUIDValue},
		"return without zone":  append(append([]string{}, create...), "2027-02-01T08:00:00", "--workorder-guid", testWorkGUID),
		"integer work order":   append(append([]string{}, create...), "2027-02-01T08:00:00Z", "--workorder-guid", "42"),
		"nothing to return":    send,
		"final without count":  append(append([]string{}, send...), "--final"),
		"count without final":  append(append([]string{}, send...), "--operations-file", change(`"kind":"task","task":{}`), "--declared-operation-count", "1"),
		"accept without final": append(append([]string{}, send...), "--operations-file", change(`"kind":"task","task":{}`), "--accept-unapplied", testAlertGUID),
		"wrong part":           append(append([]string{}, send...), "--operations-file", change(`"kind":"task","checklist":{}`)),
		"two parts":            append(append([]string{}, send...), "--operations-file", change(`"kind":"task","task":{},"checklist":{}`)),
		"unknown kind":         append(append([]string{}, send...), "--operations-file", change(`"kind":"photo"`)),
		"unknown field":        append(append([]string{}, send...), "--operations-file", change(`"kind":"task","task":{},"approved":true`)),
		"empty file":           append(append([]string{}, send...), "--operations-file", file(`[]`)),
		"crew and nobody":      {"vessel", "pack", "contact", testPackGUID, "--nobody-aboard", "--crew-user-guid", testWorkGUID},
		"empty crew":           {"vessel", "pack", "contact", testPackGUID, "--crew-user-guid", ""},
		"release unconfirmed":  {"vessel", "pack", "release", testPackGUID, "--reason", "Device lost"},
		"approve unconfirmed":  {"association", "leak-approve", testReportGUID, "--primary-assignee-guid", testVesselGUID},
		"approve not true":     {"association", "leak-approve", testReportGUID, "--primary-assignee-guid", testVesselGUID, "--confirm=false"},
		"approve no assignee":  {"association", "leak-approve", testReportGUID, "--confirm"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			_, requests, err := runIceland(t, "login", "json", always(200, `{}`), args...)
			if err == nil || len(requests) != 0 {
				t.Errorf("err = %v, requests = %d", err, len(requests))
			}
		})
	}
}

func TestHumanOnlyCommandsRefuseAPIKeys(t *testing.T) {
	cases := [][]string{
		{"association", "leak-approve", testReportGUID, "--primary-assignee-guid", testVesselGUID, "--confirm"},
		{"vessel", "pack", "create", "--connector-guid", testConnectorGUID, "--planned-return-at", "2027-02-01T08:00:00Z", "--workorder-guid", testWorkGUID},
		{"vessel", "pack", "return", testPackGUID, "--final", "--declared-operation-count", "0"},
		{"vessel", "pack", "contact", testPackGUID},
		{"vessel", "pack", "release", testPackGUID, "--reason", "Device lost", "--confirm"},
		{"vessel", "pack", "signed", testPackGUID},
		{"vessel", "pack", "verify", testPackGUID, "--output-dir", "."},
		{"vessel", "pack", "content", testPackGUID, testWorkGUID},
		{"vessel", "pack", "candidates", "--connector-guid", testConnectorGUID},
	}
	for _, args := range cases {
		_, requests, err := runIceland(t, "apikey", "json", always(200, `{}`), args...)
		if err == nil || !strings.Contains(err.Error(), "signed-in person") || len(requests) != 0 {
			t.Errorf("%v: err = %v, requests = %d", args, err, len(requests))
		}
	}
	if _, requests, err := runIceland(t, "apikey", "json", always(200, `{"items":[]}`), "vessel", "pack", "list"); err != nil || len(requests) != 1 {
		t.Errorf("an API key may read packs: %v, %d", err, len(requests))
	}
}

func packJSON(state string, prepared int) string {
	return fmt.Sprintf(`{"packGuid":%q,"vesselName":"Hafdís","state":%q,"plannedReturnAt":"2027-02-01T08:00:00Z","workorderCount":2,"preparedCount":%d,
"contact":{"state":"Never"},"crew":{"state":"Unknown"},"workorders":[{"workorderGuid":%q,"ticketId":"WO-1","name":"Dæla","status":1,"isLocked":true}]}`, testPackGUID, state, prepared, testWorkGUID)
}

var createArgs = []string{"vessel", "pack", "create", "--connector-guid", testConnectorGUID, "--planned-return-at", "2027-02-01T08:00:00Z",
	"--workorder-guid", testWorkGUID + "," + testAlertGUID, "--voyage-label", "Túr 3"}

func TestVesselPackCreateRepeatsTheSameRequestUntilAboard(t *testing.T) {
	out, requests, err := runIceland(t, "login", "table", func(n int, _ icelandRequest) (int, string) {
		switch n {
		case 1:
			return 200, packJSON("Preparing", 0)
		case 2:
			return 502, `{}`
		case 3:
			return 200, packJSON("Preparing", 1)
		}
		return 200, packJSON("Aboard", 2)
	}, createArgs...)
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 4 {
		t.Fatalf("requests = %d, want 4", len(requests))
	}
	for _, request := range requests {
		if request.Path != "/api/v1/vessel-packs" || string(request.Raw) != string(requests[0].Raw) {
			t.Errorf("the repeated request changed: %s %s", request.Path, request.Raw)
		}
	}
	body := requests[0].Body
	if guid, _ := body["operationGuid"].(string); !uuidValuePattern.MatchString(guid) {
		t.Errorf("operationGuid = %v", body["operationGuid"])
	}
	if !reflect.DeepEqual(body["workorderGuids"], []any{testWorkGUID, testAlertGUID}) || body["voyageLabel"] != "Túr 3" || len(body) != 5 {
		t.Errorf("body = %v", body)
	}
	wantIcelandText(t, out, "Aboard", "not clearance to leave port", "UNKNOWN who is aboard (never reported)", "locked ashore", "1 work orders in the pack are not shown")
}

func TestVesselPackCreateStopsWithTheSameIdentity(t *testing.T) {
	args := append(append([]string{}, createArgs...), "--operation-guid", testDepartureGUID)
	out, requests, err := runIceland(t, "login", "json", always(200, packJSON("Preparing", 1)), args...)
	if err == nil || !strings.Contains(err.Error(), testDepartureGUID) || !strings.Contains(out, "Preparing") {
		t.Errorf("err = %v, out = %s", err, out)
	}
	if len(requests) != vesselPackMaxIdleRepeats+1 || requests[0].Body["operationGuid"] != testDepartureGUID {
		t.Errorf("requests = %d, first %v", len(requests), requests[0].Body)
	}
	_, requests, err = runIceland(t, "login", "json", always(409, `{"code":"workorder.at-sea","packGuid":"`+testPackGUID+`"}`), args...)
	if err == nil || len(requests) != 1 {
		t.Fatalf("a refusal must not be repeated: %v, %d", err, len(requests))
	}
	wantIcelandText(t, err.Error(), "workorder.at-sea", testPackGUID, "locked ashore")
}

func TestVesselPackContactNeverReportsAnEmptyShipByAccident(t *testing.T) {
	_, requests, err := runIceland(t, "login", "json", always(200, packJSON("Aboard", 2)), "vessel", "pack", "contact", testPackGUID)
	if err != nil || len(requests) != 1 {
		t.Fatal(err, len(requests))
	}
	// Null means the crew was not reported; an empty list would mean nobody is aboard.
	if string(requests[0].Raw) != `{"crewAboardUserGuids":null}` {
		t.Errorf("an unreported crew was sent: %s", requests[0].Raw)
	}
	_, requests, err = runIceland(t, "login", "json", always(200, packJSON("Aboard", 2)), "vessel", "pack", "contact", testPackGUID, "--nobody-aboard")
	if err != nil || !reflect.DeepEqual(requests[0].Body["crewAboardUserGuids"], []any{}) {
		t.Errorf("nobody aboard = %s, %v", requests[0].Raw, err)
	}
}

func changeGUID(i int) string { return fmt.Sprintf("71550000-0000-4000-8000-%012d", i) }

func changesFile(t *testing.T, count int) string {
	t.Helper()
	changes := make([]map[string]any, count)
	for i := range changes {
		changes[i] = map[string]any{"operationGuid": changeGUID(i + 1), "workorderGuid": testWorkGUID, "kind": "task", "capturedAt": "2027-01-20T14:30:00Z",
			"task": map[string]any{"taskListGuid": testPackGUID, "taskGuid": testAlertGUID, "status": "Completed"}}
	}
	data, _ := json.Marshal(changes)
	path := filepath.Join(t.TempDir(), "changes.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// receiptFor answers like the API: one result for each change in the request.
func receiptFor(request icelandRequest, state func(guid string) string) string {
	results := []map[string]any{}
	operations, _ := request.Body["operations"].([]any)
	for _, operation := range operations {
		guid := operation.(map[string]any)["operationGuid"].(string)
		results = append(results, map[string]any{"operationGuid": guid, "workorderGuid": testWorkGUID, "kind": "task", "state": state(guid), "capturedAt": "2027-01-20T14:30:00Z"})
	}
	pack, count, applied := "Aboard", len(operations), len(operations)
	if request.Body["final"] == true {
		pack = "Returned"
		if declared, ok := request.Body["declaredOperationCount"].(int); ok {
			count, applied = declared, declared
		} else if declared, ok := request.Body["declaredOperationCount"].(float64); ok {
			count, applied = int(declared), int(declared)
		}
	}
	data, _ := json.Marshal(map[string]any{"packGuid": testPackGUID, "state": pack, "operationCount": count, "applied": applied, "needsReview": 0, "acceptedUnapplied": 0, "operations": results})
	return string(data)
}

func TestVesselPackReturnSendsBatchesAndThenCloses(t *testing.T) {
	out, requests, err := runIceland(t, "login", "json", func(n int, r icelandRequest) (int, string) {
		if n == 2 {
			return 502, `{}`
		}
		return 200, receiptFor(r, func(string) string {
			if n == 1 {
				return "Applying"
			}
			return "Applied"
		})
	}, "vessel", "pack", "return", testPackGUID, "--operations-file", changesFile(t, 120), "--final", "--declared-operation-count", "120")
	if err != nil {
		t.Fatal(err)
	}
	sizes := []int{}
	for i, request := range requests {
		operations := request.Body["operations"].([]any)
		sizes = append(sizes, len(operations))
		if last := i == len(requests)-1; (request.Body["final"] == true) != last {
			t.Errorf("request %d final = %v", i, request.Body["final"])
		}
	}
	// The first batch is still being entered and then loses its connection, so it goes three times.
	if !reflect.DeepEqual(sizes, []int{50, 50, 50, 50, 20, 0}) || string(requests[0].Raw) != string(requests[2].Raw) {
		t.Errorf("batches = %v", sizes)
	}
	closing := requests[len(requests)-1].Body
	if closing["declaredOperationCount"] != float64(120) || closing["acceptUnappliedOperationGuids"] != nil {
		t.Errorf("closing request = %v", closing)
	}
	var receipt struct {
		State             string
		OperationCount    int
		Applied           int
		AcceptedUnapplied int
		NeedsReview       int
		Operations        []map[string]any
	}
	if err := json.Unmarshal([]byte(out), &receipt); err != nil || receipt.State != "Returned" ||
		receipt.OperationCount != 120 || receipt.Applied != 120 ||
		receipt.AcceptedUnapplied != 0 || receipt.NeedsReview != 0 || len(receipt.Operations) != 0 {
		t.Errorf("receipt = %+v, err = %v", receipt, err)
	}
}

func TestVesselPackReturnNeverAcceptsAReviewByItself(t *testing.T) {
	review := func(_ int, r icelandRequest) (int, string) {
		return 200, receiptFor(r, func(guid string) string {
			if guid == changeGUID(2) {
				return "NeedsReview"
			}
			return "Applied"
		})
	}
	args := []string{"vessel", "pack", "return", testPackGUID, "--operations-file", changesFile(t, 3), "--final", "--declared-operation-count", "3"}
	out, requests, err := runIceland(t, "login", "table", review, args...)
	if err == nil || len(requests) != 1 || requests[0].Body["final"] == true {
		t.Fatalf("the pack must stay open: %v, %d requests", err, len(requests))
	}
	wantIcelandText(t, err.Error(), "1 changes need a person", "not closed")
	wantIcelandText(t, out, changeGUID(2), "NeedsReview")

	_, requests, err = runIceland(t, "login", "json", review, append(args, "--accept-unapplied", changeGUID(2))...)
	if err != nil || len(requests) != 2 {
		t.Fatalf("%v, %d requests", err, len(requests))
	}
	if got := requests[1].Body["acceptUnappliedOperationGuids"]; !reflect.DeepEqual(got, []any{changeGUID(2)}) {
		t.Errorf("accepted = %v", got)
	}
}

func TestVesselPackReturnKeepsTheReceiptWhenALaterBatchFails(t *testing.T) {
	out, requests, err := runIceland(t, "login", "json", func(n int, r icelandRequest) (int, string) {
		if n == 2 {
			return 409, `{"code":"vessel-pack.changed"}`
		}
		return 200, receiptFor(r, func(string) string { return "Applied" })
	}, "vessel", "pack", "return", testPackGUID, "--operations-file", changesFile(t, 60))
	if err == nil || len(requests) != 2 {
		t.Fatalf("%v, %d requests", err, len(requests))
	}
	wantIcelandText(t, err.Error(), "changes 51 to 60 of 60", "same file", "run the same command again")
	wantIcelandText(t, out, changeGUID(50))
}

func TestVesselPackReadsShowWhatIsUnknown(t *testing.T) {
	list := `{"nextAfter":"` + testPackGUID + `","items":[
{"packGuid":"` + testPackGUID + `","vesselName":"Hafdís","state":"Aboard","plannedReturnAt":"2027-01-01T00:00:00Z","isOverdue":true,"workorderCount":2,"contact":{"state":"Disconnected","lastContactAt":"2026-12-20T00:00:00Z"},"crew":{"state":"Unknown","reportedAt":"2026-12-20T00:00:00Z","lastKnownCount":7,"lastKnownPeople":[{"userGuid":"` + testWorkGUID + `","name":"Jón Jónsson"}]}},
{"packGuid":"` + testAlertGUID + `","vesselName":"Freyja","state":"Aboard","plannedReturnAt":"2027-03-01T00:00:00Z","workorderCount":1,"contact":{"state":"Connected"},"crew":{"state":"Reported","reportedAt":"2026-12-31T00:00:00Z","lastKnownCount":0}}]}`
	out, _, err := runIceland(t, "login", "table", always(200, list), "vessel", "pack", "list", "--connector-guid", testConnectorGUID)
	if err != nil {
		t.Fatal(err)
	}
	wantIcelandText(t, out, "OVERDUE", "UNKNOWN who is aboard (7 in the last report", "0 aboard, reported", "--after "+testPackGUID)
	if strings.Contains(out, "Jón") {
		t.Error("crew names do not belong in the table")
	}

	manifest, _ := json.Marshal(`{"packGuid":"` + testPackGUID + `","vesselName":"Hafdís","issuedAt":"2027-01-01T00:00:00Z","plannedReturnAt":"2027-02-01T00:00:00Z","expiresAt":"2027-02-08T00:00:00Z","crew":[{"name":"Jón"}],"unavailableComponents":["people-on-machine","watch-display","emergency-cards"],"workorders":[{"workorderGuid":"` + testWorkGUID + `","contentSha256":"abc123","allowedActions":["workorder.completion.capture"]}]}`)
	out, _, err = runIceland(t, "login", "table", always(200, `{"packGuid":"`+testPackGUID+`","manifest":`+string(manifest)+`,"compactJws":"a.b.c"}`), "vessel", "pack", "signed", testPackGUID)
	if err != nil {
		t.Fatal(err)
	}
	wantIcelandText(t, out, "NOT verified", "people-on-machine, watch-display, emergency-cards", "2027-02-08T00:00:00Z", "abc123")

	out, _, err = runIceland(t, "login", "table", always(200, `{"maxReturnAt":"2027-02-20T00:00:00Z","items":[{"workorderGuid":"`+testWorkGUID+`","name":"Dæla","status":1}],"truncated":true}`),
		"vessel", "pack", "candidates", "--connector-guid", testConnectorGUID)
	if err != nil {
		t.Fatal(err)
	}
	wantIcelandText(t, out, "2027-02-20T00:00:00Z", "Dæla", "More work matches")
}

func TestVesselPackContentKeepsTheExactBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work.json")
	content := "{\"b\":1,  \"a\":2}"
	_, requests, err := runIceland(t, "login", "json", always(200, content), "vessel", "pack", "content", testPackGUID, testWorkGUID, "--output-file", path)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != content {
		t.Errorf("content = %q", got)
	}
	if want := "/api/v1/vessel-packs/" + testPackGUID + "/workorders/" + testWorkGUID + "/content"; requests[0].Path != want {
		t.Errorf("path = %s", requests[0].Path)
	}
}

func TestAssociationLeakCommandsFollowTheBackendRoutes(t *testing.T) {
	_, requests, err := runIceland(t, "login", "json", always(200, `{"progressStage":"awaiting_board_approval"}`),
		"association", "leak-propose", testAlertGUID, "--title", "Leki", "--place", "Kjallari", "--description", "Vatn á gólfi")
	if err != nil || requests[0].Path != "/api/association/leak-alerts/"+testAlertGUID+"/proposal" ||
		!reflect.DeepEqual(requests[0].Body, map[string]any{"title": "Leki", "place": "Kjallari", "description": "Vatn á gólfi"}) {
		t.Errorf("propose = %+v, %v", requests, err)
	}
	// An omitted optional flag must still send a body, or the API refuses the request.
	_, requests, err = runIceland(t, "login", "json", always(200, `{}`), "association", "leak-propose", testAlertGUID)
	if err != nil || string(requests[0].Raw) != `{"title":null}` {
		t.Errorf("empty proposal body = %q, %v", requests[0].Raw, err)
	}
	_, requests, err = runIceland(t, "login", "json", always(200, `{}`), "association", "leak-approve", testReportGUID, "--confirm", "--board-note", "Samþykkt", "--workorder-title", "Gera við leka", "--primary-assignee-guid", testVesselGUID)
	if err != nil || requests[0].Path != "/api/association/reports/"+testReportGUID+"/approve-leak-job" ||
		!reflect.DeepEqual(requests[0].Body, map[string]any{"boardNote": "Samþykkt", "workorderTitle": "Gera við leka", "primaryAssigneeGuid": testVesselGUID}) {
		t.Errorf("approve = %+v, %v", requests, err)
	}
	if _, _, err = runIceland(t, "login", "json", always(200, `{}`), "association", "leak-approve", testReportGUID, "--confirm", "--primary-assignee-guid", ""); err == nil {
		t.Errorf("expected error for empty --primary-assignee-guid")
	}
	out, requests, err := runIceland(t, "login", "table", always(200, `{"reportGuid":"`+testReportGUID+`","progressStage":"approved_in_progress","workorderStatus":"InProgress"}`), "association", "leak-progress", testReportGUID)
	if err != nil || requests[0].Method != "GET" || requests[0].Path != "/api/association/reports/"+testReportGUID+"/leak-progress" {
		t.Errorf("progress = %+v, %v", requests, err)
	}
	wantIcelandText(t, out, "approved_in_progress", "InProgress")
}

func TestAssetImportCheckNeverShowsTheReviewToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "assets.csv")
	if err := os.WriteFile(path, []byte("Name\nPump\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reply := always(200, `{"source":"Fiix","validRows":1,"duplicateRows":2,"errors":[{"rowNumber":4,"message":"Name is missing."}],"reviewToken":"secret-review"}`)
	for _, format := range []string{"table", "json", "yaml"} {
		out, requests, err := runIceland(t, "login", format, reply, "asset-import", "check", "--file", path)
		if err != nil {
			t.Fatal(err)
		}
		if requests[0].Method != "POST" || requests[0].Path != "/api/import/assets/check" || !strings.Contains(string(requests[0].Raw), `name="file"`) {
			t.Errorf("request = %s %s\n%s", requests[0].Method, requests[0].Path, requests[0].Raw)
		}
		if strings.Contains(out, "secret-review") || strings.Contains(out, "reviewToken") {
			t.Errorf("%s output shows the review token:\n%s", format, out)
		}
		wantIcelandText(t, out, "Fiix", "Name is missing.")
	}
}

func TestIcelandHelpSaysPreviewAndLimits(t *testing.T) {
	for args, parts := range map[string][]string{
		"outage report":            {"Preview", "Cannot be submitted", "--after-guid"},
		"vessel pack create":       {"Preview", "--operation-guid", "lock"},
		"vessel pack return":       {"Preview", "--operations-file", "--accept-unapplied"},
		"vessel pack signed":       {"does not verify the signature"},
		"vessel pack verify":       {"Preview", "before departure", "--output-dir", "photo"},
		"association leak-approve": {"Preview", "never an API key or an AI", "WorkOrder.Create", "--primary-assignee-guid", "--confirm"},
		"asset-import check":       {"Nothing is saved", "--file"},
	} {
		words := append(strings.Fields(args), "--help")
		format := "table"
		command := buildDomainCommand(findDomain(words[0]), nil, logging.New(logging.LevelError), &format, nil)
		var out strings.Builder
		command.SetOut(&out)
		command.SetArgs(words[1:])
		if err := command.Execute(); err != nil {
			t.Fatal(err)
		}
		wantIcelandText(t, out.String(), parts...)
	}
}

// A 503 is a clear answer, so it is asked once, and neither kind may look like a departure.
func TestVesselPackNeverRepeatsServiceUnavailable(t *testing.T) {
	create := append(append([]string{}, createArgs...), "--operation-guid", testDepartureGUID)
	send := []string{"vessel", "pack", "return", testPackGUID, "--operations-file", changesFile(t, 1)}
	for body, reason := range map[string]string{
		`{"code":"vessel-pack.unavailable"}`:         "database has not been updated",
		`{"code":"vessel-pack.signing-unavailable"}`: "no signing key",
		`{}`: "503",
	} {
		for _, args := range [][]string{create, send} {
			out, requests, err := runIceland(t, "login", "table", always(503, body), args...)
			if err == nil || len(requests) != 1 || out != "" {
				t.Fatalf("%s: err = %v, requests = %d, out = %q", body, err, len(requests), out)
			}
			wantIcelandText(t, err.Error(), reason)
		}
		_, _, err := runIceland(t, "login", "table", always(503, body), create...)
		wantIcelandText(t, err.Error(), "must not depart", testDepartureGUID)
	}
}

func TestVesselPackReadsDoNotRetryADeliberate503(t *testing.T) {
	for body, want := range map[string]bool{
		`{"code":"vessel-pack.unavailable"}`:         false,
		`{"code":"vessel-pack.signing-unavailable"}`: false,
		`{}`: true,
	} {
		if got := client.IsRetryable(clierrors.NewAPIError(503, "503", body)); got != want {
			t.Errorf("IsRetryable(%s) = %v, want %v", body, got, want)
		}
	}
}

func TestVesselPackPreviewOffStopsDeparturesButNotTheVoyageHome(t *testing.T) {
	// The Preview goes off while the pack is being prepared: its work stays locked until it is released.
	out, requests, err := runIceland(t, "login", "table", func(n int, _ icelandRequest) (int, string) {
		if n == 1 {
			return 200, packJSON("Preparing", 1)
		}
		return 403, ``
	}, createArgs...)
	if err == nil || len(requests) != 2 {
		t.Fatalf("err = %v, requests = %d", err, len(requests))
	}
	wantIcelandText(t, err.Error(), "vessel pack release "+testPackGUID, "A new departure needs the Preview")
	wantIcelandText(t, out, "NOT ready for departure", "locked ashore")

	// A command for an existing pack is always sent, and a refusal does not blame the Preview.
	for _, args := range [][]string{
		{"vessel", "pack", "return", testPackGUID, "--final", "--declared-operation-count", "0"},
		{"vessel", "pack", "receipt", testPackGUID},
		{"vessel", "pack", "release", testPackGUID, "--reason", "Cannot be finished", "--confirm"},
	} {
		_, requests, err := runIceland(t, "login", "table", always(403, ``), args...)
		if err == nil || len(requests) != 1 {
			t.Fatalf("%v: err = %v, requests = %d", args, err, len(requests))
		}
		wantIcelandText(t, err.Error(), "stay available when the Preview is switched off")
	}
	_, requests, err = runIceland(t, "login", "json", always(200, packJSON("Released", 1)),
		"vessel", "pack", "release", testPackGUID, "--reason", "Cannot be finished", "--confirm")
	if err != nil || requests[0].Path != "/api/v1/vessel-packs/"+testPackGUID+"/release" ||
		!reflect.DeepEqual(requests[0].Body, map[string]any{"reason": "Cannot be finished"}) {
		t.Errorf("release = %+v, %v", requests, err)
	}
}

func TestVesselPackExpiredStaysLockedAndReturnable(t *testing.T) {
	pack := strings.Replace(packJSON("Aboard", 2), `"workorderCount"`, `"expiresAt":"2020-01-01T00:00:00Z","workorderCount"`, 1)
	out, _, err := runIceland(t, "login", "table", always(200, pack), "vessel", "pack", "get", testPackGUID)
	if err != nil {
		t.Fatal(err)
	}
	wantIcelandText(t, out, "EXPIRED aboard", "can still be returned", "The lock does not expire")
}
