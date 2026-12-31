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
	complianceSchedule = "11111111-1111-4111-8111-111111111111"
	complianceResult   = "22222222-2222-4222-8222-222222222222"
	complianceDocument = "33333333-3333-4333-8333-333333333333"
)

// runCompliance executes one command against a local server and returns the
// request it sent (empty method when nothing was sent), stderr and the error.
func runCompliance(t *testing.T, domain, reply string, args ...string) (method, path string, body map[string]any, stderr string, err error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		data, _ := io.ReadAll(r.Body)
		if len(data) > 0 {
			if jsonErr := json.Unmarshal(data, &body); jsonErr != nil {
				t.Errorf("body: %v", jsonErr)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reply))
	}))
	defer server.Close()
	if saveErr := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "isolated-test-token", ExpiresAt: time.Now().Add(time.Hour)}); saveErr != nil {
		t.Fatal(saveErr)
	}
	logger := logging.New(logging.LevelError)
	format := "json"
	cmd := buildDomainCommand(findDomain(domain), func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{}, logger), nil
	}, logger, &format, nil)
	var errOut bytes.Buffer
	cmd.SetErr(&errOut)
	cmd.SetOut(io.Discard)
	cmd.SilenceUsage = true
	cmd.SetArgs(args)
	err = cmd.Execute()
	return method, path, body, errOut.String(), err
}

func TestComplianceResultCommandsMatchTheBackendContract(t *testing.T) {
	for domain, base := range map[string]string{
		"asset-calibration":   "/api/assetcalibration/by-guid/",
		"asset-certification": "/api/assetcertification/by-guid/",
	} {
		t.Run(domain, func(t *testing.T) {
			results := base + complianceSchedule + "/results"
			method, path, _, _, err := runCompliance(t, domain, `{"results":[]}`, "results", complianceSchedule)
			if err != nil || method != "GET" || path != results {
				t.Fatalf("results sent %s %s, err %v", method, path, err)
			}

			method, path, body, stderr, err := runCompliance(t, domain, `{"alreadyRecorded":false}`, "record", complianceSchedule,
				"--outcome", "Pass", "--performed-at", "2026-12-31", "--measured-value", "10.02 bar", "--notes", "ok",
				"--equipment-used", "gauge", "--certificate-number", "C-1",
				"--certificate-document-guid", complianceDocument, "--workorder-guid", complianceResult)
			if err != nil || method != "POST" || path != results || stderr != "" {
				t.Fatalf("record sent %s %s, stderr %q, err %v", method, path, stderr, err)
			}
			want := map[string]any{"outcome": "Pass", "performedAt": "2026-12-31", "measuredValue": "10.02 bar", "notes": "ok",
				"equipmentUsed": "gauge", "certificateNumber": "C-1", "certificateDocumentGuid": complianceDocument, "workorderGuid": complianceResult}
			if len(body) != len(want) {
				t.Fatalf("record body = %v", body)
			}
			for key, value := range want {
				if body[key] != value {
					t.Errorf("body[%s] = %v, want %v", key, body[key], value)
				}
			}

			method, path, body, _, err = runCompliance(t, domain, `{}`, "attach-certificate", complianceSchedule, complianceResult,
				"--certificate-document-guid", complianceDocument)
			if err != nil || method != "PUT" || path != results+"/"+complianceResult+"/certificate" {
				t.Fatalf("attach sent %s %s, err %v", method, path, err)
			}
			if len(body) != 1 || body["certificateDocumentGuid"] != complianceDocument {
				t.Fatalf("attach body = %v", body)
			}
		})
	}
}

func TestComplianceRecordOmitsWhatTheCallerDidNotState(t *testing.T) {
	_, _, body, _, err := runCompliance(t, "asset-calibration", `{}`, "record", complianceSchedule, "--outcome", "Fail")
	if err != nil || len(body) != 1 || body["outcome"] != "Fail" {
		t.Fatalf("body = %v, err %v", body, err)
	}
}

func TestComplianceRecordReportsARepeatAsSuccess(t *testing.T) {
	_, _, _, stderr, err := runCompliance(t, "asset-certification", `{"alreadyRecorded":true}`, "record", complianceSchedule, "--outcome", "Pass")
	if err != nil || !strings.Contains(stderr, "Already recorded") {
		t.Fatalf("stderr = %q, err %v", stderr, err)
	}
}

func TestComplianceCommandsRejectBadInputBeforeSending(t *testing.T) {
	for name, args := range map[string][]string{
		"no outcome":         {"record", complianceSchedule},
		"unknown outcome":    {"record", complianceSchedule, "--outcome", "pass"},
		"no schedule":        {"record", "--outcome", "Pass"},
		"integer schedule":   {"record", "42", "--outcome", "Pass"},
		"empty schedule":     {"results", emptyUUIDValue},
		"ambiguous date":     {"record", complianceSchedule, "--outcome", "Pass", "--performed-at", "31/12/2026"},
		"time without zone":  {"record", complianceSchedule, "--outcome", "Pass", "--performed-at", "2026-12-31T10:00:00"},
		"no document":        {"attach-certificate", complianceSchedule, complianceResult},
		"no result":          {"attach-certificate", complianceSchedule, "--certificate-document-guid", complianceDocument},
		"unexpected extra":   {"results", complianceSchedule, complianceResult},
		"malformed document": {"attach-certificate", complianceSchedule, complianceResult, "--certificate-document-guid", "x"},
	} {
		t.Run(name, func(t *testing.T) {
			method, _, _, _, err := runCompliance(t, "asset-calibration", `{}`, args...)
			if err == nil || method != "" {
				t.Fatalf("sent %q, err %v", method, err)
			}
		})
	}
}

func TestStatutoryIntervalHasNoCommand(t *testing.T) {
	for _, name := range []string{"asset-calibration", "asset-certification"} {
		for _, action := range findDomain(name).Actions {
			if strings.Contains(strings.ToLower(action.Name+action.RESTPath+action.ToolName), "statutory") {
				t.Errorf("%s %s must stay with a signed-in person", name, action.Name)
			}
		}
	}
}

func TestComplianceToolNamesMirrorMCP(t *testing.T) {
	for prefix, name := range map[string]string{"uteamup_assetcalibration": "asset-calibration", "uteamup_assetcertification": "asset-certification"} {
		tools := map[string]bool{}
		for _, action := range findDomain(name).Actions {
			tools[mcpToolName(action.ToolName)] = true
		}
		for _, suffix := range []string{"_results", "_record_result", "_attach_certificate"} {
			if !tools[prefix+suffix] {
				t.Errorf("%s%s has no command", prefix, suffix)
			}
		}
	}
}
