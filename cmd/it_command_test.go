package cmd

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
	"github.com/uteamup/cli/internal/config"
	"github.com/uteamup/cli/internal/logging"
	"github.com/uteamup/cli/internal/registry"
)

const (
	itTestAgent    = "22222222-2222-4222-8222-222222222222"
	itTestCommand  = "33333333-3333-4333-8333-333333333333"
	itTestRevision = "44444444-4444-4444-8444-444444444444"
	itTestTenant   = "11111111-1111-4111-8111-111111111111"
)

// itCommandRig signs in to the profile "chosen" while "active" is the active one. A request
// that reaches the active profile's server fails the test.
func itCommandRig(t *testing.T, method string) (run func(args ...string) (string, error), requests *[]string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range []string{"UTEAMUP_API_BASE_URL", "UTEAMUP_TENANT_GUID"} {
		t.Setenv(name, "")
	}
	requests = &[]string{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*requests = append(*requests, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(itCommandCatalog{AgentGUID: itTestAgent, Revision: itTestRevision, CanBlock: true,
			Commands: []itCommandItem{{CommandGUID: itTestCommand, Name: "restart\x1b[2J", Version: 1, Status: "pending"}}})
	}))
	t.Cleanup(server.Close)
	wrong := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("the active profile was used instead of --profile: %s", r.URL.Path)
	}))
	t.Cleanup(wrong.Close)

	cfg := config.DefaultConfig()
	base := cfg.Profiles[cfg.ActiveProfile]
	active, chosen := base, base
	active.BaseURL, chosen.BaseURL = wrong.URL, server.URL
	chosen.TenantGUID = itTestTenant
	cfg.Profiles["active"], cfg.Profiles["chosen"], cfg.ActiveProfile = active, chosen, "active"
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, Profile: "chosen", AuthMethod: method, TenantGUID: itTestTenant,
		AccessToken: "synthetic-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	oldProfile, oldFormat, oldInsecure := profileName, outputFormat, insecure
	t.Cleanup(func() { profileName, outputFormat, insecure = oldProfile, oldFormat, oldInsecure })
	profileName, outputFormat, insecure = "chosen", "table", true

	return func(args ...string) (string, error) {
		var out bytes.Buffer
		command := newITCommandCommand(func() (*client.APIClient, error) {
			return newDomainAPIClient(logging.New(logging.LevelError), &registry.ExportConfig{})
		})
		command.SetArgs(args)
		command.SetOut(&out)
		command.SetErr(io.Discard)
		err := command.ExecuteContext(t.Context())
		return out.String(), err
	}, requests
}

func TestITCommandUsesTheChosenProfile(t *testing.T) {
	run, requests := itCommandRig(t, "login")
	digest := strings.Repeat("a", 64)
	out, err := run("list", "--agent", itTestAgent)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "\x1b") || !strings.Contains(out, itTestCommand) {
		t.Errorf("unexpected table: %q", out)
	}
	for _, args := range [][]string{
		{"approve", "--agent", itTestAgent, "--command", itTestCommand, "--revision", itTestRevision, "--sha256", digest},
		{"block", "--agent", itTestAgent, "--command", itTestCommand},
		{"block", "--agent", itTestAgent},
	} {
		if _, err = run(args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	path := "/api/itmanagement/agents/" + itTestAgent + "/commands"
	want := []string{
		"GET " + path,
		"POST " + path + "/" + itTestCommand + `/approve {"revision":"` + itTestRevision + `","sha256":"` + digest + `"}`, "GET " + path,
		"POST " + path + "/" + itTestCommand + "/block", "GET " + path,
		"POST " + path + "/block", "GET " + path,
	}
	if got := strings.Join(*requests, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("requests:\n%s\nwant:\n%s", got, strings.Join(want, "\n"))
	}
}

func TestITCommandRefusesBeforeSending(t *testing.T) {
	run, requests := itCommandRig(t, "apikey")
	if _, err := run("block", "--agent", itTestAgent); err == nil || !strings.Contains(err.Error(), "signed-in person") {
		t.Errorf("an API key could block: %v", err)
	}
	if _, err := run("approve", "--agent", itTestAgent, "--command", itTestCommand, "--revision", itTestRevision,
		"--sha256", strings.Repeat("a", 64)); err == nil || !strings.Contains(err.Error(), "signed-in person") {
		t.Errorf("an API key could approve: %v", err)
	}

	run, more := itCommandRig(t, "login")
	if _, err := run("block", "--agent", itTestAgent, "--command", ""); err == nil {
		t.Error("an empty --command blocked the whole server")
	}
	if len(*requests)+len(*more) != 0 {
		t.Errorf("sent: %v %v", *requests, *more)
	}
}

func TestITCommandsShareTheReleasedAlias(t *testing.T) {
	for line, want := range map[string]struct {
		path  string
		local bool
	}{
		"it alerts":          {"uteamup itmanagement alerts", false},
		"it command approve": {"uteamup itmanagement command approve", false},
		"it command block":   {"uteamup itmanagement command block", false},
		"it agent allow add": {"uteamup itmanagement agent allow add", true},
	} {
		cmd, _, err := rootCmd.Find(strings.Fields(line))
		if err != nil || cmd.CommandPath() != want.path || isLocalOnly(cmd) != want.local {
			t.Errorf("%s: found %s, local only %t, %v", line, cmd.CommandPath(), isLocalOnly(cmd), err)
		}
	}
}

// Without a login the root check would end the process, so returning at all is the proof.
func TestITAllowAddNeedsNoLogin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cmd, _, err := rootCmd.Find([]string{"it", "agent", "allow", "add"})
	if err != nil {
		t.Fatal(err)
	}
	if err = rootCmd.PersistentPreRunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
}
