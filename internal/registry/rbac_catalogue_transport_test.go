package registry

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/logging"
)

// Exercise every registered action, including write, upload, download and MCP-only
// commands. A 403 must produce an error with no success output or transport fallback.
func TestEveryRegisteredActionPreservesPermissionDenial(t *testing.T) {
	const guid = "11111111-1111-4111-8111-111111111111"
	const body = `{"error":"Permission denied"}`
	directory := t.TempDir()
	t.Setenv("HOME", directory)
	t.Setenv("USERPROFILE", directory)
	file := filepath.Join(directory, "request.json")
	if err := os.WriteFile(file, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("X-Tenant-Guid") != guid || r.Header.Get("Authorization") != "Bearer rbac-denied" {
			t.Error("command lost the authenticated tenant boundary")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	for _, method := range []string{"login", "saml", "apikey"} {
		if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "rbac-denied",
			AuthMethod: method, ExpiresAt: time.Now().Add(time.Hour), TenantGUID: guid}); err != nil {
			t.Fatal(err)
		}
		api := client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logging.New(logging.LevelError))
		for _, domain := range DefaultRegistry.Domains() {
			for _, action := range domain.Actions {
				t.Run(method+"/"+domain.Name+"/"+action.Name, func(t *testing.T) {
					args := []string{}
					reviewed := rbacReviewedInputs(action.ToolName, guid)
					for _, argument := range action.Args {
						value := rbacInputValue(argument.Type, guid)
						if len(argument.AllowedValues) > 0 {
							value = argument.AllowedValues[0]
						}
						if input, ok := reviewed[argument.Name]; ok {
							value = input
						}
						args = append(args, value)
					}
					for _, flag := range action.Flags {
						input, hasInput := reviewed[flag.Name]
						if !flag.Required && !flag.MustBeTrue && !hasInput {
							continue
						}
						value := rbacInputValue(flag.Type, guid)
						if len(flag.AllowedValues) > 0 {
							value = flag.AllowedValues[0]
						}
						if flag.JSONFile || flag.RootJSONObjectFile || flag.UploadFile {
							value = file
							original := reviewedOriginalFixture(action.ToolName, guid)
							if hasInput {
								original = input
							}
							if original != "" {
								value = filepath.Join(t.TempDir(), "original.json")
								if err := os.WriteFile(value, []byte(original), 0600); err != nil {
									t.Fatal(err)
								}
							}
						} else if hasInput {
							value = input
						}
						if flag.Type == "string" && strings.HasPrefix(flag.Name, "expected-updated-at") {
							value = rbacRevision
						}
						if action.ToolName == "UteamupStockDemandDraftsHuman" && flag.Name == "review" {
							value = strings.Repeat("a1", 32)
						}
						if flag.Timestamp {
							value = "2027-01-10T08:00:00Z"
						}
						if flag.StrongETag {
							value = `"rbac-version"`
						}
						if flag.Sensitive {
							protected := filepath.Join(t.TempDir(), "protected-input")
							if err := os.WriteFile(protected, []byte(value), 0600); err != nil {
								t.Fatal(err)
							}
							args = append(args, "--"+flag.Name+"-file="+protected)
						} else {
							args = append(args, "--"+flag.Name+"="+value)
						}
					}
					format := "json"
					command := buildActionCommand(domain, action, func() (*client.APIClient, error) { return api, nil },
						logging.New(logging.LevelError), &format, &ExportConfig{})
					command.SilenceErrors, command.SilenceUsage = true, true
					command.SetArgs(args)
					if action.ToolName == permitRevokeTool {
						command.SetIn(strings.NewReader("y\n")) // A person confirms before the request is sent.
					}
					before := requests.Load()
					var runErr error
					stdout := captureRegistryStdout(t, func() { runErr = command.Execute() })
					if method != "apikey" && action.MCPOnly {
						var authErr *clierrors.AuthError
						if !errors.As(runErr, &authErr) || requests.Load() != before || stdout != "" {
							t.Fatalf("API-key-only action did not fail closed for a human login: %v", runErr)
						}
						return
					}
					var apiErr *clierrors.APIError
					want := body
					if strings.HasPrefix(action.ToolName, "UteamupWorkorderClip") && strings.HasSuffix(action.ToolName, "Human") {
						// Clip steps withhold the server's body and say how to recover instead.
						want = "check camera clip-receipt using the original capture file before another attempt"
					}
					if !errors.As(runErr, &apiErr) || apiErr.StatusCode != http.StatusForbidden || apiErr.Body != want {
						t.Fatalf("permission denial was not preserved: %v", runErr)
					}
					if requests.Load()-before != 1 || stdout != "" {
						t.Fatalf("denied action: requests=%d output=%q", requests.Load()-before, stdout)
					}
				})
			}
		}
	}
}

