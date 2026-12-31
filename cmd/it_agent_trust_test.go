package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/uteamup/cli/internal/itagent"
)

// trust reads UteamUP and needs a login. verify works on the server itself and never does.
func TestITAgentTrustNeedsALoginAndVerifyDoesNot(t *testing.T) {
	for name, local := range map[string]bool{"trust": false, "verify": true, "status": true, "enroll": true, "run": true} {
		cmd, _, err := rootCmd.Find([]string{"it", "agent", name})
		if err != nil || cmd.Name() != name {
			t.Fatalf("%s: %v", name, err)
		}
		if isLocalOnly(cmd) != local {
			t.Errorf("%s: local only is %v", name, !local)
		}
	}
}

func runTrust(t *testing.T, status int, reply string, args ...string) (string, error) {
	t.Helper()
	factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != agentTrustPath {
			t.Errorf("wrong request %s %s", r.Method, r.URL)
		}
		if len(args) > 0 && r.URL.RawQuery != "page=2&pageSize=1" {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	})
	var out bytes.Buffer
	cmd := newITAgentTrustCommand(factory)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetOut(&out)
	cmd.SetArgs(append([]string{}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func trustReply(t *testing.T, total int, items ...map[string]any) string {
	t.Helper()
	data, err := json.Marshal(map[string]any{"items": append([]map[string]any{}, items...), "totalCount": total})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestITAgentTrustOutput(t *testing.T) {
	signed, other := strings.Repeat("a", 64), strings.Repeat("b", 64)
	release := map[string]any{"publisher": "Example Publisher ehf.", "sha256": signed, "signing": "authenticode", "signedAtUtc": "2026-12-31T00:00:00Z",
		"sbomUrl": "https://www.uteamup.com/s", "changesUrl": "https://www.uteamup.com/c", "scanUrl": "https://www.uteamup.com/r"}
	item := func(reason, digest string) map[string]any {
		return map[string]any{"agentGuid": inboxTestID, "name": "web\x1b[31m", "platform": "windows", "state": "active", "reason": reason,
			"arch": "amd64", "sha256": digest, "release": release}
	}
	out, err := runTrust(t, 200, trustReply(t, 3, item("matched", signed)), "--page", "2", "--page-size", "1")
	if err != nil || !strings.Contains(out, "OK: the program matches") || !strings.Contains(out, "Publisher") || !strings.Contains(out, "--page 3") || strings.Contains(out, "\x1b") {
		t.Fatalf("%v %s", err, out)
	}
	out, err = runTrust(t, 200, trustReply(t, 1, item("fingerprintMismatch", other)))
	if err != nil || !strings.Contains(out, "DANGER") || !strings.Contains(out, "Do not allow it") || strings.Contains(out, "Example Publisher") {
		t.Fatalf("a mismatch offered a publisher to allow: %v %s", err, out)
	}
	out, err = runTrust(t, 200, trustReply(t, 1, item("silent", signed)))
	if err != nil || !strings.Contains(out, "cause not known") || strings.Contains(out, "Stopped by") {
		t.Fatalf("silence was blamed on a protection: %v %s", err, out)
	}
	out, err = runTrust(t, 200, trustReply(t, 1, item("somethingNew", signed)))
	if err != nil || !strings.Contains(out, "Unknown answer") || !strings.Contains(out, "1 on this page need a look") {
		t.Fatalf("%v %s", err, out)
	}
}

func TestITAgentTrustFailsClosed(t *testing.T) {
	for name, test := range map[string]struct {
		status int
		reply  string
	}{
		"denied":       {http.StatusForbidden, `{"message":"no"}`},
		"off":          {http.StatusNotFound, `{}`},
		"empty":        {http.StatusOK, `{}`},
		"no total":     {http.StatusOK, `{"items":[]}`},
		"another form": {http.StatusOK, `[]`},
	} {
		if out, err := runTrust(t, test.status, test.reply); err == nil || out != "" {
			t.Errorf("%s: %v %q", name, err, out)
		}
	}
	for _, args := range [][]string{{"--page", "0"}, {"--page-size", "101"}, {"--page-size", "0"}} {
		cmd := newITAgentTrustCommand(nil) // refused before a client is made
		cmd.SilenceUsage, cmd.SilenceErrors = true, true
		cmd.SetArgs(args)
		if cmd.Execute() == nil {
			t.Errorf("%v accepted", args)
		}
	}
}

func TestVerifyAdvice(t *testing.T) {
	for _, result := range []string{itagent.TrustMatched, itagent.TrustMismatch, itagent.TrustRevoked, itagent.TrustSignature, itagent.TrustBlocked, itagent.TrustUnknown} {
		var out bytes.Buffer
		showVerify(&out, &itagent.TrustCheck{Result: result, Program: "p"})
		if (result == itagent.TrustMatched) != strings.Contains(out.String(), "OK:") || !strings.Contains(out.String(), "Next step:") {
			t.Errorf("%s: %s", result, out.String())
		}
	}
}
