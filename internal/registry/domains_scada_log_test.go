package registry

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

// uploadRequest is what the TLS test server received for one multipart upload command.
type uploadRequest struct {
	method, path string
	query        url.Values
	fields       url.Values
	fileField    string
	fileName     string
	fileContent  string
}

// runUploadCommand executes one upload action against a TLS test server and returns the
// parsed multipart request (nil when the command failed before sending).
func runUploadCommand(t *testing.T, domainName string, cliArgs ...string) (*uploadRequest, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	var received *uploadRequest
	server := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		recorded := &uploadRequest{method: request.Method, path: request.URL.Path, query: request.URL.Query()}
		if err := request.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parsing multipart form: %v", err)
		} else {
			recorded.fields = url.Values(request.MultipartForm.Value)
			for field, files := range request.MultipartForm.File {
				recorded.fileField = field
				recorded.fileName = files[0].Filename
				file, _ := files[0].Open()
				content, _ := io.ReadAll(file)
				_ = file.Close()
				recorded.fileContent = string(content)
			}
		}
		received = recorded
		response.Header().Set("Content-Type", "application/json")
		_, _ = response.Write([]byte(`{}`))
	}))
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:   server.URL,
		AccessToken: "upload-token",
		ExpiresAt:   time.Now().Add(time.Hour),
		TenantGUID:  "55555555-5555-4555-8555-555555555555",
	}); err != nil {
		t.Fatalf("save test token: %v", err)
	}

	domain := findDomain(domainName)
	if domain == nil {
		t.Fatalf("%s domain not registered", domainName)
	}
	apiClient := client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError))
	format := "json"
	command := buildDomainCommand(domain, func() (*client.APIClient, error) { return apiClient, nil },
		logging.New(logging.LevelError), &format, &ExportConfig{})
	command.SilenceErrors = true
	command.SilenceUsage = true
	command.SetArgs(cliArgs)
	err := command.Execute()
	return received, err
}

func writeUploadFixture(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestScadaLogActionsMirrorTheBackendRoutes(t *testing.T) {
	tests := []struct {
		action, tool, method, path string
		args                       map[string]any
	}{
		{"imports", "UteamupScadaLogImportList", "GET", "/api/scadalog/imports", nil},
		{"import", "UteamupScadaLogImport", "POST", "/api/scadalog/imports", nil},
		{"alarms", "UteamupScadaLogAlarmList", "GET", "/api/scadalog/alarms", nil},
		{"alarm-systems", "UteamupScadaLogAlarmSystems", "GET", "/api/scadalog/alarms/systems", nil},
		{"acknowledge", "UteamupScadaLogAlarmAcknowledge", "POST", "/api/scadalog/alarms/acknowledge", nil},
		{"tags", "UteamupScadaLogTagList", "GET", "/api/scadalog/tags", nil},
		{"tag-import", "UteamupScadaLogTagImport", "POST", "/api/scadalog/tags/import", nil},
		{"tag-update", "UteamupScadaLogTagUpdate", "PUT", "/api/scadalog/tags/" + codingTestGUID, map[string]any{"tagGuid": codingTestGUID}},
	}
	domain := findDomain("scada-log")
	if domain == nil {
		t.Fatal("expected scada-log domain to be registered")
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on scada-log", test.action)
			}
			if action.ToolName != test.tool {
				t.Errorf("ToolName = %q, want %q", action.ToolName, test.tool)
			}
			if action.HTTPMethod != test.method {
				t.Errorf("HTTPMethod = %q, want %q", action.HTTPMethod, test.method)
			}
			args := test.args
			if args == nil {
				args = map[string]any{}
			}
			if path, _ := buildRESTPath(domain, *action, args); path != test.path {
				t.Errorf("path = %q, want %q", path, test.path)
			}
		})
	}
}

