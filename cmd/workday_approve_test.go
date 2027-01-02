package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
)

const (
	workdaySecret = "Sup3r-secret"
	workdayCode   = "mfa-q7x-code"
	workdayGrant  = "GRANT-ONE-USE"
)

// workdayDesk is the server side of one proposal, and the person in front of the terminal.
type workdayDesk struct {
	*workdayServer
	factory   func() (*client.APIClient, error)
	status    string // pending, approved or applied
	challenge string
	override  func(op string, dry bool) (int, string) // an empty body means the normal answer
	onPrompt  func()
	prompts   []string
	hidden    []string
	expires   time.Time
}

func newWorkdayDesk(t *testing.T, method string) *workdayDesk {
	t.Helper()
	d := &workdayDesk{status: "pending", challenge: `{"requiresPassword":true}`, hidden: []string{workdaySecret, workdayCode},
		expires: time.Now().UTC().Add(10 * time.Minute).Truncate(time.Second)}
	d.workdayServer = &workdayServer{t: t, person: true}
	d.respond = func(c workdayCall) (int, string) {
		op, dry := c.path[strings.LastIndex(c.path, "/")+1:], c.body["dryRun"] == true
		if d.override != nil {
			if status, body := d.override(op, dry); status != 0 {
				return status, body
			}
		}
		switch op {
		case "credential-step-up":
			if c.body["password"] == nil && c.body["code"] == nil {
				return 200, d.challenge
			}
			return 200, fmt.Sprintf(`{"grant":%q}`, workdayGrant)
		case "approve":
			if c.grant == workdayGrant && d.status == "pending" {
				d.status = "approved"
			}
		case "apply":
			if !dry && d.status == "approved" {
				d.status = "applied"
			}
		}
		if d.status == "applied" {
			return 200, workdayApplied(true, "")
		}
		return 200, d.review(d.status)
	}
	d.factory = d.workdayServer.factory(method)
	return d
}

func (d *workdayDesk) review(code string) string {
	return workdayReply(code, fmt.Sprintf(`,"order":%s,"change":{"action":"note","note":"Checked\u001b[2J","documentGuids":[%q],"credits":0},"proposalGuid":%q,"expiresAtUtc":%q`,
		workdayOrderJSON(workdayPump, "WO-42", "Pump north"), workdayDocument, strings.ToUpper(workdayProposal), d.expires.Format(time.RFC3339)))
}

// apply runs ut upmate apply for a person who types answer at a real terminal.
func (d *workdayDesk) apply(answer string, args ...string) (string, string, error) {
	d.t.Helper()
	wasApprover, wasPrompt := workdayApprover, workdayPrompt
	defer func() { workdayApprover, workdayPrompt = wasApprover, wasPrompt }()
	workdayApprover = func(*cobra.Command) bool { return true }
	workdayPrompt = func() client.StepUpPrompt {
		return func(label string) (string, error) {
			d.prompts = append(d.prompts, label)
			if d.onPrompt != nil {
				d.onPrompt()
			}
			if len(d.prompts) > len(d.hidden) {
				return "", errors.New("no more answers")
			}
			return d.hidden[len(d.prompts)-1], nil
		}
	}
	args = append([]string{"apply", workdayProposal, "--request", workdayDocument, "--company", workdayNorth}, args...)
	out, errs, err := runWorkday(d.t, d.factory, "table", answer, args...)
	d.noSecrets(out, errs, err)
	return out, errs, err
}

func (d *workdayDesk) noSecrets(out, errs string, err error) {
	d.t.Helper()
	text := out + errs + fmt.Sprint(err)
	path, _ := workdayStatePath()
	_ = filepath.Walk(filepath.Dir(path), func(name string, info os.FileInfo, _ error) error {
		if info != nil && !info.IsDir() {
			data, _ := os.ReadFile(name)
			text += string(data)
		}
		return nil
	})
	for _, secret := range []string{workdaySecret, workdayCode, workdayGrant, "challenge-1", "\x1b"} {
		if strings.Contains(text, secret) {
			d.t.Errorf("%q was printed or stored", secret)
		}
	}
}

const workdayFullApproval = "apply? credential-step-up credential-step-up approve apply"

