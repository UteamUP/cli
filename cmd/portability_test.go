package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/auth"
)

const (
	portabilityTenant = "b966b8c7-04a4-45d4-aa51-519ecf2ef13a" // the tenant newJournalImagesTestClient signs in to
	portabilityOther  = "0c7a5a0e-9a43-4d56-8f53-0d6b7f1f2a11"
	exportGUID        = "5b2c3d4e-0000-4000-8000-000000000052"
	secretReviewToken = "review-token-must-stay-hidden"
)

func exportFixture(status string) map[string]any {
	return map[string]any{"backupGuid": exportGUID, "tenantGuid": portabilityTenant, "backupStatus": status, "isEncrypted": true,
		"totalEntityCount": 7, "entityCounts": map[string]int{"Assets": 7, "Vendors": 0}, "createdAt": "2026-12-31T00:00:00Z"}
}

func importFixture() map[string]any {
	return map[string]any{"source": "MaintainX", "validRows": 2, "duplicateRows": 1, "reviewToken": secretReviewToken,
		"errors": []any{map[string]any{"rowNumber": 4, "message": "Name is missing\x1b[31m"}}}
}

// runPortability runs one command line against a handler and returns its output and request count.
func runPortability(t *testing.T, format string, args []string, handler http.HandlerFunc) (string, int, error) {
	t.Helper()
	calls := 0
	factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		handler(w, r)
	})
	root := &cobra.Command{Use: "ut", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newExportCommand(factory, &format), newImportCommand(factory, &format))
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	err := root.Execute()
	return out.String(), calls, err
}

func replyWith(status int, body any) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
}

func TestExportCommandsSendTheContractRequest(t *testing.T) {
	cases := []struct {
		name, method, path string
		args               []string
		status             int
		reply              any
		want               []string
	}{
		{"all", "POST", "/api/Backup/export", []string{"export", "all"}, 202, exportFixture("InProgress"), []string{"InProgress", "ut export status " + exportGUID}},
		{"history", "GET", "/api/Backup/history", []string{"export", "status"}, 200, []any{exportFixture("Completed"), exportFixture("Failed")}, []string{"Completed", "Failed"}},
		{"empty history", "GET", "/api/Backup/history", []string{"export", "status"}, 200, []any{}, []string{"No exports yet"}},
		{"one", "GET", "/api/Backup/" + exportGUID, []string{"export", "status", strings.ToUpper(exportGUID)}, 200, exportFixture("Completed"), []string{"Vendors", "Assets", "yes", "web app"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, calls, err := runPortability(t, "table", tc.args, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if r.Method != tc.method || r.URL.RequestURI() != tc.path || len(body) != 0 || r.Header.Get("X-Tenant-Guid") != portabilityTenant {
					t.Errorf("request = %s %s tenant=%s body=%q", r.Method, r.URL, r.Header.Get("X-Tenant-Guid"), body)
				}
				replyWith(tc.status, tc.reply)(w, r)
			})
			if err != nil || calls != 1 {
				t.Fatalf("calls = %d, error = %v", calls, err)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("output misses %q:\n%s", want, out)
				}
			}
		})
	}
}

func TestExportStatusKeepsZeroCountsInStructuredOutput(t *testing.T) {
	for format, want := range map[string]string{"json": `"Vendors": 0`, "yaml": "Vendors: 0"} {
		out, _, err := runPortability(t, format, []string{"export", "status", exportGUID}, replyWith(200, exportFixture("Completed")))
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%s: error = %v, output = %s", format, err, out)
		}
	}
}

func TestPortabilityRejectsAnswersFromAnotherScope(t *testing.T) {
	foreign := exportFixture("Completed")
	foreign["tenantGuid"] = portabilityOther
	foreign["backupStatus"] = "ForeignStatus"
	different := exportFixture("ForeignStatus")
	different["backupGuid"] = portabilityOther
	for name, tc := range map[string]struct {
		args  []string
		reply any
	}{
		"all":              {[]string{"export", "all"}, foreign},
		"one":              {[]string{"export", "status", exportGUID}, foreign},
		"mixed history":    {[]string{"export", "status"}, []any{exportFixture("Completed"), foreign}},
		"different export": {[]string{"export", "status", exportGUID}, different},
	} {
		t.Run(name, func(t *testing.T) {
			out, _, err := runPortability(t, "json", tc.args, replyWith(200, tc.reply))
			if err == nil || out != "" {
				t.Fatalf("error = %v, output = %q", err, out)
			}
		})
	}
}

