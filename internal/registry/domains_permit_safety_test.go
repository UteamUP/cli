package registry

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	safetyGUIDA = "7ef9a020-a404-4e2c-a0e6-4e8187b906a7"
	safetyGUIDB = "741f09da-4ec4-442e-8673-c869b9710afe"
	safetyGUIDC = "31cee12b-12be-4562-9a0c-babaa4dc6b13"
)

type safetyRun struct {
	requests []recordedDomainRequest
	stdout   string
	stderr   string
	err      error
}

func runSafetyCommand(t *testing.T, status int, body, format, domainName string, args ...string) safetyRun {
	t.Helper()
	domain := findDomain(domainName)
	if domain == nil {
		t.Fatalf("%s domain is not registered", domainName)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	var run safetyRun
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorded := recordedDomainRequest{method: r.Method, path: r.URL.Path, query: r.URL.Query(), header: r.Header.Clone()}
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			if err := json.Unmarshal(raw, &recorded.body); err != nil {
				t.Errorf("decode body: %v", err)
			}
		}
		run.requests = append(run.requests, recorded)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "t", ExpiresAt: time.Now().Add(time.Hour), TenantGUID: safetyGUIDC}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	api := client.NewAPIClient(server.URL, 2*time.Second, true, client.RetryOptions{}, logger)
	command := buildDomainCommand(domain, func() (*client.APIClient, error) { return api, nil }, logger, &format, &ExportConfig{})
	command.SilenceErrors, command.SilenceUsage = true, true
	var stderr bytes.Buffer
	command.SetErr(&stderr)
	command.SetArgs(args)
	run.stdout = captureRegistryStdout(t, func() { run.err = command.Execute() })
	run.stderr = stderr.String()
	return run
}

func TestPermitClashesNeverReadsAsApproval(t *testing.T) {
	row := `{"permitGuid":"` + safetyGUIDB + `","title":"Hot work","status":"active"}`
	for name, test := range map[string]struct {
		body, note string
		fails      bool
	}{
		"none":     {"[]", "does not approve", false},
		"one":      {"[" + row + "]", "Overlapping permits: 1.", false},
		"capped":   {"[" + strings.TrimSuffix(strings.Repeat(row+",", 100), ",") + "]", "may be incomplete", false},
		"object":   {"{}", "", true},
		"null":     {"null", "", true},
		"no reply": {"", "", true},
	} {
		run := runSafetyCommand(t, 200, test.body, "json", "work-permit-lifecycle", "clashes", safetyGUIDA)
		if (run.err != nil) != test.fails || !strings.Contains(run.stderr, test.note) || strings.Contains(strings.ToLower(run.stderr+run.stdout), "safe") {
			t.Fatalf("%s: err=%v stderr=%q", name, run.err, run.stderr)
		}
		if test.fails && run.stdout != "" {
			t.Fatalf("%s printed a result: %q", name, run.stdout)
		}
		if len(run.requests) != 1 || run.requests[0].method != "GET" || run.requests[0].path != "/api/workpermit/clashes" ||
			url.Values(run.requests[0].query).Encode() != "permitGuid="+safetyGUIDA {
			t.Fatalf("%s: requests=%+v", name, run.requests)
		}
	}
	if run := runSafetyCommand(t, 500, "{}", "json", "work-permit-lifecycle", "clashes", safetyGUIDA); run.err == nil || run.stdout != "" {
		t.Fatalf("server error read as an answer: %+v", run)
	}
}