func TestScadaLogImportSendsTheFileAndMetadataAsFormFields(t *testing.T) {
	logPath := writeUploadFixture(t, "alarms.csv", "04.03;15:14:02;K;042 MAV10CP001 Pressure Oil system min min < 1.5Barg")
	request, err := runUploadCommand(t, "scada-log", "import", "--file", logPath,
		"--clock-source", "M+M PLC", "--year", "2026", "--clock-offset-seconds=-720",
		"--clock-offset-reference", "NTP", "--atmospheric-pressure-bar", "1.013", "--trip-alarm-numbers", "42,57")
	if err != nil {
		t.Fatalf("scada-log import: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/scadalog/imports" {
		t.Fatalf("request = %s %s, want POST /api/scadalog/imports", request.method, request.path)
	}
	if len(request.query) != 0 {
		t.Errorf("metadata leaked to the query string: %v", request.query)
	}
	if request.fileField != "file" || request.fileName != "alarms.csv" {
		t.Errorf("file part = %q %q, want file alarms.csv", request.fileField, request.fileName)
	}
	want := map[string]string{
		"ClockSource": "M+M PLC", "Year": "2026", "ClockOffsetSeconds": "-720",
		"ClockOffsetReference": "NTP", "AtmosphericPressureBar": "1.013", "TripAlarmNumbers": "42,57",
	}
	for key, value := range want {
		if got := request.fields.Get(key); got != value {
			t.Errorf("field %s = %q, want %q", key, got, value)
		}
	}
	if _, sent := request.fields["TripReason"]; sent {
		t.Errorf("TripReason = %q, want it omitted", request.fields.Get("TripReason"))
	}
}

func TestScadaLogImportRequiresFileClockSourceAndYear(t *testing.T) {
	logPath := writeUploadFixture(t, "alarms.txt", "15:14:02  trip")
	cases := [][]string{
		{"import", "--clock-source", "PLC", "--year", "2026"},
		{"import", "--file", logPath, "--year", "2026"},
		{"import", "--file", logPath, "--clock-source", "PLC"},
	}
	for _, args := range cases {
		request, err := runUploadCommand(t, "scada-log", args...)
		if err == nil {
			t.Fatalf("%v: expected a missing required flag error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}

func TestScadaLogImportRejectsAnInvalidPressureBeforeSending(t *testing.T) {
	logPath := writeUploadFixture(t, "alarms.txt", "15:14:02  trip")
	request, err := runUploadCommand(t, "scada-log", "import", "--file", logPath,
		"--clock-source", "PLC", "--year", "2026", "--atmospheric-pressure-bar", "1,013")
	if err == nil {
		t.Fatal("expected a decimal validation error")
	}
	if request != nil {
		t.Fatalf("sent %s %s despite the invalid decimal", request.method, request.path)
	}
}

func TestScadaLogTagImportSendsTheCsv(t *testing.T) {
	csvPath := writeUploadFixture(t, "tags.csv", "KKS;PIN;Label\nMAV10CP001;1;Oil pressure")
	request, err := runUploadCommand(t, "scada-log", "tag-import", "--file", csvPath)
	if err != nil {
		t.Fatalf("tag-import: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/scadalog/tags/import" {
		t.Fatalf("request = %s %s, want POST /api/scadalog/tags/import", request.method, request.path)
	}
	if request.fileField != "file" || request.fileContent != "KKS;PIN;Label\nMAV10CP001;1;Oil pressure" {
		t.Errorf("file part = %q %q", request.fileField, request.fileContent)
	}
}

func TestScadaLogAlarmsSendsFiltersAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "scada-log", "alarms", "--import-guid", codingTestGUID,
		"--code-guid", timelineTestEventGUID, "--trip-only", "--unacknowledged-only", "--page", "2", "--page-size", "200")
	if err != nil {
		t.Fatalf("alarms: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/scadalog/alarms" {
		t.Fatalf("request = %s %s, want GET /api/scadalog/alarms", request.method, request.path)
	}
	want := map[string]string{
		"importGuid": codingTestGUID, "codeGuid": timelineTestEventGUID, "tripOnly": "true",
		"unacknowledgedOnly": "true", "page": "2", "pageSize": "200",
	}
	for key, value := range want {
		if got := request.query.Get(key); got != value {
			t.Errorf("query %s = %q, want %q", key, got, value)
		}
	}
}

func TestScadaLogAlarmsSendsIncludeChildCodesOnlyWhenAsked(t *testing.T) {
	request, err := runCodingCommand(t, "scada-log", "alarms", "--code-guid", codingTestGUID, "--include-child-codes")
	if err != nil {
		t.Fatalf("alarms: %v", err)
	}
	if got := request.query.Get("includeChildCodes"); got != "true" {
		t.Errorf("query includeChildCodes = %q, want true", got)
	}
	request, err = runCodingCommand(t, "scada-log", "alarms", "--code-guid", codingTestGUID)
	if err != nil {
		t.Fatalf("alarms: %v", err)
	}
	if _, sent := request.query["includeChildCodes"]; sent {
		t.Errorf("includeChildCodes = %q, want it omitted", request.query.Get("includeChildCodes"))
	}
}

func TestScadaLogAlarmSystemsSendsFiltersAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "scada-log", "alarm-systems", "--import-guid", codingTestGUID, "--trip-only", "--unacknowledged-only")
	if err != nil {
		t.Fatalf("alarm-systems: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/scadalog/alarms/systems" {
		t.Fatalf("request = %s %s, want GET /api/scadalog/alarms/systems", request.method, request.path)
	}
	want := map[string]string{"importGuid": codingTestGUID, "tripOnly": "true", "unacknowledgedOnly": "true"}
	for key, value := range want {
		if got := request.query.Get(key); got != value {
			t.Errorf("query %s = %q, want %q", key, got, value)
		}
	}
	if _, sent := request.query["codeGuid"]; sent {
		t.Error("alarm-systems must not send a code filter")
	}
}

func TestScadaLogAlarmSystemsRejectsAnInvalidImportGuid(t *testing.T) {
	request, err := runCodingCommand(t, "scada-log", "alarm-systems", "--import-guid", "nope")
	if err == nil {
		t.Fatal("expected a GUID validation error")
	}
	if request != nil {
		t.Fatalf("sent %s %s despite the invalid GUID", request.method, request.path)
	}
}

func TestScadaLogAlarmsRejectsAnInvalidImportGuid(t *testing.T) {
	request, err := runCodingCommand(t, "scada-log", "alarms", "--import-guid", "nope")
	if err == nil {
		t.Fatal("expected a GUID validation error")
	}
	if request != nil {
		t.Fatalf("sent %s %s despite the invalid GUID", request.method, request.path)
	}
}

func TestScadaLogAcknowledgeSendsTheAlarmGuids(t *testing.T) {
	request, err := runCodingCommand(t, "scada-log", "acknowledge", "--alarm-guids", codingTestGUID+","+timelineTestEventGUID)
	if err != nil {
		t.Fatalf("acknowledge: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/scadalog/alarms/acknowledge" {
		t.Fatalf("request = %s %s, want POST /api/scadalog/alarms/acknowledge", request.method, request.path)
	}
	guids, ok := request.body["alarmGuids"].([]any)
	if !ok || len(guids) != 2 || guids[0] != codingTestGUID || guids[1] != timelineTestEventGUID {
		t.Errorf("alarmGuids = %#v, want [%s %s]", request.body["alarmGuids"], codingTestGUID, timelineTestEventGUID)
	}
}

func TestScadaLogAcknowledgeRequiresAlarmGuids(t *testing.T) {
	request, err := runCodingCommand(t, "scada-log", "acknowledge")
	if err == nil {
		t.Fatal("expected a missing --alarm-guids error")
	}
	if request != nil {
		t.Fatalf("sent %s %s without alarm GUIDs", request.method, request.path)
	}
}

func TestScadaLogTagUpdateSendsLimitsAsExactNumbers(t *testing.T) {
	request, err := runCodingCommand(t, "scada-log", "tag-update", codingTestGUID, "--tag", "MAV10CP001",
		"--code-guid", timelineTestEventGUID, "--pressure-basis", "gauge", "--trip-min-min", "1.5",
		"--alarm-min", "2", "--unit", "bar", "--time-delay-seconds", "5")
	if err != nil {
		t.Fatalf("tag-update: %v", err)
	}
	if request.method != http.MethodPut || request.path != "/api/scadalog/tags/"+codingTestGUID {
		t.Fatalf("request = %s %s, want PUT /api/scadalog/tags/%s", request.method, request.path, codingTestGUID)
	}
	want := map[string]any{
		"tag": "MAV10CP001", "codeGuid": timelineTestEventGUID, "pressureBasis": "gauge",
		"tripMinMin": 1.5, "alarmMin": float64(2), "unit": "bar", "timeDelaySeconds": float64(5),
	}
	for key, value := range want {
		if request.body[key] != value {
			t.Errorf("body %s = %#v, want %#v", key, request.body[key], value)
		}
	}
	if _, leaked := request.body["tagGuid"]; leaked {
		t.Errorf("tagGuid leaked into the body: %#v", request.body)
	}
}

func TestScadaLogTagUpdateRejectsAnUnknownPressureBasis(t *testing.T) {
	request, err := runCodingCommand(t, "scada-log", "tag-update", codingTestGUID, "--tag", "MAV10CP001", "--pressure-basis", "psi")
	if err == nil {
		t.Fatal("expected a pressure basis validation error")
	}
	if request != nil {
		t.Fatalf("sent %s %s despite the unknown pressure basis", request.method, request.path)
	}
}
