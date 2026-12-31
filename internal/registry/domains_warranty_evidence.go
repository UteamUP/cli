package registry

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/security"
)

const warrantyEvidenceTool = "UteamupWarrantyEvidence"

func warrantyEvidence() Action {
	return Action{
		Name: "evidence", Description: "Preview: review a single warranty and failure match, with its recorded or unknown filing deadline. Save an optional local ZIP for review. No claim or documents are sent",
		HTTPMethod: "GET", RESTPath: "{warrantyGuid}/evidence/{failureGuid}", ToolName: warrantyEvidenceTool,
		Args: []ArgDef{
			{Name: "warranty-guid", BodyName: "warrantyGuid", Type: "non-empty-uuid", Required: true, Description: "Warranty GUID from find-money"},
			{Name: "failure-guid", BodyName: "failureGuid", Type: "non-empty-uuid", Required: true, Description: "Failure GUID from the same match"},
		},
		RejectExtraArgs: true, DisableResponseExport: true,
		Flags: []FlagDef{
			{Name: "bundle", Type: "string", LocalOnly: true, Description: "New local .zip file for review, including the selected original files and their embedded metadata"},
			{Name: "invoice-file", Type: "string", LocalOnly: true, Description: "Include a local invoice PDF, PNG or JPEG in --bundle (10 MiB maximum)"},
			{Name: "work-file", Type: "string", LocalOnly: true, Description: "Include a local repair record PDF, PNG or JPEG in --bundle (10 MiB maximum)"},
			{Name: "part-photo", Type: "string", LocalOnly: true, Description: "Include a local photo of the old part in --bundle (PNG or JPEG, 10 MiB maximum)"},
			{Name: "serial-photo", Type: "string", LocalOnly: true, Description: "Include a local photo of the serial number in --bundle (PNG or JPEG, 10 MiB maximum)"},
		},
	}
}

// These are the only local string flags. Neither their paths nor their bytes can be request parameters.
func isEvidencePath(action Action, flag FlagDef) bool {
	if action.ToolName != warrantyEvidenceTool || flag.Type != "string" || !flag.LocalOnly {
		return false
	}
	switch flag.Name {
	case "bundle", "invoice-file", "work-file", "part-photo", "serial-photo":
		return true
	}
	return false
}

type warrantyBundle struct {
	output, tenant, warranty, failure string
	files                             map[string]string
	deadline                          string // Set by validate. Empty when no filing deadline is recorded.
}

func prepareWarrantyBundle(cmd *cobra.Command, action Action, args []string, api *client.APIClient) (*warrantyBundle, error) {
	if action.ToolName != warrantyEvidenceTool {
		return nil, nil
	}
	bundle := &warrantyBundle{files: make(map[string]string)}
	for _, flag := range action.Flags {
		if !isEvidencePath(action, flag) || !cmd.Flags().Changed(flag.Name) {
			continue
		}
		path, err := cmd.Flags().GetString(flag.Name)
		if err != nil || strings.TrimSpace(path) == "" {
			return nil, fmt.Errorf("--%s requires a local path", flag.Name)
		}
		if flag.Name == "bundle" {
			bundle.output = path
		} else {
			bundle.files[flag.Name] = path
		}
	}
	if bundle.output == "" && len(bundle.files) == 0 {
		return nil, nil
	}
	if !strings.EqualFold(filepath.Ext(bundle.output), ".zip") || len(args) != 2 {
		return nil, fmt.Errorf("choose one warranty and failure and supply --bundle with a new .zip file")
	}
	if client.EnsureDownloadOutputIsFree(bundle.output) != nil {
		return nil, fmt.Errorf("choose a new --bundle path in a writable directory")
	}
	tenant, err := api.SelectedTenantGUID()
	if err != nil || !uuidValuePattern.MatchString(tenant) || tenant == emptyUUIDValue {
		return nil, fmt.Errorf("select a tenant before preparing a warranty bundle")
	}
	bundle.tenant, bundle.warranty, bundle.failure = tenant, strings.TrimSpace(args[0]), strings.TrimSpace(args[1])
	return bundle, nil
}

