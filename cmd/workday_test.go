package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	workdayNorth    = "11111111-1111-4111-8111-111111111111"
	workdaySouth    = "aaaaaaaa-1111-4111-8111-111111111111"
	workdayPump     = "22222222-2222-4222-8222-222222222222"
	workdayPumpTwo  = "66666666-6666-4666-8666-666666666666"
	workdayProposal = "88888888-8888-4888-8888-888888888888"
	workdayDocument = "44444444-4444-4444-8444-444444444444"
	workdayNumber   = "WD-ABCDE123-4567"
)

type workdayCall struct {
	path, tenant, key, grant string
	body                     map[string]any
}

// workdayServer answers like the merged backend contract and records every request.
type workdayServer struct {
	t       *testing.T
	calls   []workdayCall
	person  bool // approval requests are expected
	respond func(call workdayCall) (int, string)
}

func (s *workdayServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	call := workdayCall{path: r.URL.Path, tenant: r.Header.Get("X-Tenant-Guid"), key: r.Header.Get("Idempotency-Key"),
		grant: r.Header.Get(client.StepUpHeader), body: map[string]any{}}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		_ = json.NewDecoder(r.Body).Decode(&call.body)
	}
	if !s.person && (strings.Contains(r.URL.Path, "/approve") || strings.Contains(r.URL.Path, "credential-step-up")) {
		s.t.Errorf("nobody approved this: %s", r.URL.Path)
	}
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/api/tenant/my-tenants":
		_, _ = fmt.Fprintf(w, `[{"guid":%q,"name":"North","isActive":true},{"guid":%q,"name":"South","isActive":true}]`, workdayNorth, workdaySouth)
		return
	case "/api/tenant/api-directory", "/api/auth/profile":
		w.WriteHeader(http.StatusNotFound)
		return
	}
	s.calls = append(s.calls, call)
	status, body := s.respond(call)
	w.WriteHeader(status)
	_, _ = io.WriteString(w, body)
}

func (s *workdayServer) factory(method string) func() (*client.APIClient, error) {
	s.t.Helper()
	home := s.t.TempDir()
	s.t.Setenv("HOME", home)
	s.t.Setenv("USERPROFILE", home)
	server := httptest.NewTLSServer(s)
	s.t.Cleanup(server.Close)
	was := insecure
	insecure = true
	s.t.Cleanup(func() { insecure = was })
	s.signIn(server.URL, method, "a@example.com")
	return func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{}, logging.New(logging.LevelError)), nil
	}
}

func (s *workdayServer) signIn(origin, method, email string) {
	s.t.Helper()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: origin, AccessToken: "test-token", AuthMethod: method, Email: email,
		ExpiresAt: time.Now().Add(time.Hour), TenantGUID: workdayNorth, DedicatedTenantGUID: workdayNorth, DedicatedResolved: true}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *workdayServer) ops() string {
	names := make([]string, len(s.calls))
	for i, c := range s.calls {
		names[i] = c.path[strings.LastIndex(c.path, "/")+1:]
		if c.body["dryRun"] == true {
			names[i] += "?"
		}
	}
	return strings.Join(names, " ")
}

// runWorkday runs one command. A non-empty answer stands for a person at the terminal.
func runWorkday(t *testing.T, factory func() (*client.APIClient, error), format, answer string, args ...string) (string, string, error) {
	t.Helper()
	was := workdayInteractive
	workdayInteractive = func(*cobra.Command) bool { return answer != "" }
	defer func() { workdayInteractive = was }()
	root := &cobra.Command{Use: "upmate", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newWorkdayCommands(factory, &format)...)
	var out, errs bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errs)
	root.SetIn(strings.NewReader(answer))
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), errs.String(), err
}

func workdayOrderJSON(guid, number, name string) string {
	// %q writes control characters as \x1b, which is not JSON.
	order, _ := json.Marshal(map[string]string{"workorderGuid": guid, "number": number, "name": name})
	return string(order)
}

func workdayReply(code, extra string) string {
	return fmt.Sprintf(`{"code":%q,"message":"m-%s","companyGuid":%q,"companyName":"North"%s,"more":false}`, code, code, workdayNorth, extra)
}