// A canonical reviewed UTC revision (seven fractional digits, no trailing zero) that every
// original-metadata validator accepts, so the request reaches the server and its 403 is observed.
const rbacRevision = "2026-01-02T03:04:05.1234567Z"

// reviewedOriginalFixture returns a complete original-operation body for actions whose client-side
// validators refuse to send without one; any other action keeps the generic empty JSON file.
func reviewedOriginalFixture(toolName, guid string) string {
	const operation = `"idempotencyKey":"22222222-2222-4222-8222-222222222222","mutationOutcomeVersion":1`
	switch toolName {
	case "UteamupLocationKnowledgeLink":
		return `{` + operation + `,"expectedLinkGuid":null}`
	case "UteamupLocationKnowledgeUnlink":
		return `{` + operation + `,"expectedLinkGuid":"` + guid + `"}`
	case "UteamupLocationComplianceCodeCreate", "UteamupLocationAccessScheduleCreateReviewed", "UteamupLocationNodeCreate":
		return `{` + operation + `}`
	case "UteamupLocationComplianceCodeUpdate", "UteamupLocationComplianceCodeDelete",
		"UteamupLocationNodeUpdate", "UteamupLocationNodeMove":
		return `{` + operation + `,"expectedUpdatedAt":"` + rbacRevision + `"}`
	case "UteamupLocationAccessScheduleUpdateReviewed", "UteamupLocationAccessScheduleDeleteReviewed":
		return `{` + operation + `,"expectedUpdatedAtUtc":"` + rbacRevision + `"}`
	default:
		return ""
	}
}

