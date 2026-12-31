package registry

import (
	"archive/zip"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