func workdayReview(code string) string {
	return workdayReply(code, fmt.Sprintf(`,"order":%s,"change":{"action":"note","note":"Checked","documentGuids":[],"credits":0},"proposalGuid":%q,"expiresAtUtc":%q`,
		workdayOrderJSON(workdayPump, "WO-42", "Pump north"), workdayProposal, time.Now().UTC().Add(10*time.Minute).Format(time.RFC3339)))
}

func workdayApplied(reversible bool, reason string) string {
	return workdayReply("applied", fmt.Sprintf(`,"receipt":{"receiptGuid":"abcde123-4567-4890-8abc-123456789012","receiptNumber":%q,"companyGuid":%q,"companyName":"North","order":%s,"change":{"action":"note","note":"Checked","documentGuids":[],"credits":0},"reversible":%t,"undoUnavailableReason":%q}`,
		workdayNumber, workdayNorth, workdayOrderJSON(workdayPump, "WO-42", "Pump north"), reversible, reason))
}

func workdayChoices() string {
	return workdayReply("choose", `,"choices":[`+workdayOrderJSON(workdayPump, "WO-42", "Pump north")+`,`+workdayOrderJSON(workdayPumpTwo, "WO-43", "Pump south\u001b[31m")+`]`)
}

func TestWorkdayTodayIsOneCallAndKeepsRestrictedApartFromEmpty(t *testing.T) {
	server := &workdayServer{t: t, respond: func(workdayCall) (int, string) {
		return 200, workdayReply("today", `,"items":[{"order":`+workdayOrderJSON(workdayPump, "WO-42", "Pump\u001b[31m")+`,"time":[{"startTime":"2026-12-30T09:00:00Z","durationMinutes":30,"open":false}],"missing":["checklist"]}]`)
	}}
	out, _, err := runWorkday(t, server.factory("login"), "table", "", "today")
	if err != nil || server.ops() != "today" || server.calls[0].tenant != workdayNorth {
		t.Fatalf("err=%v ops=%s", err, server.ops())
	}
	for _, want := range []string{"North · m-today", "WO-42", "30 min", "Parts    no access", "Missing  checklist"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if strings.Contains(out, "\x1b") {
		t.Error("terminal escape was printed")
	}
}

func TestWorkdayAsksWhichWorkOrderAndNeverTakesTheFirst(t *testing.T) {
	respond := func(c workdayCall) (int, string) {
		if c.body["workorderGuid"] == nil {
			return 200, workdayChoices()
		}
		return 200, workdayReview("pending")
	}
	t.Run("person", func(t *testing.T) {
		server := &workdayServer{t: t, respond: respond}
		_, errs, err := runWorkday(t, server.factory("login"), "table", "2\n", "preview", "Checked Pump", "--company", "north")
		if err != nil || server.ops() != "preview preview" || server.calls[1].body["workorderGuid"] != workdayPumpTwo {
			t.Fatalf("err=%v calls=%+v", err, server.calls)
		}
		if server.calls[0].body["requestGuid"] != server.calls[1].body["requestGuid"] {
			t.Error("the choice must continue the same request")
		}
		if strings.Contains(errs, "\x1b") || !strings.Contains(errs, "WO-43") {
			t.Errorf("unsafe or missing choices: %q", errs)
		}
	})
	for name, answer := range map[string]string{"script": "", "cancelled": "\n", "out of range": "3\n"} {
		t.Run(name, func(t *testing.T) {
			server := &workdayServer{t: t, respond: respond}
			_, _, err := runWorkday(t, server.factory("login"), "json", answer, "preview", "Checked Pump", "--company", workdayNorth)
			if err == nil || server.ops() != "preview" {
				t.Fatalf("err=%v ops=%s", err, server.ops())
			}
		})
	}
}

func TestWorkdayFindsTheOrderByItsExactNumber(t *testing.T) {
	respond := func(c workdayCall) (int, string) {
		if c.body["workorderGuid"] == nil {
			return 200, workdayChoices()
		}
		return 200, workdayReview("pending")
	}
	server := &workdayServer{t: t, respond: respond}
	factory := server.factory("login")
	if _, _, err := runWorkday(t, factory, "table", "", "preview", "Checked", "--company", workdayNorth, "-w", "wo-43"); err != nil {
		t.Fatal(err)
	}
	if server.ops() != "preview? preview" || server.calls[0].body["text"] != "wo-43" || server.calls[1].body["workorderGuid"] != workdayPumpTwo {
		t.Fatalf("calls=%+v", server.calls)
	}
	if _, _, err := runWorkday(t, factory, "table", "", "preview", "Checked", "--company", workdayNorth, "-w", "WO-4"); err == nil || len(server.calls) != 3 {
		t.Fatalf("a similar number was accepted: err=%v ops=%s", err, server.ops())
	}
}

func TestWorkdayCompanyIsChosenForEveryChange(t *testing.T) {
	respond := func(c workdayCall) (int, string) {
		return 200, strings.ReplaceAll(workdayReview("pending"), workdayNorth, fmt.Sprint(c.body["companyGuid"]))
	}
	for _, tc := range []struct {
		name, method, answer, company, want string
	}{
		{"asked", "login", "2\n", "", workdaySouth},
		{"by name", "login", "", "SOUTH", workdaySouth},
		{"script without company", "login", "", "", ""},
		{"unknown name", "login", "1\n", "West", ""},
		{"key without company", "apikey", "", "", ""},
		{"key with company", "apikey", "", workdayNorth, workdayNorth},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := &workdayServer{t: t, respond: respond}
			args := []string{"preview", "Checked WO-42"}
			if tc.company != "" {
				args = append(args, "--company", tc.company)
			}
			_, _, err := runWorkday(t, server.factory(tc.method), "table", tc.answer, args...)
			if tc.want == "" {
				if err == nil || len(server.calls) != 0 {
					t.Fatalf("a default company was used: err=%v calls=%+v", err, server.calls)
				}
				return
			}
			if err != nil || len(server.calls) != 1 || server.calls[0].tenant != tc.want || server.calls[0].body["companyGuid"] != tc.want {
				t.Fatalf("err=%v calls=%+v", err, server.calls)
			}
		})
	}
}

