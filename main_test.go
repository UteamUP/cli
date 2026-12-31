package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/config"
)

const runMainEnv = "UTEAMUP_TEST_RUN_MAIN"

// TestMain lets a test start this binary again as the real CLI, so the tests
// below see the actual arguments, output streams and process exit code.
func TestMain(m *testing.M) {
	if os.Getenv(runMainEnv) == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

const (
	checkGUID   = "2bf89d84-12d8-42c6-87e6-acba61d4c983"
	checkRun    = "7d0a2f52-0f0e-4c5e-9b57-0a5f5b1f6a11"
	checkDraft  = "3c1f7e64-7a55-4d0e-8a0b-6f2f0c9d2b22"
	checkTenant = "11111111-1111-4111-8111-111111111111"
	cleanAnswer = `{"status":"clean","version":"v1","shadow":true,"checkedCount":2,"findings":[],"preview":[]}`
)

type checkServer struct {
	mu       sync.Mutex
	status   int
	answer   string
	requests []string
}

func (s *checkServer) respond(status int, answer string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.answer, s.requests = status, answer, nil
}

func (s *checkServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.requests...)
}

func (s *checkServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = append(s.requests, r.Method+" "+r.URL.RequestURI()+" "+r.Header.Get("Authorization")+" "+r.Header.Get("X-Tenant-Guid"))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(s.status)
	_, _ = w.Write([]byte(s.answer))
}

func startCheckServer(t *testing.T) *checkServer {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, name := range []string{"UTEAMUP_API_BASE_URL", "UTEAMUP_TENANT_GUID", "UTEAMUP_LOG_LEVEL", "LC_ALL", "LC_MESSAGES", "LANG"} {
		t.Setenv(name, "")
	}
	state := &checkServer{}
	server := httptest.NewTLSServer(state)
	t.Cleanup(server.Close)

	cfg := config.DefaultConfig()
	profile := cfg.Profiles[cfg.ActiveProfile]
	profile.BaseURL = server.URL
	cfg.Profiles[cfg.ActiveProfile] = profile
	other := profile
	other.BaseURL = "https://other.example.test"
	cfg.Profiles["other"] = other
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	if err := auth.SaveToken(&auth.TokenData{
		APIOrigin: server.URL, Profile: cfg.ActiveProfile, AccessToken: "user-token", AuthMethod: "login",
		ExpiresAt: time.Now().Add(time.Hour), TenantGUID: checkTenant,
		DedicatedResolved: true, DedicatedTenantGUID: checkTenant,
	}); err != nil {
		t.Fatal(err)
	}
	return state
}

func runCLI(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	command := exec.Command(os.Args[0], append([]string{"--insecure"}, args...)...)
	command.Env = append(os.Environ(), runMainEnv+"=1")
	var out, errOut bytes.Buffer
	command.Stdout, command.Stderr = &out, &errOut
	if err := command.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	return out.String(), errOut.String(), code
}

func TestCheckProcessExitCodesAndJSON(t *testing.T) {
	server := startCheckServer(t)
	for _, tc := range []struct {
		name, answer, status string
		code                 int
	}{
		{"clean", cleanAnswer, "clean", 0},
		{"blocked", `{"status":"blocked","version":"v1","shadow":false,"checkedCount":1,"findings":[{"code":"PC004","workorderGuid":"` + checkGUID + `"}],"preview":[]}`, "blocked", 3},
		{"waived", `{"status":"waived","version":"v1","shadow":false,"checkedCount":1,"findings":[],"preview":[],"waivers":[{"code":"PC001","approvedByName":"Anna","approvedAtUtc":"2027-01-11T09:30:00Z"}]}`, "waived", 3},
		{"incomplete", `{"status":"incomplete","version":"v1","shadow":true,"checkedCount":1,"findings":[{"code":"PC006","workorderGuid":"` + checkGUID + `","action":"completeData"}],"preview":[]}`, "incomplete", 4},
		{"nothing checked", `{"status":"clean","version":"v1","shadow":true,"checkedCount":0,"findings":[],"preview":[]}`, "incomplete", 4},
		{"no version", `{"status":"clean","shadow":true,"checkedCount":3,"findings":[],"preview":[]}`, "incomplete", 4},
		{"unknown code", `{"status":"clean","version":"v1","shadow":true,"checkedCount":3,"findings":[{"code":"PC999"}],"preview":[]}`, "blocked", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server.respond(http.StatusOK, tc.answer)
			stdout, stderr, code := runCLI(t, "check", "week", "2027-W03", "--format", "json")
			if code != tc.code || stderr != "" {
				t.Fatalf("exit = %d, want %d, stderr = %q", code, tc.code, stderr)
			}
			decoder := json.NewDecoder(strings.NewReader(stdout))
			var result map[string]any
			if err := decoder.Decode(&result); err != nil {
				t.Fatalf("stdout = %q: %v", stdout, err)
			}
			if decoder.More() || result["status"] != tc.status {
				t.Fatalf("want one JSON result with status %q, got %q", tc.status, stdout)
			}
		})
	}
}