// rbacReviewedInputs returns the arguments and flags, by name, that an action's own validator needs
// before it sends anything. File flags hold the file content. Without them the validator refuses the
// generic values first and the server's 403 is never observed.
func rbacReviewedInputs(toolName, guid string) map[string]string {
	const other = "22222222-2222-4222-8222-222222222222"
	sources := `[{"documentGuid":"` + guid + `","version":1}]`
	capture := `{"operationGuid":"` + guid + `","tenantGuid":"` + guid + `","actorGuid":"` + guid + `","workorderGuid":"` + guid +
		`","assetGuid":"` + guid + `","capturedAtUtc":"` + rbacRevision + `","wasRunning":true,"sourceSha256":"` +
		fmt.Sprintf("%x", sha256.Sum256([]byte(rbacSilentClip()))) + `","confirmed":true}`
	switch toolName {
	case "UteamupAiCreditRequestAnswer":
		return map[string]string{"other": "true"}
	case "UteamupAssetRepairOptions":
		return map[string]string{"rows-file": `[]`}
	case "UteamupMaintenanceCoverageMoveHuman":
		return map[string]string{"start-at": "2027-01-02T08:00:00Z", "revision": strings.Repeat("a1", 32)}
	case "UteamupWorkorderClips":
		return map[string]string{"asset-guid": guid}
	case "UteamupWorkorderClipPrepareHuman", "UteamupWorkorderClipReceiptHuman", "UteamupWorkorderClipAttachHuman":
		return map[string]string{"capture-file": capture, "video": rbacSilentClip()}
	case "UteamupFailureHistoryPropose":
		return map[string]string{"since": "2025"}
	case "UteamupStockTransferLotHuman":
		return map[string]string{"expected-source-catalog-sha256": strings.Repeat("A1", 32), "expected-lot-updated-at": rbacRevision,
			"expected-destination-stock-updated-at": rbacRevision}
	case "UteamupPartMergePreview":
		return map[string]string{"duplicate-guid": other}
	case "UteamupDocumentPlacePreview", "UteamupManualEstimate", "UteamupManualRead":
		return map[string]string{"sources-file": sources}
	case "UteamupManualRevise":
		return map[string]string{"action": "withdraw"}
	case "UteamupManualApproveHuman":
		return map[string]string{"lines-file": "[" + manualApprovedLine() + "]"}
	case sbomAffectedTool:
		return map[string]string{"target": "CVE-2024-1234"}
	case "UteamupWorkorderBulkPreview":
		return map[string]string{"target-date": "2027-01-02", "workorder-guid": guid}
	case "UteamupAssistantMandateRequest":
		return map[string]string{"areas": "assets", "expires-at": "2027-06-01T00:00:00Z"}
	case "UteamupAssistantChangesetPropose":
		return map[string]string{"from-json": `{"changes":[{"recordType":"asset","recordGuid":"` + guid + `","field":"name","value":"Pump"}]}`}
	case permitHistoryTool:
		return map[string]string{"location-guid": guid}
	case radioWorkorderDraftSetTool:
		return map[string]string{"asset-guid": guid}
	case "UteamupITManagementScanUpload":
		sealed := func(size int) string { return base64.StdEncoding.EncodeToString(make([]byte, size)) }
		return map[string]string{"file": `{"keyGuid":"` + guid + `","wrappedKey":"` + sealed(itScanWrappedKeyBytes) + `","nonce":"` + sealed(12) +
			`","ciphertext":"` + sealed(1) + `","tag":"` + sealed(16) + `"}`}
	case "UteamupITManagementScanChoose":
		return map[string]string{"file": `{"selections":[{"hostGuid":"` + guid + `","serviceName":"DNS","selected":true}]}`}
	case itNoiseApproveTool:
		return map[string]string{"summary-file": `{"days":30,"suggestions":[{"suggestionGuid":"` + guid + `"}]}`, "suggestion-guid": guid}
	case itNoiseUndoTool:
		return map[string]string{"undo-token": "rbac-test"}
	case itNoisePolicySaveTool, itNoisePolicyPreviewTool:
		return map[string]string{"policy-file": itPolicyJSON}
	case itAlertMuteTool:
		return map[string]string{"alert-guid": guid, "until": time.Now().Add(24 * time.Hour).UTC().Format(time.RFC3339)}
	case visitCreateTool:
		return map[string]string{"email": "contractor@example.com"}
	default:
		return nil
	}
}

// rbacSilentClip is the smallest one-second, single-track MP4 that the client's own clip check admits.
func rbacSilentClip() string {
	box := func(kind, body string) string {
		return string(binary.BigEndian.AppendUint32(nil, uint32(len(body)+8))) + kind + body
	}
	// Version and flags, two timestamps, then a time scale of 1000 and a duration of 1000.
	clock := strings.Repeat("\x00", 12) + "\x00\x00\x03\xe8\x00\x00\x03\xe8"
	description := "\x00\x00\x00\x00\x00\x00\x00\x01" + box("avc1", "")
	media := box("mdhd", clock) + box("hdlr", strings.Repeat("\x00", 8)+"vide") + box("minf", box("stbl", box("stsd", description)))
	return box("ftyp", "isomisom") + box("moov", box("mvhd", clock)+box("trak", box("mdia", media))) + box("mdat", "x")
}

func rbacInputValue(kind, guid string) string {
	switch kind {
	case "uuid", "non-empty-uuid", "stringSlice":
		return guid
	case "int", "float", "decimal":
		return "1"
	case "bool":
		return "true"
	default:
		return "rbac-test"
	}
}