func TestWorkdayRefusesAnAnswerAboutAnotherCompany(t *testing.T) {
	server := &workdayServer{t: t, respond: func(workdayCall) (int, string) {
		return 200, strings.ReplaceAll(workdayReview("pending"), workdayNorth, workdaySouth)
	}}
	out, _, err := runWorkday(t, server.factory("login"), "table", "", "preview", "Checked WO-42", "--company", workdayNorth)
	if err == nil || out != "" {
		t.Fatalf("err=%v out=%s", err, out)
	}
}

func TestWorkdayDryRunStoresAndUploadsNothing(t *testing.T) {
	photo := filepath.Join(t.TempDir(), "seal.jpg")
	if err := os.WriteFile(photo, []byte("photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := &workdayServer{t: t, respond: func(workdayCall) (int, string) {
		return 200, workdayReply("preview", `,"order":`+workdayOrderJSON(workdayPump, "WO-42", "Pump")+`,"change":{"action":"note","note":"Checked","documentGuids":[],"credits":0}`)
	}}
	factory := server.factory("login")
	for _, args := range [][]string{
		{"preview", "Checked WO-42", "--company", workdayNorth, "--dry-run", "--file", photo},
		{"undo", workdayNumber, "--company", workdayNorth, "--dry-run"},
	} {
		if _, _, err := runWorkday(t, factory, "table", "", args...); err != nil {
			t.Fatal(err)
		}
	}
	if server.ops() != "preview? undo?" {
		t.Fatalf("ops=%s", server.ops())
	}
	path, _ := workdayStatePath()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("a dry run left a request behind: %v", err)
	}
}

