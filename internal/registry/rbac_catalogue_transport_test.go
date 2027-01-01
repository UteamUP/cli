package registry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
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
					sample := rbacSampleFlags(action.ToolName, guid)
					for _, argument := range action.Args {
						value := rbacInputValue(argument.Type, guid)
						if len(argument.AllowedValues) > 0 {
							value = argument.AllowedValues[0]
						}
						args = append(args, value)
					}
					for _, flag := range action.Flags {
						override, sampled := sample[flag.Name]
						if !flag.Required && !flag.MustBeTrue && !sampled {
							continue
						}
						value := rbacInputValue(flag.Type, guid)
						if len(flag.AllowedValues) > 0 {
							value = flag.AllowedValues[0]
						}
						if flag.JSONFile || flag.RootJSONObjectFile || flag.UploadFile {
							value = file
							if original := reviewedOriginalFixture(action.ToolName, guid); original != "" {
								value = filepath.Join(t.TempDir(), "original.json")
								if err := os.WriteFile(value, []byte(original), 0600); err != nil {
									t.Fatal(err)
								}
							}
						}
						if flag.Type == "string" && strings.HasPrefix(flag.Name, "expected-updated-at") {
							value = rbacRevision
						}
						if flag.StrongETag {
							value = `"rbac-version"`
						}
						if sampled {
							value = override
							if flag.JSONFile || flag.RootJSONObjectFile || flag.UploadFile {
								value = filepath.Join(t.TempDir(), "sample.json")
								if err := os.WriteFile(value, []byte(override), 0600); err != nil {
									t.Fatal(err)
								}
							}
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
					if method == "apikey" && action.HumanOnly {
						if runErr == nil || !strings.Contains(runErr.Error(), "needs a signed-in person") || requests.Load() != before || stdout != "" {
							t.Fatalf("person-only action did not fail closed for an API key: %v", runErr)
						}
						return
					}
					wantBody := body
					switch action.ToolName {
					case "UteamupWorkorderClipPrepareHuman", "UteamupWorkorderClipReceiptHuman", "UteamupWorkorderClipAttachHuman":
						// Clip commands withhold the server's text and always give this recovery step.
						wantBody = "check camera clip-receipt using the original capture file before another attempt"
					}
					var apiErr *clierrors.APIError
					if !errors.As(runErr, &apiErr) || apiErr.StatusCode != http.StatusForbidden || apiErr.Body != wantBody {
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

// rbacSampleFlags returns valid flag values, by flag name, for actions whose client-side validators
// need more than a value of the right type. Without them the request never reaches the server and
// its 403 is not observed. JSON and upload file flags hold the file content.
func rbacSampleFlags(toolName, guid string) map[string]string {
	const other = "22222222-2222-4222-8222-222222222222"
	sources := `[{"documentGuid":"` + guid + `","version":1}]`
	digest := strings.Repeat("a", 64)
	clip := rbacSilentClip()
	clipSum := sha256.Sum256([]byte(clip))
	capture := `{"operationGuid":"` + guid + `","tenantGuid":"` + guid + `","actorGuid":"` + guid +
		`","workorderGuid":"` + guid + `","assetGuid":"` + guid + `","capturedAtUtc":"` + rbacRevision +
		`","wasRunning":false,"sourceSha256":"` + hex.EncodeToString(clipSum[:]) + `","confirmed":true}`
	switch toolName {
	case "UteamupAiCreditRequestAnswer":
		return map[string]string{"other": "true"}
	case "UteamupAssetRepairOptions":
		return map[string]string{"rows-file": `[]`}
	case "UteamupMaintenanceCoverageMoveHuman":
		return map[string]string{"start-at": "2026-01-02T03:04:05Z", "revision": digest}
	case "UteamupWorkorderClips":
		return map[string]string{"asset-guid": guid}
	case "UteamupWorkorderClipPrepareHuman", "UteamupWorkorderClipReceiptHuman", "UteamupWorkorderClipAttachHuman":
		return map[string]string{"capture-file": capture, "video": clip}
	case "UteamupStockTransferLotHuman":
		return map[string]string{"expected-source-catalog-sha256": strings.ToUpper(digest),
			"expected-lot-updated-at": rbacRevision, "expected-destination-stock-updated-at": rbacRevision}
	case "UteamupStockDemandDraftsHuman":
		return map[string]string{"review": digest}
	case "UteamupPartMergePreview":
		return map[string]string{"duplicate-guid": other}
	case "UteamupManualEstimate", "UteamupManualRead", "UteamupDocumentPlacePreview":
		return map[string]string{"sources-file": sources}
	case "UteamupManualRevise":
		return map[string]string{"action": "exclude", "proposal-guid": guid}
	case "UteamupManualApproveHuman":
		return map[string]string{"lines-file": "[" + manualApprovedLine() + "]"}
	case "UteamupWorkorderBulkPreview":
		return map[string]string{"target-date": "2026-01-02", "workorder-guid": guid}
	case "VesselPackIssue":
		return map[string]string{"planned-return-at": "2027-02-01T08:00:00Z"}
	case "VesselPackReturn":
		return map[string]string{"final": "true", "declared-operation-count": "1"}
	default:
		return nil
	}
}

// rbacSilentClip returns the smallest one-second, single-track H.264 MP4 structure that the local
// clip check accepts. It holds no recording.
func rbacSilentClip() string {
	box := func(name, payload string) string {
		size := make([]byte, 4)
		binary.BigEndian.PutUint32(size, uint32(8+len(payload)))
		return string(size) + name + payload
	}
	clock := make([]byte, 20)
	binary.BigEndian.PutUint32(clock[12:], 1000)
	binary.BigEndian.PutUint32(clock[16:], 1000)
	header := string(clock)
	table := box("stbl", box("stsd", "\x00\x00\x00\x00\x00\x00\x00\x01"+box("avc1", "")))
	media := box("mdia", box("mdhd", header)+box("hdlr", strings.Repeat("\x00", 8)+"vide")+box("minf", table))
	return box("ftyp", "isom\x00\x00\x00\x00") + box("moov", box("mvhd", header)+box("trak", media)) + box("mdat", "\x01")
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