func TestCheckProcessSelectsOneTarget(t *testing.T) {
	server := startCheckServer(t)
	for _, tc := range []struct {
		query string
		args  []string
	}{
		{"week=2027-W03", []string{"week", "2027-W03"}},
		{"runGuid=" + checkRun + "&week=2027-W03", []string{"week", "2027-W03", "--run", strings.ToUpper(checkRun)}},
		{"draftGuid=" + checkDraft + "&week=2027-W03", []string{"week", "2027-W03", "--draft", checkDraft}},
		{"workorderGuid=" + checkGUID, []string{"workorder", checkGUID}},
		{"planGuid=" + checkGUID, []string{"plan", checkGUID}},
	} {
		server.respond(http.StatusOK, cleanAnswer)
		if _, stderr, code := runCLI(t, append([]string{"check"}, tc.args...)...); code != 0 {
			t.Fatalf("%v: exit = %d, stderr = %q", tc.args, code, stderr)
		}
		want := "GET /api/plancheck?" + tc.query + " Bearer user-token " + checkTenant
		if got := server.seen(); len(got) != 1 || got[0] != want {
			t.Fatalf("%v: requests = %q, want only %q", tc.args, got, want)
		}
	}
}

func TestCheckProcessErrorsUseExitOneWithoutOutput(t *testing.T) {
	server := startCheckServer(t)
	const private = "private absence reason"
	for _, tc := range []struct {
		name     string
		status   int
		answer   string
		requests int
		args     []string
	}{
		{"denied", 403, `{"message":"` + private + `"}`, 1, []string{"week", "2027-W03"}},
		{"not found", 404, `{"message":"` + private + `"}`, 1, []string{"plan", checkGUID}},
		{"closed draft", 409, `{"code":"plan_expired","message":"` + private + `"}`, 1, []string{"week", "2027-W03", "--draft", checkDraft}},
		{"empty answer", 200, ``, 1, []string{"week", "2027-W03"}},
		{"unknown status", 200, strings.Replace(cleanAnswer, `"clean"`, `"green"`, 1), 1, []string{"week", "2027-W03"}},
		{"findings missing", 200, strings.Replace(cleanAnswer, `"findings":[],`, ``, 1), 1, []string{"week", "2027-W03"}},
		{"bad week", 200, cleanAnswer, 0, []string{"week", "2027-W54"}},
		{"empty week", 200, cleanAnswer, 0, []string{"week", ""}},
		{"bad work order", 200, cleanAnswer, 0, []string{"workorder", "42"}},
		{"bad run", 200, cleanAnswer, 0, []string{"week", "2027-W03", "--run", "run"}},
		{"empty run", 200, cleanAnswer, 0, []string{"week", "2027-W03", "--run", ""}},
		{"bad draft", 200, cleanAnswer, 0, []string{"week", "2027-W03", "--draft", "draft"}},
		{"empty draft", 200, cleanAnswer, 0, []string{"week", "2027-W03", "--draft", ""}},
		{"draft and run", 200, cleanAnswer, 0, []string{"week", "2027-W03", "--draft", checkDraft, "--run", checkRun}},
		{"run without week", 200, cleanAnswer, 0, []string{"plan", checkGUID, "--run", checkRun}},
		{"bad format", 200, cleanAnswer, 0, []string{"week", "2027-W03", "--format", "xml"}},
		{"bad locale", 200, cleanAnswer, 0, []string{"week", "2027-W03", "--locale", "fr"}},
		{"session of another profile", 200, cleanAnswer, 0, []string{"week", "2027-W03", "--profile", "other"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server.respond(tc.status, tc.answer)
			stdout, stderr, code := runCLI(t, append([]string{"check", "-o", "json"}, tc.args...)...)
			if code != 1 || stdout != "" || !strings.Contains(stderr, "Error:") {
				t.Fatalf("exit = %d, stdout = %q, stderr = %q", code, stdout, stderr)
			}
			if strings.Contains(stderr, private) {
				t.Fatalf("server text leaked: %q", stderr)
			}
			if got := server.seen(); len(got) != tc.requests {
				t.Fatalf("requests = %q, want %d", got, tc.requests)
			}
		})
	}
}

func TestCheckProcessHumanOutputFollowsLocale(t *testing.T) {
	server := startCheckServer(t)
	server.respond(http.StatusOK, `{"status":"incomplete","version":"v1","shadow":true,"checkedCount":1,"findings":[{"code":"PC006","action":"completeData","workorderGuid":"`+checkGUID+`"}],"preview":[]}`)

	stdout, _, code := runCLI(t, "check", "workorder", checkGUID)
	if code != 4 || !strings.Contains(stdout, "Status: incomplete data") || !strings.Contains(stdout, "Complete the missing data") || !strings.Contains(stdout, checkGUID) {
		t.Fatalf("exit = %d, English output = %q", code, stdout)
	}
	t.Setenv("LANG", "is_IS.UTF-8")
	stdout, _, code = runCLI(t, "check", "workorder", checkGUID)
	if code != 4 || !strings.Contains(stdout, "Staða: ófullnægjandi gögn") || !strings.Contains(stdout, "Gögn vantar") {
		t.Fatalf("exit = %d, Icelandic output = %q", code, stdout)
	}
	stdout, _, _ = runCLI(t, "check", "workorder", checkGUID, "--locale", "en")
	if !strings.Contains(stdout, "Status: incomplete data") {
		t.Fatalf("--locale en output = %q", stdout)
	}
}