func TestPermitHistoryNeedsAPlaceAndLocalizesOnlyTheTable(t *testing.T) {
	body := `[{"sourceGuid":"` + safetyGUIDB + `","sourceType":"NearMiss","occurredAt":"2026-12-01T00:00:00Z","summary":"near_miss"},
		{"sourceGuid":"` + safetyGUIDC + `","sourceType":"SafetyIncident","occurredAt":"2026-11-01T00:00:00Z","summary":"new_code"}]`
	t.Setenv("LC_ALL", "is_IS.UTF-8")
	if run := runSafetyCommand(t, 200, body, "table", "work-permit-lifecycle", "history"); run.err == nil || len(run.requests) != 0 {
		t.Fatal("history without a place must not send a request")
	}
	run := runSafetyCommand(t, 200, body, "table", "work-permit-lifecycle", "history", "--location-guid", safetyGUIDA, "--asset-guid", safetyGUIDB)
	if run.err != nil || !strings.Contains(run.stdout, "Næstum-slys") || !strings.Contains(run.stdout, "new_code") {
		t.Fatalf("table = %q, err = %v", run.stdout, run.err)
	}
	query := url.Values(run.requests[0].query)
	if run.requests[0].path != "/api/workpermit/pre-work-history" || len(query) != 2 || query.Get("locationGuid") != safetyGUIDA || query.Get("assetGuid") != safetyGUIDB {
		t.Fatalf("request = %+v", run.requests[0])
	}
	run = runSafetyCommand(t, 200, body, "json", "work-permit-lifecycle", "history", "--asset-guid", safetyGUIDB)
	if run.err != nil || !strings.Contains(run.stdout, `"near_miss"`) {
		t.Fatalf("json = %q, err = %v", run.stdout, run.err)
	}
}

func TestIncidentLabelsCoverThirteenLanguages(t *testing.T) {
	languages := []string{"en", "is", "pl", "de", "es", "fr", "da", "sv", "fo", "nb", "pt", "hi", "zh"}
	codes := []string{"near_miss", "amputation", "eye_loss", "fatal_incident", "hospitalization", "recordable_incident", "incident"}
	if len(incidentLabels) != len(codes) {
		t.Fatalf("labels = %d, want %d", len(incidentLabels), len(codes))
	}
	for _, code := range codes {
		if len(incidentLabels[code]) != len(languages) {
			t.Fatalf("%s has %d languages", code, len(incidentLabels[code]))
		}
		for _, language := range languages {
			if incidentLabels[code][language] == "" {
				t.Fatalf("%s is missing %s", code, language)
			}
		}
	}
	t.Setenv("LC_MESSAGES", "")
	for value, want := range map[string]string{"C": "Near miss", "nn_NO.UTF-8": "Nestenulykke", "zh-CN": "未遂事故", "": "Near miss"} {
		t.Setenv("LC_ALL", "")
		t.Setenv("LANG", value)
		if got := incidentLabel("near_miss", terminalLanguage()); got != want {
			t.Fatalf("%q = %q, want %q", value, got, want)
		}
	}
}

func TestNearMissRetryKeepsTheSameReport(t *testing.T) {
	args := []string{"add", "  A pallet fell  ", "--client-guid", safetyGUIDA, "--document-guid", safetyGUIDB, "--occurred-at", "2026-12-31T09:30:00+01:00"}
	first := runSafetyCommand(t, 409, `{"code":"near_miss_retry"}`, "json", "nearmiss", args...)
	if first.err == nil || len(first.requests) != 1 {
		t.Fatalf("409 must fail after one request: %+v", first)
	}
	for _, text := range []string{"--client-guid " + safetyGUIDA, "--document-guid " + safetyGUIDB, "do not upload the photo again"} {
		if !strings.Contains(first.err.Error(), text) {
			t.Fatalf("error %q lacks %q", first.err, text)
		}
	}
	second := runSafetyCommand(t, 201, `{"isNearMiss":true}`, "json", "nearmiss", args...)
	if second.err != nil || second.stderr != "" {
		t.Fatalf("retry = %+v", second)
	}
	want := map[string]any{"summary": "A pallet fell", "clientGuid": safetyGUIDA, "documentGuid": safetyGUIDB, "occurredAt": "2026-12-31T08:30:00Z"}
	for _, run := range []safetyRun{first, second} {
		request := run.requests[0]
		if request.method != "POST" || request.path != "/api/safetyincident/near-miss" || len(request.body) != len(want) {
			t.Fatalf("request = %+v", request)
		}
		for key, value := range want {
			if request.body[key] != value {
				t.Fatalf("%s = %v, want %v", key, request.body[key], value)
			}
		}
	}
}

