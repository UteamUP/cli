package registry

import (
	"encoding/json"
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

const codingTestGUID = "11111111-1111-4111-8111-111111111111"

// codingRequest is what the TLS test server received for one industry-coding command.
type codingRequest struct {
	method string
	path   string
	query  url.Values
	body   map[string]any
}

// runCodingCommand executes one action of a domain against a TLS test server and returns the
// last request it received (nil when the command failed before sending), plus the command error.
func runCodingCommand(t *testing.T, domainName string, cliArgs ...string) (*codingRequest, error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	var received *codingRequest
	server := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		recorded := &codingRequest{method: request.Method, path: request.URL.Path, query: request.URL.Query()}
		raw, _ := io.ReadAll(request.Body)
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &recorded.body)
		}
		received = recorded
		response.Header().Set("Content-Type", "application/json")
		_, _ = response.Write([]byte(`{}`))
	}))
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin:   server.URL,
		AccessToken: "industry-coding-token",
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

func TestCodecatalogInsightActionsMirrorTheBackendTools(t *testing.T) {
	domain := findDomain("codecatalog")
	if domain == nil {
		t.Fatal("expected codecatalog domain to be registered")
	}
	tests := []struct {
		action, tool, method, path string
		args                       map[string]any
	}{
		{"overview", "UteamupCodecatalogOverview", "GET", "/api/codecatalog/entries/by-guid/g/overview", map[string]any{"guid": "g"}},
		{"requirements", "UteamupCodecatalogRequirements", "GET", "/api/codecatalog/entries/by-guid/g/requirements", map[string]any{"guid": "g"}},
		{"set-requirements", "UteamupCodecatalogSetRequirements", "PUT", "/api/codecatalog/entries/by-guid/g/requirements", map[string]any{"guid": "g"}},
		{"criticality-queue", "UteamupCodecatalogCriticalityQueue", "GET", "/api/codecatalog/criticality-queue", nil},
		{"update-by-guid", "UteamupCodingsystemUpdateEntryByGuid", "PUT", "/api/codecatalog/entries/by-guid/g", map[string]any{"guid": "g"}},
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on codecatalog", test.action)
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

func TestCodecatalogOverviewAndRequirementsCallTheGuidRoutes(t *testing.T) {
	for _, action := range []string{"overview", "requirements"} {
		request, err := runCodingCommand(t, "codecatalog", action, codingTestGUID)
		if err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		want := "/api/codecatalog/entries/by-guid/" + codingTestGUID + "/" + action
		if request.method != http.MethodGet || request.path != want {
			t.Fatalf("%s = %s %s, want GET %s", action, request.method, request.path, want)
		}
		if len(request.query) != 0 {
			t.Fatalf("%s leaked arguments into the query: %v", action, request.query)
		}
	}
}

func TestCodecatalogInsightActionsRejectANonGuidBeforeSending(t *testing.T) {
	for _, args := range [][]string{
		{"overview", "not-a-guid"},
		{"requirements", "../criticality-queue"},
		{"set-requirements", "00000000-0000-0000-0000-000000000000"},
	} {
		request, err := runCodingCommand(t, "codecatalog", args...)
		if err == nil {
			t.Fatalf("%v: expected a GUID validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s despite the invalid GUID", args, request.method, request.path)
		}
	}
}

func TestCodecatalogSetRequirementsSendsTheSkillsFileAndCertificates(t *testing.T) {
	const skillGUID = "22222222-2222-4222-8222-222222222222"
	const certA = "33333333-3333-4333-8333-333333333333"
	const certB = "44444444-4444-4444-8444-444444444444"
	skillsFile := filepath.Join(t.TempDir(), "skills.json")
	if err := os.WriteFile(skillsFile,
		[]byte(`[{"skillGuid":"`+skillGUID+`","minimumProficiencyLevel":3}]`), 0o600); err != nil {
		t.Fatalf("write skills file: %v", err)
	}

	request, err := runCodingCommand(t, "codecatalog", "set-requirements", codingTestGUID,
		"--skills-file", skillsFile, "--certificates", certA+","+certB)
	if err != nil {
		t.Fatalf("set-requirements: %v", err)
	}
	want := "/api/codecatalog/entries/by-guid/" + codingTestGUID + "/requirements"
	if request.method != http.MethodPut || request.path != want {
		t.Fatalf("request = %s %s, want PUT %s", request.method, request.path, want)
	}
	if _, leaked := request.body["guid"]; leaked {
		t.Errorf("the route GUID must not be repeated in the body: %v", request.body)
	}
	skills, ok := request.body["skills"].([]any)
	if !ok || len(skills) != 1 {
		t.Fatalf("skills = %#v, want one skill object", request.body["skills"])
	}
	skill, _ := skills[0].(map[string]any)
	if skill["skillGuid"] != skillGUID || skill["minimumProficiencyLevel"] != float64(3) {
		t.Errorf("skill = %#v, want skillGuid %s level 3", skill, skillGUID)
	}
	certificates, ok := request.body["certificateGuids"].([]any)
	if !ok || len(certificates) != 2 || certificates[0] != certA || certificates[1] != certB {
		t.Errorf("certificateGuids = %#v, want [%s %s]", request.body["certificateGuids"], certA, certB)
	}
}

func TestCodecatalogSetRequirementsRejectsAMalformedSkillsFile(t *testing.T) {
	skillsFile := filepath.Join(t.TempDir(), "skills.json")
	if err := os.WriteFile(skillsFile, []byte(`[{"skillGuid":`), 0o600); err != nil {
		t.Fatalf("write skills file: %v", err)
	}

	request, err := runCodingCommand(t, "codecatalog", "set-requirements", codingTestGUID, "--skills-file", skillsFile)
	if err == nil {
		t.Fatal("expected a JSON parse error for the skills file")
	}
	if request != nil {
		t.Fatalf("sent %s %s despite the malformed skills file", request.method, request.path)
	}
}

func TestCodecatalogCriticalityQueueSendsFiltersAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "codecatalog", "criticality-queue",
		"--page", "2", "--page-size", "10", "--criticality", "A", "--kind", "alert", "--search", "pump")
	if err != nil {
		t.Fatalf("criticality-queue: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/codecatalog/criticality-queue" {
		t.Fatalf("request = %s %s, want GET /api/codecatalog/criticality-queue", request.method, request.path)
	}
	want := map[string]string{"page": "2", "pageSize": "10", "criticality": "A", "kind": "alert", "search": "pump"}
	for key, value := range want {
		if got := request.query.Get(key); got != value {
			t.Errorf("query %s = %q, want %q", key, got, value)
		}
	}
}

func TestCodecatalogCriticalityQueueDefaultsToTheFirstPage(t *testing.T) {
	request, err := runCodingCommand(t, "codecatalog", "criticality-queue")
	if err != nil {
		t.Fatalf("criticality-queue: %v", err)
	}
	if request.query.Get("page") != "1" || request.query.Get("pageSize") != "25" {
		t.Errorf("query = %v, want page=1 pageSize=25", request.query)
	}
	for _, key := range []string{"criticality", "kind", "search"} {
		if request.query.Has(key) {
			t.Errorf("unset filter %q must not be sent: %v", key, request.query)
		}
	}
}

func TestCodecatalogCriticalityQueueRejectsUnknownFilters(t *testing.T) {
	for _, args := range [][]string{
		{"criticality-queue", "--criticality", "E"},
		{"criticality-queue", "--kind", "asset"},
	} {
		request, err := runCodingCommand(t, "codecatalog", args...)
		if err == nil {
			t.Fatalf("%v: expected an allowed-values error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s despite the invalid filter", args, request.method, request.path)
		}
	}
}

func TestCodecatalogUpdateByGuidClearsCriticalityAndApprovesProvisional(t *testing.T) {
	request, err := runCodingCommand(t, "codecatalog", "update-by-guid", codingTestGUID,
		"--criticality", "", "--is-provisional=false")
	if err != nil {
		t.Fatalf("update-by-guid: %v", err)
	}
	want := "/api/codecatalog/entries/by-guid/" + codingTestGUID
	if request.method != http.MethodPut || request.path != want {
		t.Fatalf("request = %s %s, want PUT %s", request.method, request.path, want)
	}
	criticality, sent := request.body["criticality"]
	if !sent || criticality != "" {
		t.Errorf("criticality = %#v (sent=%v), want an explicit empty string so the code inherits", criticality, sent)
	}
	if provisional, sent := request.body["isProvisional"]; !sent || provisional != false {
		t.Errorf("isProvisional = %#v (sent=%v), want false", provisional, sent)
	}
	for _, untouched := range []string{"name", "description", "aspect", "guid"} {
		if _, sent := request.body[untouched]; sent {
			t.Errorf("unset field %q must not be sent: %v", untouched, request.body)
		}
	}
}

func TestCodecatalogUpdateByGuidSetsAnOwnCriticalityClass(t *testing.T) {
	request, err := runCodingCommand(t, "codecatalog", "update-by-guid", codingTestGUID, "--criticality", "B")
	if err != nil {
		t.Fatalf("update-by-guid: %v", err)
	}
	if request.body["criticality"] != "B" {
		t.Errorf("criticality = %#v, want B", request.body["criticality"])
	}
	if _, sent := request.body["isProvisional"]; sent {
		t.Errorf("isProvisional must not be sent when the flag is omitted: %v", request.body)
	}
}