func TestWorkdayPersonReviewsApprovesAndSaves(t *testing.T) {
	for name, tc := range map[string]struct {
		challenge string
		hidden    []string
		want      map[string]any
	}{
		"password":         {`{"requiresPassword":true}`, []string{workdaySecret}, map[string]any{"password": workdaySecret}},
		"password and MFA": {`{"requiresPassword":true,"requiresMfa":true}`, []string{workdaySecret, workdayCode}, map[string]any{"password": workdaySecret, "code": workdayCode}},
		"emailed code":     {`{"requiresEmailCode":true,"challengeToken":"challenge-1"}`, []string{workdayCode}, map[string]any{"code": workdayCode, "challengeToken": "challenge-1"}},
	} {
		t.Run(name, func(t *testing.T) {
			d := newWorkdayDesk(t, "login")
			d.challenge, d.hidden = tc.challenge, tc.hidden
			out, errs, err := d.apply("y\n")
			if err != nil || d.ops() != workdayFullApproval || !strings.Contains(out, workdayNumber) {
				t.Fatalf("err=%v ops=%s out=%s", err, d.ops(), out)
			}
			for _, want := range []string{"North", "WO-42", "Add a note", "Checked", workdayDocument, "AI credits", "Expires", "[y/N]"} {
				if !strings.Contains(errs, want) {
					t.Errorf("review lacks %q: %s", want, errs)
				}
			}
			for _, proof := range d.calls[1:3] {
				if proof.body["purpose"] != "upmate-workday" || proof.body["providerSubject"] != workdayProposal {
					t.Errorf("proof is not bound to the proposal: %v", proof.body)
				}
			}
			for key, value := range tc.want {
				if d.calls[2].body[key] != value {
					t.Errorf("%s was not sent", key)
				}
			}
			for i, c := range d.calls {
				if (c.grant != "") != (i == 3) || c.tenant != workdayNorth {
					t.Errorf("call %d: grant=%t tenant=%s", i, c.grant != "", c.tenant)
				}
				if i != 1 && i != 2 && (c.body["companyGuid"] != workdayNorth || c.body["requestGuid"] != workdayDocument || c.body["proposalGuid"] != workdayProposal) {
					t.Errorf("identifiers changed: %v", c.body)
				}
			}
			if len(d.prompts) != len(tc.hidden) {
				t.Errorf("prompts=%d", len(d.prompts))
			}
			// The receipt is reused without asking again.
			if out, _, err = d.apply("y\n"); err != nil || !strings.Contains(out, workdayNumber) || d.ops() != workdayFullApproval+" apply?" {
				t.Fatalf("err=%v ops=%s", err, d.ops())
			}
		})
	}
}

func TestWorkdayDefaultAnswerIsNo(t *testing.T) {
	for _, answer := range []string{"\n", "n\n", "maybe\n", "y"} { // the last one ends without Enter
		d := newWorkdayDesk(t, "login")
		if _, _, err := d.apply(answer); err == nil || d.ops() != "apply?" || len(d.prompts) != 0 {
			t.Errorf("%q: err=%v ops=%s", answer, err, d.ops())
		}
	}
}

func TestWorkdayNeverAsksWithoutAPersonAndATerminal(t *testing.T) {
	for name, method := range map[string]string{"API key": "apikey", "unproven session": ""} {
		t.Run(name, func(t *testing.T) {
			d := newWorkdayDesk(t, method)
			if _, errs, err := d.apply("y\n"); err == nil || d.ops() != "apply?" || strings.Contains(errs, "[y/N]") {
				t.Fatalf("err=%v ops=%s", err, d.ops())
			}
		})
	}
	t.Run("dry run", func(t *testing.T) {
		d := newWorkdayDesk(t, "login")
		if _, errs, err := d.apply("y\n", "--dry-run"); err != nil || d.ops() != "apply?" || strings.Contains(errs, "[y/N]") {
			t.Fatalf("err=%v ops=%s", err, d.ops())
		}
	})
	t.Run("pipe", func(t *testing.T) {
		d := newWorkdayDesk(t, "login")
		_, errs, err := runWorkday(t, d.factory, "table", "y\n", "apply", workdayProposal, "--request", workdayDocument, "--company", workdayNorth)
		if err == nil || d.ops() != "apply?" || strings.Contains(errs, "[y/N]") {
			t.Fatalf("err=%v ops=%s", err, d.ops())
		}
	})
	t.Run("server refusal cannot ask for proof", func(t *testing.T) {
		d := newWorkdayDesk(t, "login")
		d.override = func(string, bool) (int, string) {
			return 401, `{"code":"STEP_UP_REQUIRED","purpose":"tenant-admin"}`
		}
		if _, _, err := d.apply("y\n"); err == nil || d.ops() != "apply?" || len(d.prompts) != 0 {
			t.Fatalf("err=%v ops=%s", err, d.ops())
		}
	})
}

func TestWorkdayApproverRefusesBuffersAndAssistants(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.SetIn(strings.NewReader("y\n"))
	cmd.SetOut(&bytes.Buffer{})
	if workdayApprover(cmd) {
		t.Error("a pipe was taken for a person")
	}
	for _, name := range []string{"CI", "AI_AGENT", "CLAUDECODE", "CODEX_SANDBOX", "CODEX_THREAD_ID", "CURSOR_AGENT", "GEMINI_CLI", "PAPERCLIP_RUN_ID"} {
		t.Setenv(name, "")
	}
	if automatedRun() {
		t.Error("a plain terminal was taken for an assistant")
	}
	t.Setenv("CLAUDECODE", "1")
	if !automatedRun() {
		t.Error("an assistant was taken for a person")
	}
}