// Only archive a response about the exact two records in the selected tenant, even if an older
// API returns a successful empty body or a different endpoint's JSON.
func (b *warrantyBundle) validate(raw json.RawMessage) error {
	var evidence struct {
		Maturity, TenantGuid                                        string
		ReviewRequired, KeepOriginalPartForReview                   bool
		ClaimDeadlineKnown, SubmittedByThisRequest, PaymentVerified bool
		Source                                                      struct{ FailureGuid, AssetGuid string }
		Warranty                                                    struct {
			WarrantyGuid  string
			ClaimDeadline *string
		}
	}
	if len(raw) > 1024*1024 || json.Unmarshal(raw, &evidence) != nil || evidence.Maturity != "Preview" ||
		!evidence.ReviewRequired || !evidence.KeepOriginalPartForReview ||
		evidence.SubmittedByThisRequest || evidence.PaymentVerified ||
		!strings.EqualFold(evidence.TenantGuid, b.tenant) || !strings.EqualFold(evidence.Warranty.WarrantyGuid, b.warranty) ||
		!strings.EqualFold(evidence.Source.FailureGuid, b.failure) || !uuidValuePattern.MatchString(evidence.Source.AssetGuid) ||
		evidence.Source.AssetGuid == emptyUUIDValue {
		return fmt.Errorf("the reply does not identify the selected tenant and warranty match for review")
	}
	deadline, err := recordedDeadline(evidence.Warranty.ClaimDeadline)
	if err != nil {
		return err
	}
	if evidence.ClaimDeadlineKnown != (deadline != "") {
		return fmt.Errorf("the reply is inconsistent about the filing deadline")
	}
	b.deadline = deadline
	return nil
}

func (b *warrantyBundle) write(raw json.RawMessage) (int64, error) {
	if err := b.validate(raw); err != nil {
		return 0, err
	}
	var archive, formatted bytes.Buffer
	if err := json.Indent(&formatted, raw, "", "  "); err != nil {
		return 0, fmt.Errorf("invalid warranty evidence")
	}
	zw := zip.NewWriter(&archive)
	add := func(name string, data []byte) error {
		header := &zip.FileHeader{Name: name, Method: zip.Store}
		header.SetMode(0600)
		file, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		return err
	}
	if err := add("records.json", formatted.Bytes()); err != nil {
		return 0, err
	}
	var review strings.Builder
	fmt.Fprintf(&review, "Preview — warranty review only\n\nTenant %s\nWarranty %s\nFailure %s\n\n", b.tenant, b.warranty, b.failure)
	review.WriteString("Check records.json against the originals. Keep the old part for inspection.\n")
	if b.deadline == "" {
		review.WriteString("Filing deadline unknown. Check the warranty terms.\n")
	} else {
		fmt.Fprintf(&review, "Recorded filing deadline %s (the last day counts in full, UTC). Confirm it in the terms.\n", b.deadline)
	}
	review.WriteString("Confirm coverage, exclusions, payment and earlier claims separately.\n")
	review.WriteString("The warranty end is not a filing deadline. No claim has been sent by this command.\n\n")
	review.WriteString("Local originals selected for review (unverified, may include private metadata)\n")
	for _, kind := range []string{"invoice-file", "work-file", "part-photo", "serial-photo"} {
		path := b.files[kind]
		if path == "" {
			fmt.Fprintf(&review, "- %s missing\n", kind)
			continue
		}
		data, err := security.ReadFile(path, 10<<20)
		if err != nil {
			return 0, fmt.Errorf("--%s requires a regular readable file of at most 10 MiB", kind)
		}
		var ext string
		switch http.DetectContentType(data) {
		case "image/png":
			ext = ".png"
		case "image/jpeg":
			ext = ".jpg"
		case "application/pdf":
			if !strings.HasSuffix(kind, "-photo") {
				ext = ".pdf"
			}
		}
		if ext == "" {
			return 0, fmt.Errorf("unsupported file format for --%s", kind)
		}
		name := "originals/" + kind + ext
		if err := add(name, data); err != nil {
			return 0, err
		}
		fmt.Fprintf(&review, "- %s\n", name)
	}
	if err := add("review.txt", []byte(review.String())); err != nil {
		return 0, err
	}
	if err := zw.Close(); err != nil {
		return 0, err
	}
	written, err := client.WriteDownloadFile(b.output, bytes.NewReader(archive.Bytes()))
	if err != nil {
		return 0, fmt.Errorf("could not save --bundle to a new local file")
	}
	return written, nil
}