func TestNearMissPrintsItsGeneratedGUIDAndRejectsBadInput(t *testing.T) {
	run := runSafetyCommand(t, 500, "{}", "json", "nearmiss", "add", "A pallet fell")
	guid := regexp.MustCompile(`--client-guid ([0-9a-f-]{36})`).FindStringSubmatch(run.stderr)
	if run.err == nil || guid == nil || run.requests[0].body["clientGuid"] != guid[1] || !strings.Contains(run.err.Error(), guid[1]) {
		t.Fatalf("generated GUID was not kept: %+v", run)
	}
	if run := runSafetyCommand(t, 400, `{"Error":"Unknown asset."}`, "json", "nearmiss", "add", "A pallet fell"); run.err == nil || strings.Contains(run.err.Error(), "may not be saved") {
		t.Fatalf("a rejected report must not ask for a retry: %v", run.err)
	}
	for _, args := range [][]string{{"add"}, {"add", "  "}, {"add", strings.Repeat("a", 1001)}, {"add", "A", "pallet"},
		{"add", "x", "--occurred-at", "2026-12-31T08:30:00"}, {"add", "x", "--client-guid", emptyUUIDValue}} {
		if run := runSafetyCommand(t, 201, "{}", "json", "nearmiss", args...); run.err == nil || len(run.requests) != 0 {
			t.Fatalf("%v sent a request", args)
		}
	}
}

func TestEvidencePackReplaysTheCallersKey(t *testing.T) {
	run := runSafetyCommand(t, 202, `{"status":"queued"}`, "json", "evidence-pack", "create", safetyGUIDA, "--idempotency-key", "march-audit-1")
	request := run.requests[0]
	if run.err != nil || request.method != "POST" || request.path != "/api/quality/audits/evidence-packs" || len(request.body) != 1 ||
		request.body["auditGuid"] != safetyGUIDA || request.header.Get("Idempotency-Key") != "march-audit-1" {
		t.Fatalf("run = %+v", run)
	}
	run = runSafetyCommand(t, 202, `{}`, "json", "evidence-pack", "create", safetyGUIDA)
	if key := run.requests[0].header.Get("Idempotency-Key"); key == "" || !strings.Contains(run.stderr, key) {
		t.Fatalf("generated key was not printed: %+v", run)
	}
}

func TestAuditMeasurementSendsExactDecimals(t *testing.T) {
	run := runSafetyCommand(t, 200, `{"state":"Warning"}`, "json", "audit", "measurement-add", safetyGUIDA, "--metric", "Pressure", "--unit", "bar",
		"--value", "9.6", "--minimum", "-2", "--maximum", "10", "--warning-margin", "0.5")
	if run.err != nil || len(run.requests) != 1 {
		t.Fatalf("run = %+v", run)
	}
	want := map[string]any{"metric": "Pressure", "unit": "bar", "value": 9.6, "minimum": -2.0, "maximum": 10.0, "warningMargin": 0.5}
	body := run.requests[0].body
	if run.requests[0].path != "/api/quality/audits/"+safetyGUIDA+"/measurements" || len(body) != len(want) {
		t.Fatalf("request = %+v", run.requests[0])
	}
	for key, value := range want {
		if body[key] != value {
			t.Fatalf("%s = %v, want %v", key, body[key], value)
		}
	}
}

func TestCapaFailureComparisonReadsNothingRecordedAsNull(t *testing.T) {
	run := runSafetyCommand(t, 204, "", "json", "capa", "failure-comparison", safetyGUIDA, "--asset-guid", safetyGUIDB)
	if run.err != nil || strings.TrimSpace(run.stdout) != "null" || !strings.Contains(run.stderr, "No comparison is recorded") {
		t.Fatalf("run = %+v", run)
	}
	run = runSafetyCommand(t, 200, `{"beforeCount":4,"afterCount":1,"reduced":true}`, "json", "capa", "failure-comparison-capture", safetyGUIDA, "--asset-guid", safetyGUIDB)
	request := run.requests[0]
	if run.err != nil || request.method != "POST" || request.path != "/api/quality/corrective-preventive-actions/"+safetyGUIDA+"/failure-comparison" ||
		url.Values(request.query).Get("assetGuid") != safetyGUIDB || len(request.body) != 0 {
		t.Fatalf("run = %+v", run)
	}
}

func TestIncidentListTableShowsTheTenantNearMissTotal(t *testing.T) {
	run := runSafetyCommand(t, 200, `{"nearMissTotal":12,"items":[],"total":0}`, "table", "safety", "list")
	if run.err != nil || !strings.Contains(run.stdout, "Near misses reported in total: 12") {
		t.Fatalf("run = %+v", run)
	}
}