func TestWorkdayStopsWhenApprovalDoesNotFinish(t *testing.T) {
	const proved = "apply? credential-step-up credential-step-up"
	for name, tc := range map[string]struct {
		ops   string
		setup func(d *workdayDesk)
	}{
		"wrong password is not repeated": {proved, func(d *workdayDesk) {
			d.override = func(op string, _ bool) (int, string) {
				if op == "credential-step-up" && len(d.prompts) > 0 {
					return 401, `{"code":"STEP_UP_FAILED"}`
				}
				return 0, ""
			}
		}},
		"prompt cancelled":  {"apply? credential-step-up", func(d *workdayDesk) { d.hidden = nil }},
		"unknown challenge": {"apply? credential-step-up", func(d *workdayDesk) { d.challenge = `{}` }},
		"already expired":   {"apply?", func(d *workdayDesk) { d.expires = time.Now().UTC().Add(-time.Minute) }},
		"expired while answering": {proved, func(d *workdayDesk) {
			d.expires = time.Now().UTC().Truncate(time.Second).Add(2 * time.Second)
			d.onPrompt = func() { time.Sleep(time.Until(d.expires) + 50*time.Millisecond) }
		}},
		"another person signed in": {proved, func(d *workdayDesk) {
			d.onPrompt = func() {
				token, err := auth.LoadToken()
				if err != nil {
					d.t.Fatal(err)
				}
				token.AccessToken = "other-token"
				if err := auth.SaveToken(token); err != nil {
					d.t.Fatal(err)
				}
			}
		}},
		"proof not accepted": {proved + " approve", func(d *workdayDesk) {
			d.override = func(op string, _ bool) (int, string) {
				if op == "approve" {
					return 200, d.review("pending")
				}
				return 0, ""
			}
		}},
		"stale": {proved + " approve", func(d *workdayDesk) {
			d.override = func(op string, _ bool) (int, string) {
				if op == "approve" {
					return 409, workdayReply("stale", "")
				}
				return 0, ""
			}
		}},
		"another change was approved": {proved + " approve", func(d *workdayDesk) {
			d.override = func(op string, _ bool) (int, string) {
				if op == "approve" {
					return 200, strings.Replace(d.review("approved"), "Checked", "Replaced", 1)
				}
				return 0, ""
			}
		}},
		"another company answered": {proved + " approve apply?", func(d *workdayDesk) {
			d.override = func(op string, _ bool) (int, string) {
				if op == "approve" {
					return 200, strings.ReplaceAll(d.review("approved"), workdayNorth, workdaySouth)
				}
				return 0, ""
			}
		}},
		"unclear answer, not approved": {proved + " approve apply?", func(d *workdayDesk) {
			d.override = func(op string, _ bool) (int, string) {
				if op == "approve" {
					return 503, `{}`
				}
				return 0, ""
			}
		}},
		"a change this version cannot explain": {"apply?", func(d *workdayDesk) {
			d.override = func(string, bool) (int, string) {
				return 200, strings.Replace(d.review("pending"), `"action":"note"`, `"action":"transfer"`, 1)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			d := newWorkdayDesk(t, "login")
			tc.setup(d)
			out, _, err := d.apply("yes\n")
			if err == nil || d.ops() != tc.ops || strings.Contains(out, "Receipt") || d.status == "applied" {
				t.Fatalf("err=%v ops=%s status=%s", err, d.ops(), d.status)
			}
		})
	}
}

func TestWorkdayReadsAgainAfterALostAnswer(t *testing.T) {
	for lost, want := range map[string]string{
		"approve": "apply? credential-step-up credential-step-up approve apply? apply",
		"apply":   workdayFullApproval + " apply?",
	} {
		t.Run(lost, func(t *testing.T) {
			d := newWorkdayDesk(t, "login")
			next := map[string]string{"approve": "approved", "apply": "applied"}[lost]
			d.override = func(op string, dry bool) (int, string) {
				if op == lost && !dry {
					d.status = next // the server did it, and the answer was lost
					d.override = nil
					return 503, `{}`
				}
				return 0, ""
			}
			out, _, err := d.apply("y\n")
			if err != nil || d.ops() != want || !strings.Contains(out, workdayNumber) {
				t.Fatalf("err=%v ops=%s", err, d.ops())
			}
		})
	}
}

func TestWorkdayUndoNeedsItsOwnApproval(t *testing.T) {
	d := newWorkdayDesk(t, "login")
	if _, _, err := runWorkday(t, d.factory, "table", "y\n", "undo", workdayNumber, "--company", workdayNorth); err != nil {
		t.Fatal(err)
	}
	if d.ops() != "undo" || len(d.prompts) != 0 {
		t.Fatalf("undo approved itself: %s", d.ops())
	}
}
