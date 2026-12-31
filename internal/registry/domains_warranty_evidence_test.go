package registry

import (
	"archive/zip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	proofTenant   = "55555555-5555-4555-8555-555555555555"
	proofWarranty = "20147cc9-3664-427a-af2d-b3fe96b7292c"
	proofFailure  = "1b1bd32c-9532-4df3-aea8-30069c78f81a"
)

func testProofBundle(t *testing.T) (*warrantyBundle, json.RawMessage) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "proof.zip")
	data, err := json.Marshal(map[string]any{
		"maturity": "Preview", "tenantGuid": proofTenant, "reviewRequired": true, "keepOriginalPartForReview": true,
		"source":   map[string]any{"failureGuid": proofFailure, "assetGuid": recoveryAssetGUID, "recordedCost": nil},
		"warranty": map[string]any{"warrantyGuid": proofWarranty},
	})
	if err != nil {
		t.Fatal(err)
	}
	return &warrantyBundle{output: out, tenant: proofTenant, warranty: proofWarranty, failure: proofFailure, files: make(map[string]string)}, data
}

func TestEvidenceIsReadOnlyLocalFileFlagsStayOffTheWire(t *testing.T) {
	path := "/api/warranties/" + proofWarranty + "/evidence/" + proofFailure
	args := []string{"evidence", proofWarranty, proofFailure}
	req, err := runRegisteredDomainCommand(t, "warranty", args...)
	if err != nil || len(req) != 1 || req[0].path != path || req[0].method != "GET" || len(req[0].query) != 0 || len(req[0].body) != 0 {
		t.Fatalf("unexpected evidence read: %v", err)
	}
	dest := filepath.Join(t.TempDir(), "review.zip")
	// The stub returns {}, so the command must not read the named attachments or create an archive.
	req, err = runRegisteredDomainCommand(t, "warranty", append(args, "--bundle", dest, "--part-photo", "private.jpg", "--invoice-file", "original.pdf", "--work-file", "ticket.png", "--serial-photo", "serial.jpg")...)
	if err == nil || len(req) != 1 || req[0].path != path || len(req[0].query) != 0 || len(req[0].body) != 0 || strings.Contains(err.Error(), "private.jpg") {
		t.Fatalf("local flags exposed or unrelated response used: %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Error("archive created for an unrelated response")
	}
	for _, bad := range [][]string{
		{"evidence", "1", proofFailure}, {"evidence", proofWarranty, emptyUUIDValue}, {"evidence", proofWarranty},
		{"evidence", proofWarranty, proofFailure, "--send"}, {"evidence", proofWarranty, proofFailure, "--bundle", "not-a.zip.pdf"},
		{"evidence", proofWarranty, proofFailure, "--invoice-file", "private.pdf"},
	} {
		if calls, err := runRegisteredDomainCommand(t, "warranty", bad...); err == nil || len(calls) > 0 {
			t.Error("invalid evidence options made a call")
		}
	}
}

func TestWarrantyBundlePreservesOriginalsAndListsMissingFiles(t *testing.T) {
	b, data := testProofBundle(t)
	file := filepath.Join(t.TempDir(), "confidential name.pdf")
	original := "%PDF-1.6\nlocal proof\n"
	if err := os.WriteFile(file, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	b.files["invoice-file"] = file
	if n, err := b.write(data); err != nil || n == 0 {
		t.Fatalf("writing archive: %v", err)
	}
	archive, err := zip.OpenReader(b.output)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	entries := map[string]string{}
	for _, f := range archive.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		buf, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries[f.Name] = string(buf)
	}
	if len(entries) != 3 || entries["originals/invoice-file.pdf"] != original || !strings.Contains(entries["review.txt"], "part-photo missing") || !strings.Contains(entries["records.json"], "null") || strings.Contains(entries["review.txt"], file) {
		t.Error("missing or incorrect local evidence")
	}
	if _, err := b.write(data); err == nil {
		t.Error("overwrote an existing review")
	}
}

func TestWarrantyBundleRefusesWrongMatchOrAttachment(t *testing.T) {
	b, data := testProofBundle(t)
	for _, key := range []string{proofTenant, proofFailure, proofWarranty, recoveryAssetGUID} {
		bad := json.RawMessage(strings.Replace(string(data), key, emptyUUIDValue, 1))
		if _, err := b.write(bad); err == nil {
			t.Error("saved unrelated warranty data")
		}
	}
	local := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.WriteFile(local, []byte("%PDF-1.6\n"), 0600); err != nil {
		t.Fatal(err)
	}
	b.files["part-photo"] = local
	if _, err := b.write(data); err == nil {
		t.Error("accepted PDF as photograph")
	}
	b.files["part-photo"] = filepath.Dir(local)
	if _, err := b.write(data); err == nil {
		t.Error("accepted directory as photograph")
	}
	if _, err := os.Stat(b.output); !os.IsNotExist(err) {
		t.Error("left a partial file")
	}
}

func deadlineReply(known bool, value string) json.RawMessage {
	return json.RawMessage(`{"maturity":"Preview","tenantGuid":"` + proofTenant + `","reviewRequired":true,"keepOriginalPartForReview":true,"claimDeadlineKnown":` +
		strconv.FormatBool(known) + `,"source":{"failureGuid":"` + proofFailure + `","assetGuid":"` + recoveryAssetGUID + `","recordedCost":null},"warranty":{"warrantyGuid":"` +
		proofWarranty + `","title":"Pump","endDate":"2026-05-04T00:00:00Z","claimDeadline":` + value + `}}`)
}

func TestWarrantyBundleStatesRecordedOrUnknownDeadline(t *testing.T) {
	for _, tc := range []struct {
		known        bool
		value, state string
	}{
		{true, `"2027-03-01"`, "Recorded filing deadline 2027-03-01"},
		{false, "null", "Filing deadline unknown"},
	} {
		b, _ := testProofBundle(t)
		if _, err := b.write(deadlineReply(tc.known, tc.value)); err != nil {
			t.Fatalf("deadline %s: %v", tc.value, err)
		}
		archive, err := zip.OpenReader(b.output)
		if err != nil {
			t.Fatal(err)
		}
		entries := map[string]string{}
		for _, f := range archive.File {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			buf, err := io.ReadAll(r)
			_ = r.Close()
			if err != nil {
				t.Fatal(err)
			}
			entries[f.Name] = string(buf)
		}
		_ = archive.Close()
		if !strings.Contains(entries["review.txt"], tc.state) || strings.Contains(entries["review.txt"], "2026-05-04") ||
			!strings.Contains(entries["records.json"], `"claimDeadline": `+tc.value) {
			t.Errorf("deadline %s misstated in the archive", tc.value)
		}
	}
	for _, bad := range []json.RawMessage{
		deadlineReply(true, "null"), deadlineReply(false, `"2027-03-01"`),
		deadlineReply(true, `"2027-02-30"`), deadlineReply(true, `""`), deadlineReply(true, `"2027-03-01T00:00:00Z"`),
	} {
		b, _ := testProofBundle(t)
		if _, err := b.write(bad); err == nil {
			t.Error("accepted a contradictory or invalid deadline")
		}
		if _, err := os.Stat(b.output); !os.IsNotExist(err) {
			t.Error("left an archive for an invalid deadline")
		}
	}
}

func runWarrantyReply(t *testing.T, reply, format string, args ...string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, reply)
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "deadline-token",
		ExpiresAt: time.Now().Add(time.Hour), TenantGUID: proofTenant}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	api := client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{}, logger)
	command := buildDomainCommand(findDomain("warranty"), func() (*client.APIClient, error) { return api, nil }, logger, &format, &ExportConfig{})
	command.SetArgs(args)
	var err error
	out := captureRegistryStdout(t, func() { err = command.Execute() })
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestWarrantyCommandsShowRecordedAndUnknownDeadlines(t *testing.T) {
	match := func(value string) string {
		return `{"source":{"failureGuid":"` + proofFailure + `","recordedCost":null},"warranty":{"warrantyGuid":"` + proofWarranty +
			`","title":"Pump\u001b[2J","endDate":"2026-05-04T00:00:00Z","claimDeadline":` + value + `}}`
	}
	reply := `{"maturity":"Preview","claimDeadlineKnown":false,"candidates":[{"recordedCost":null,"matches":[` + match(`"2027-03-01"`) + "," + match("null") + `]}]}`
	table := runWarrantyReply(t, reply, "table", "find-money")
	_, deadlines, found := strings.Cut(table, "Filing deadlines")
	if !found || !strings.Contains(deadlines, "2027-03-01  warranty "+proofWarranty+"  failure "+proofFailure) ||
		!strings.Contains(deadlines, "unknown, check the warranty terms") || strings.Contains(deadlines, "2026-05-04") || strings.Contains(table, "\x1b") {
		t.Errorf("unclear deadlines in table:\n%s", table)
	}
	var data any
	if out := runWarrantyReply(t, reply, "json", "find-money"); json.Unmarshal([]byte(out), &data) != nil ||
		!strings.Contains(out, `"claimDeadline": null`) || !strings.Contains(out, `"claimDeadline": "2027-03-01"`) || strings.Contains(out, "Filing deadlines") {
		t.Error("JSON output lost a deadline or contains extra text")
	}
	if out := runWarrantyReply(t, `{"candidates":[]}`, "table", "find-money"); strings.Contains(out, "Filing deadlines") {
		t.Error("listed deadlines without matches")
	}
	if out := runWarrantyReply(t, string(deadlineReply(true, `"2027-03-01"`)), "table", "evidence", proofWarranty, proofFailure); !strings.Contains(out, "2027-03-01  warranty "+proofWarranty) {
		t.Error("evidence table hides the deadline")
	}
	bundle := filepath.Join(t.TempDir(), "review.zip")
	if out := runWarrantyReply(t, string(deadlineReply(true, `"2027-03-01"`)), "json", "evidence", proofWarranty, proofFailure, "--bundle", bundle); !strings.Contains(out, `"claimDeadline": "2027-03-01"`) || !strings.Contains(out, `"submitted": false`) {
		t.Error("bundle summary hides the deadline or claims submission")
	}
}

func TestWarrantyHelpExplainsDeadlines(t *testing.T) {
	if help := warrantyFindMoney().Description; strings.Contains(help, "no claim deadlines") || !strings.Contains(help, "filing deadlines") {
		t.Error("find-money help misstates deadline handling")
	}
	if !strings.Contains(warrantyEvidence().Description, "unknown filing deadline") {
		t.Error("evidence help omits unknown deadlines")
	}
}
