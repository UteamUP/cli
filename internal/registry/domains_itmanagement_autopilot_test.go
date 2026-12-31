package registry

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/uteamup/cli/internal/output"
)

func TestITAutopilotCommandsSendTheContractRequest(t *testing.T) {
	base := "/api/itmanagement/autopilot"
	cases := []struct {
		args   []string
		method string
		path   string
		query  string
	}{
		{[]string{"status"}, http.MethodGet, base, ""},
		{[]string{"log"}, http.MethodGet, base + "/log", "page=1&pageSize=25"},
		{[]string{"log", "--page", "3", "--page-size", "100"}, http.MethodGet, base + "/log", "page=3&pageSize=100"},
		{[]string{"stop"}, http.MethodPost, base + "/stop", ""},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			request, err := runCodingCommand(t, "itmanagement", append([]string{"autopilot"}, tc.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			if request == nil {
				t.Fatal("no request was sent")
			}
			if request.method != tc.method || request.path != tc.path || request.query.Encode() != tc.query || len(request.body) != 0 {
				t.Errorf("request = %s %s?%s %v, want %s %s?%s without a body",
					request.method, request.path, request.query.Encode(), request.body, tc.method, tc.path, tc.query)
			}
		})
	}
}

func TestITAutopilotCommandsRejectInvalidInputBeforeSending(t *testing.T) {
	for _, args := range [][]string{{"status", "extra"}, {"log", "2"}, {"log", "--page", "two"}, {"stop", "extra"}, {"stop", "--resume"}} {
		request, err := runCodingCommand(t, "itmanagement", append([]string{"autopilot"}, args...)...)
		if err == nil || request != nil {
			t.Errorf("%v: err = %v, request = %v; want an error and no request", args, err, request)
		}
	}
}

// Only a person signed in on the web may give, change or resume a mandate, so no command may reach those routes.
func TestITAutopilotCannotGiveChangeOrResumeAMandate(t *testing.T) {
	got := map[string]string{}
	for _, domain := range DefaultRegistry.Domains() {
		for _, action := range domain.Actions {
			if action.Group == "autopilot" || strings.Contains(action.RESTPath, "autopilot") || strings.Contains(action.ToolName, "Autopilot") {
				got[action.Name] = action.HTTPMethod + " " + action.RESTPath
			}
		}
	}
	want := map[string]string{"status": "GET autopilot", "log": "GET autopilot/log", "stop": "POST autopilot/stop"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("autopilot commands = %v, want only %v", got, want)
	}
}

func TestITAutopilotStatusTableShowsBothLevelsAndTheReason(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = writer
	printErr := output.Print(output.ParseFormat("table"),
		json.RawMessage(`{"version":2,"level":"run","effectiveLevel":"suggest","code":"personLeft"}`))
	os.Stdout = original
	_ = writer.Close()
	text, _ := io.ReadAll(reader)
	if printErr != nil {
		t.Fatal(printErr)
	}
	for _, line := range []string{`level:\s+run`, `effectiveLevel:\s+suggest`, `code:\s+personLeft`} {
		if !regexp.MustCompile(`(?m)^` + line + `\s*$`).Match(text) {
			t.Errorf("status table is missing %q:\n%s", line, text)
		}
	}
}
