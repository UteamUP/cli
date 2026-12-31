package registry

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/logging"
)

const (
	portalTenantGUID  = "11111111-1111-4111-8111-111111111111"
	portalRequestGUID = "22222222-2222-4222-8222-222222222222"
	portalOtherTenant = "33333333-3333-4333-8333-333333333333"
)

func portalTestJWT(t *testing.T, claims map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	return encode([]byte(`{"alg":"HS256"}`)) + "." + encode(payload) + ".signature"
}

func portalCustomerClaims() map[string]any {
	return map[string]any{"sub": "customer-account", "principal_type": "customer", "tenant_guid": portalTenantGUID}
}

type portalRun struct {
	stdout, stderr string
	requests       []*http.Request
	bodies         []map[string]any
	err            error
}

// runPortal executes "portal <args>" through the real command tree against a fake backend.
func runPortal(t *testing.T, claims map[string]any, selectedTenant string, status int, response string, export *ExportConfig, args ...string) portalRun {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	var run portalRun
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if r.Method == http.MethodPost {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
		}
		run.requests = append(run.requests, r)
		run.bodies = append(run.bodies, body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: portalTestJWT(t, claims),
		AuthMethod: "login", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	format := "json"
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logger).WithTenant(selectedTenant), nil
	}
	command := buildDomainCommand(findDomain("portal"), factory, logger, &format, export)
	command.SilenceErrors, command.SilenceUsage = true, true
	var stderr strings.Builder
	command.SetErr(&stderr)
	command.SetArgs(args)
	run.stdout = captureRegistryStdout(t, func() { run.err = command.Execute() })
	run.stderr = stderr.String()
	return run
}

func TestPortalReadsUseTheCustomersOwnRoutesAndCompany(t *testing.T) {
	for _, test := range []struct {
		path string
		args []string
	}{
		{"/api/customer-portal/requests", []string{"requests", "list"}},
		{"/api/customer-portal/requests/" + portalRequestGUID, []string{"requests", "get", portalRequestGUID}},
		{"/api/customer-portal/appointments", []string{"visits", "list"}},
	} {
		t.Run(strings.Join(test.args[:2], " "), func(t *testing.T) {
			run := runPortal(t, portalCustomerClaims(), "", http.StatusOK, `[{"status":"submitted"}]`, nil, test.args...)
			if run.err != nil {
				t.Fatal(run.err)
			}
			if len(run.requests) != 1 {
				t.Fatalf("requests = %d, want 1", len(run.requests))
			}
			request := run.requests[0]
			if request.Method != http.MethodGet || request.URL.Path != test.path || request.URL.RawQuery != "" {
				t.Errorf("request = %s %s", request.Method, request.URL)
			}
			// The saved session has no tenant, so the header can only come from the signed token.
			if got := request.Header.Get("X-Tenant-Guid"); got != portalTenantGUID {
				t.Errorf("X-Tenant-Guid = %q", got)
			}
			if !json.Valid([]byte(run.stdout)) || !strings.Contains(run.stdout, "submitted") {
				t.Errorf("-o json output = %q", run.stdout)
			}
		})
	}
}

func TestPortalRequestCreateSendsOnlyTheCustomersFields(t *testing.T) {
	run := runPortal(t, portalCustomerClaims(), "", http.StatusCreated, `{"externalGuid":"`+portalRequestGUID+`"}`, nil,
		"requests", "create", "--description", "The door does not close", "--priority-hint", "3", "--location-guid", portalRequestGUID)
	if run.err != nil {
		t.Fatal(run.err)
	}
	if len(run.requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(run.requests))
	}
	request, body := run.requests[0], run.bodies[0]
	if request.Method != http.MethodPost || request.URL.Path != "/api/customer-portal/requests" {
		t.Errorf("request = %s %s", request.Method, request.URL)
	}
	if len(body) != 3 || body["description"] != "The door does not close" || body["priorityHint"] != float64(3) || body["locationGuid"] != portalRequestGUID {
		t.Errorf("body = %v", body)
	}
	key := request.Header.Get("Idempotency-Key")
	if !uuidValuePattern.MatchString(key) || !strings.Contains(run.stderr, key) {
		t.Errorf("generated key %q was not sent and printed: %q", key, run.stderr)
	}
}

func TestPortalRefusesSessionsThatAreNotPortalCustomers(t *testing.T) {
	for name, claims := range map[string]map[string]any{
		"employee": {"sub": "employee-account"},
		"API key":  {"sub": "apikey-" + portalTenantGUID, "AuthType": "ApiKey", "TenantGuid": portalTenantGUID},
	} {
		t.Run(name, func(t *testing.T) {
			for _, args := range [][]string{
				{"requests", "list"}, {"requests", "get", portalRequestGUID},
				{"requests", "create", "--description", "Must not be sent"}, {"visits", "list"},
			} {
				run := runPortal(t, claims, "", http.StatusOK, `[]`, nil, args...)
				var authErr *clierrors.AuthError
				if !errors.As(run.err, &authErr) || !strings.Contains(run.err.Error(), "not signed in as a portal customer") {
					t.Errorf("%v: error = %v", args, run.err)
				}
				if len(run.requests) != 0 || run.stdout != "" {
					t.Errorf("%v: requests = %d, output = %q", args, len(run.requests), run.stdout)
				}
			}
		})
	}
}

func TestPortalRefusesAnotherSelectedCompany(t *testing.T) {
	run := runPortal(t, portalCustomerClaims(), portalOtherTenant, http.StatusOK, `[]`, nil, "requests", "list")
	if run.err == nil || !strings.Contains(run.err.Error(), "UTEAMUP_TENANT_GUID") || len(run.requests) != 0 {
		t.Fatalf("error = %v, requests = %d", run.err, len(run.requests))
	}
}

func TestPortalExplainsMissingAccessAndKeepsTheAPIError(t *testing.T) {
	for status, want := range map[int]string{
		http.StatusForbidden:    "ask the company that invited you",
		http.StatusUnauthorized: "ut login",
	} {
		run := runPortal(t, portalCustomerClaims(), "", status, `{"title":"Portal request failed"}`, nil, "visits", "list")
		var apiErr *clierrors.APIError
		if !errors.As(run.err, &apiErr) || apiErr.StatusCode != status || !strings.Contains(run.err.Error(), want) {
			t.Errorf("%d: error = %v", status, run.err)
		}
	}
}

func TestPortalExportsKeepRequestsAndVisitsApart(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "exports")
	for _, group := range []string{"requests", "visits"} {
		if run := runPortal(t, portalCustomerClaims(), "", http.StatusOK, `[]`, &ExportConfig{Enabled: true, Dir: dir}, group, "list"); run.err != nil {
			t.Fatal(run.err)
		}
	}
	assertOnlyFiles(t, dir, "portal_requests_list.json", "portal_visits_list.json")
}

// The employee commands must not turn into customer commands.
func TestOnlyThePortalDomainIsForCustomers(t *testing.T) {
	for _, domain := range DefaultRegistry.Domains() {
		for _, action := range domain.Actions {
			if action.CustomerPortal != (domain.Name == "portal") {
				t.Errorf("%s %s: CustomerPortal = %v", domain.Name, action.Name, action.CustomerPortal)
			}
		}
	}
}