func TestWorkdayUploadsOnlyAfterACleanPreviewAndReusesFilesOnRetry(t *testing.T) {
	photo := filepath.Join(t.TempDir(), "seal.jpg")
	if err := os.WriteFile(photo, []byte("photo"), 0o600); err != nil {
		t.Fatal(err)
	}
	dry, fail := "missing", true
	server := &workdayServer{t: t}
	server.respond = func(c workdayCall) (int, string) {
		change := `,"order":` + workdayOrderJSON(workdayPump, "WO-42", "Pump") + `,"change":{"action":"note","documentGuids":[],"credits":0}`
		switch {
		case strings.HasSuffix(c.path, "/upload"):
			return 201, fmt.Sprintf(`{"guid":%q}`, workdayDocument)
		case c.body["dryRun"] == true && dry == "missing":
			return 200, workdayReply("missing", change+`,"missing":["checklist"]`)
		case c.body["dryRun"] == true:
			return 200, workdayReply("preview", change)
		case fail:
			return 503, `{}`
		}
		return 200, workdayReview("pending")
	}
	factory := server.factory("login")
	args := []string{"preview", "Checked WO-42", "--company", workdayNorth, "--file", photo}
	if _, _, err := runWorkday(t, factory, "table", "", args...); err == nil || server.ops() != "preview?" {
		t.Fatalf("a file was stored for a change that cannot be made: err=%v ops=%s", err, server.ops())
	}
	dry = "preview"
	if _, _, err := runWorkday(t, factory, "table", "", args...); err == nil || !strings.Contains(err.Error(), "same command again") {
		t.Fatalf("err=%v", err)
	}
	fail = false
	if _, _, err := runWorkday(t, factory, "table", "", args...); err != nil {
		t.Fatal(err)
	}
	if server.ops() != "preview? preview? upload preview preview? upload preview" {
		t.Fatalf("ops=%s", server.ops())
	}
	first, second := server.calls[2:4], server.calls[5:7]
	if first[0].key == "" || first[0].key != second[0].key || first[1].body["requestGuid"] != second[1].body["requestGuid"] {
		t.Error("a retry must continue the same upload and request")
	}
	if fmt.Sprint(second[1].body["documentGuids"]) != "["+workdayDocument+"]" || second[1].body["workorderGuid"] != workdayPump {
		t.Errorf("body=%v", second[1].body)
	}
}

func TestWorkdayApplySavesOnlyAnApprovedChangeAndRepeatsSafely(t *testing.T) {
	status := "pending"
	server := &workdayServer{t: t}
	server.respond = func(c workdayCall) (int, string) {
		switch {
		case strings.HasSuffix(c.path, "/preview"):
			return 200, workdayReview("pending")
		case status == "applied" || status == "approved" && c.body["dryRun"] != true:
			return 200, workdayApplied(true, "")
		}
		return 200, workdayReview(status)
	}
	factory := server.factory("login")
	if _, _, err := runWorkday(t, factory, "table", "", "preview", "Checked WO-42", "--company", workdayNorth); err != nil {
		t.Fatal(err)
	}
	request := server.calls[0].body["requestGuid"]

	out, _, err := runWorkday(t, factory, "table", "", "apply")
	if err == nil || server.ops() != "preview apply?" || strings.Contains(out, "Receipt") {
		t.Fatalf("an unapproved change was sent: err=%v ops=%s out=%s", err, server.ops(), out)
	}
	status = "approved"
	if _, _, err := runWorkday(t, factory, "table", "", "apply", "WO-42", "--dry-run"); err != nil || server.ops() != "preview apply? apply?" {
		t.Fatalf("err=%v ops=%s", err, server.ops())
	}
	out, errs, err := runWorkday(t, factory, "table", "", "apply", "wo-42")
	if err != nil || server.ops() != "preview apply? apply? apply? apply" {
		t.Fatalf("err=%v ops=%s", err, server.ops())
	}
	for _, want := range []string{"North", "WO-42", "Checked", "AI credits"} {
		if !strings.Contains(errs, want) {
			t.Errorf("review lacks %q: %s", want, errs)
		}
	}
	if !strings.Contains(out, "ut upmate undo "+workdayNumber) {
		t.Errorf("out=%s", out)
	}
	last := server.calls[4]
	if last.body["requestGuid"] != request || last.body["proposalGuid"] != workdayProposal || last.tenant != workdayNorth {
		t.Errorf("call=%+v", last)
	}

	status = "applied"
	if out, _, err = runWorkday(t, factory, "table", "", "apply", workdayProposal); err != nil || !strings.Contains(out, workdayNumber) {
		t.Fatalf("the original receipt was not returned: err=%v out=%s", err, out)
	}
	calls := len(server.calls)
	if _, _, err := runWorkday(t, factory, "table", "", "apply"); err == nil || len(server.calls) != calls {
		t.Fatal("a saved change is still offered")
	}
}