func TestPortabilityDiscardsAnswersWhenTheSessionChanges(t *testing.T) {
	csv := writeTestImage(t, t.TempDir(), "assets.csv", []byte("Name\nPump\n"))
	commands := map[string]struct {
		args  []string
		reply any
	}{
		"all":     {[]string{"export", "all"}, exportFixture("InProgress")},
		"one":     {[]string{"export", "status", exportGUID}, exportFixture("Completed")},
		"history": {[]string{"export", "status"}, []any{exportFixture("Completed")}},
		"check":   {[]string{"import", "check", csv}, importFixture()},
	}
	sessions := map[string]auth.TokenData{
		"company": {TenantGUID: portabilityOther},
		"account": {TenantGUID: portabilityTenant, Email: "someone.else@example.com"},
	}
	for name, tc := range commands {
		for change, session := range sessions {
			t.Run(name+" "+change, func(t *testing.T) {
				out, _, err := runPortability(t, "table", tc.args, func(w http.ResponseWriter, r *http.Request) {
					next := session
					next.APIOrigin, next.AccessToken, next.AuthMethod, next.ExpiresAt = "https://"+r.Host, "next-token", "apikey", time.Now().Add(time.Hour)
					if err := auth.SaveToken(&next); err != nil {
						t.Error(err)
					}
					replyWith(200, tc.reply)(w, r)
				})
				if err == nil || !strings.Contains(err.Error(), "changed while the command ran") || out != "" {
					t.Fatalf("error = %v, output = %q", err, out)
				}
			})
		}
	}
}

func TestPortabilityExplainsServerRefusals(t *testing.T) {
	csv := writeTestImage(t, t.TempDir(), "assets.csv", []byte("Name\nPump\n"))
	all, one, check := []string{"export", "all"}, []string{"export", "status", exportGUID}, []string{"import", "check", csv}
	for name, tc := range map[string]struct {
		args   []string
		status int
		want   string
	}{
		"all denied":       {all, 403, "needs Backup.Create"},
		"status denied":    {one, 403, "needs Backup.View"},
		"check denied":     {check, 403, "needs Asset.Create"},
		"all unsupported":  {all, 405, "does not support full exports"},
		"status not found": {one, 404, "not found in the active company"},
		"all unconfirmed":  {all, 503, "check ut export status before starting another"},
		"check bad file":   {check, 400, "server says no"},
	} {
		t.Run(name, func(t *testing.T) {
			out, calls, err := runPortability(t, "table", tc.args, replyWith(tc.status, map[string]string{"message": "server says no"}))
			if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" || calls != 1 {
				t.Fatalf("calls = %d, error = %v, output = %q", calls, err, out)
			}
		})
	}
	if _, _, err := runPortability(t, "table", all, replyWith(202, map[string]any{})); err == nil || !strings.Contains(err.Error(), "not confirmed") {
		t.Fatalf("an empty receipt must not count as confirmed: %v", err)
	}
	if out, _, err := runPortability(t, "table", all, replyWith(202, exportFixture("Failed"))); err == nil || !strings.Contains(out, "Failed") {
		t.Fatalf("a failed export must be shown and fail: %v %s", err, out)
	}
}