func TestWorkdayForgetsAnotherPersonsChange(t *testing.T) {
	server := &workdayServer{t: t, respond: func(workdayCall) (int, string) { return 200, workdayReview("pending") }}
	factory := server.factory("login")
	if _, _, err := runWorkday(t, factory, "table", "", "preview", "Checked WO-42", "--company", workdayNorth); err != nil {
		t.Fatal(err)
	}
	token, err := auth.LoadToken()
	if err != nil {
		t.Fatal(err)
	}
	server.signIn(token.APIOrigin, "login", "b@example.com")
	if _, _, err := runWorkday(t, factory, "table", "", "apply", "WO-42"); err == nil || len(server.calls) != 1 {
		t.Fatalf("err=%v calls=%d", err, len(server.calls))
	}
}

func TestWorkdayUndoUsesTheReceiptCompanyAndShowsWhyItIsRefused(t *testing.T) {
	server := &workdayServer{t: t}
	server.respond = func(c workdayCall) (int, string) {
		switch c.path[strings.LastIndex(c.path, "/")+1:] {
		case "preview":
			return 200, workdayReview("approved")
		case "apply":
			return 200, workdayApplied(false, "final_closeout")
		}
		return 409, workdayReply("ineligible", "")
	}
	factory := server.factory("login")
	if _, _, err := runWorkday(t, factory, "table", "", "preview", "Checked WO-42", "--company", workdayNorth); err != nil {
		t.Fatal(err)
	}
	out, _, err := runWorkday(t, factory, "table", "", "apply")
	if err != nil || !strings.Contains(out, "a close-out is final") {
		t.Fatalf("err=%v out=%s", err, out)
	}
	out, _, err = runWorkday(t, factory, "json", "", "undo", strings.ToLower(workdayNumber))
	if err == nil || !strings.Contains(err.Error(), "ineligible") {
		t.Fatalf("err=%v out=%s", err, out)
	}
	undo := server.calls[len(server.calls)-1]
	if undo.body["receiptNumber"] != workdayNumber || undo.tenant != workdayNorth || undo.body["requestGuid"] == server.calls[0].body["requestGuid"] {
		t.Errorf("undo=%+v", undo)
	}
}

func TestWorkdayFailsForEveryAnswerThatSavedNothing(t *testing.T) {
	for code, status := range map[string]int{"no_match": 200, "missing": 200, "company_required": 200, "invalid": 400, "denied": 403, "conflict": 409, "stale": 409, "ineligible": 409} {
		t.Run(code, func(t *testing.T) {
			server := &workdayServer{t: t, respond: func(workdayCall) (int, string) { return status, workdayReply(code, `,"missing":["checklist"]`) }}
			_, _, err := runWorkday(t, server.factory("login"), "table", "", "preview", "Finished WO-42", "--company", workdayNorth)
			if err == nil || !strings.Contains(err.Error(), code) || len(server.calls) != 1 {
				t.Fatalf("err=%v calls=%d", err, len(server.calls))
			}
		})
	}
}

func TestWorkdayRejectsBadInputBeforeAnyRequest(t *testing.T) {
	server := &workdayServer{t: t, respond: func(workdayCall) (int, string) { return 500, "" }}
	factory := server.factory("login")
	for _, args := range [][]string{
		{"preview"},
		{"preview", "a <b>"},
		{"preview", strings.Repeat("a", 2001)},
		{"preview", "x", "-w", "WO 42"},
		{"preview", "x", "--audio", "voice.m4a"},
		{"preview", "x", "--file", "/does/not/exist.jpg"},
		{"preview", "x", "--document", workdayDocument, "--document", strings.ToUpper(workdayDocument)},
		{"apply", "WO-42"},
		{"apply", "WO-42", "--request", workdayProposal},
		{"undo", "WD-1"},
	} {
		if _, _, err := runWorkday(t, factory, "table", "1\n", args...); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	if len(server.calls) != 0 {
		t.Errorf("requests were sent: %s", server.ops())
	}
}

func TestWorkdayCommandsAreReachableThroughUpmate(t *testing.T) {
	for _, name := range []string{"today", "preview", "apply", "undo", "translate"} {
		found, _, err := rootCmd.Find([]string{"upmate", name})
		if err != nil || found.Name() != name {
			t.Errorf("ut upmate %s: %v", name, err)
		}
	}
}