func TestImportCheckSendsTheFileUnchangedAndHidesTheReviewToken(t *testing.T) {
	// BOM, CRLF, invalid UTF-8 and a broken row: the server judges the content, not the CLI.
	content := []byte("\xef\xbb\xbfName;Serial\r\n\"P\xe6la;1\r\n\x00,,\n")
	file := writeTestImage(t, t.TempDir(), "assets.CSV", content)
	for format, wants := range map[string][]string{
		"table": {"MaintainX", "Name is missing", "Nothing was saved"},
		"json":  {`"validRows": 2`, `"duplicateRows": 1`, `"rowNumber": 4`},
		"yaml":  {"validRows: 2", "rowNumber: 4"},
	} {
		t.Run(format, func(t *testing.T) {
			out, calls, err := runPortability(t, format, []string{"import", "check", file}, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "POST" || r.URL.RequestURI() != "/api/import/assets/check" || r.Header.Get("X-Tenant-Guid") != portabilityTenant {
					t.Errorf("request = %s %s", r.Method, r.URL)
				}
				reader, err := r.MultipartReader()
				if err != nil {
					t.Error(err)
					return
				}
				part, err := reader.NextPart()
				if err != nil {
					t.Error(err)
					return
				}
				body, _ := io.ReadAll(part)
				if part.FormName() != "file" || part.FileName() != "assets.CSV" || !bytes.Equal(body, content) {
					t.Errorf("part = %s %s %q", part.FormName(), part.FileName(), body)
				}
				if _, err := reader.NextPart(); err != io.EOF {
					t.Errorf("unexpected extra part: %v", err)
				}
				replyWith(200, importFixture())(w, r)
			})
			if err != nil || calls != 1 {
				t.Fatalf("calls = %d, error = %v", calls, err)
			}
			for _, want := range wants {
				if !strings.Contains(out, want) {
					t.Errorf("output misses %q:\n%s", want, out)
				}
			}
			if strings.Contains(out, secretReviewToken) || strings.Contains(strings.ToLower(out), "reviewtoken") || strings.Contains(out, "\x1b") {
				t.Errorf("unsafe output:\n%s", out)
			}
		})
	}
}

func TestPortabilityRejectsBadInputBeforeAnyRequest(t *testing.T) {
	dir := t.TempDir()
	csv := writeTestImage(t, dir, "assets.csv", []byte("Name\n"))
	for name, tc := range map[string]struct {
		format string
		args   []string
		want   string
	}{
		"bad guid":     {"table", []string{"export", "status", "../history"}, "backup GUID"},
		"empty guid":   {"table", []string{"export", "status", "00000000-0000-0000-0000-000000000000"}, "backup GUID"},
		"bad format":   {"csv", []string{"export", "all"}, "choose table"},
		"not csv":      {"table", []string{"import", "check", writeTestImage(t, dir, "a.xlsx", []byte("x"))}, "CSV file"},
		"empty file":   {"table", []string{"import", "check", writeTestImage(t, dir, "empty.csv", nil)}, "is empty"},
		"missing file": {"table", []string{"import", "check", filepath.Join(dir, "none.csv")}, "not found"},
		"download":     {"table", []string{"export", "download", exportGUID}, "unknown command"},
		"apply":        {"table", []string{"import", "apply", csv}, "unknown command"},
		"rollback":     {"table", []string{"import", "rollback", exportGUID}, "unknown command"},
	} {
		t.Run(name, func(t *testing.T) {
			_, calls, err := runPortability(t, tc.format, tc.args, replyWith(200, map[string]any{}))
			if err == nil || !strings.Contains(err.Error(), tc.want) || calls != 0 {
				t.Fatalf("calls = %d, error = %v", calls, err)
			}
		})
	}
}

func TestImportCheckRejectsAnIncompleteResult(t *testing.T) {
	csv := writeTestImage(t, t.TempDir(), "assets.csv", []byte("Name\n"))
	for _, missing := range []string{"source", "validRows", "duplicateRows", "errors"} {
		reply := importFixture()
		delete(reply, missing)
		if out, _, err := runPortability(t, "json", []string{"import", "check", csv}, replyWith(200, reply)); err == nil || out != "" {
			t.Errorf("without %s: error = %v, output = %q", missing, err, out)
		}
	}
}

func TestPortabilityCommandsAreRegisteredOnceAndNeedSignIn(t *testing.T) {
	want := map[string]string{"export": "all status", "import": "check"}
	for _, cmd := range rootCmd.Commands() {
		subcommands, ok := want[cmd.Name()]
		if !ok {
			continue
		}
		delete(want, cmd.Name())
		var names []string
		for _, sub := range cmd.Commands() {
			names = append(names, sub.Name())
			if commandsExemptFromAuth[sub.Name()] {
				t.Errorf("%s %s skips the sign-in check", cmd.Name(), sub.Name())
			}
		}
		if strings.Join(names, " ") != subcommands || commandsExemptFromAuth[cmd.Name()] {
			t.Errorf("%s has %v, want only %s", cmd.Name(), names, subcommands)
		}
	}
	if len(want) != 0 {
		t.Errorf("not registered: %v", want)
	}
}
