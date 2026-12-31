package registry

import (
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

func init() {
	capture := FlagDef{Name: "capture-file", Type: "string", RootJSONObjectFile: true, Required: true, Description: "Original reviewed capture JSON, including the operation GUID, observed state, UTC timestamp and source SHA-256"}
	confirm := FlagDef{Name: "confirm", Type: "bool", LocalOnly: true, MustBeTrue: true, Required: true, Description: "Confirm this exact step after reviewing the capture and both targets"}
	private := []string{"request", "operationGuid", "tenantGuid", "actorGuid", "workorderGuid", "assetGuid", "capturedAtUtc", "wasRunning", "sourceSha256", "confirmed", "documentGuid", "documentVersionGuid"}
	Register(&Domain{
		Name: "camera", APIPath: "/api/v1/workorder-clips",
		Description: "Preview. Silent work order clips for an existing job and machine. No remote capture or analysis",
		Actions: []Action{
			{Name: "list", Description: "Preview. Read clip metadata for one work order or asset. Never fetch video", ToolName: "UteamupWorkorderClips",
				HTTPMethod: "GET", UseDomainBasePath: true, RejectExtraArgs: true, DisableResponseExport: true,
				Flags: []FlagDef{
					{Name: "workorder-guid", QueryName: "workorderGuid", Type: "non-empty-uuid", Description: "Filter by work order GUID"},
					{Name: "asset-guid", QueryName: "assetGuid", Type: "non-empty-uuid", Description: "Filter by asset GUID"},
					{Name: "after", QueryName: "after", Type: "non-empty-uuid", Description: "Next cursor for the same filters"},
				}},
			{Name: "clip-prepare", Description: "Preview. Store a reviewed silent MP4 (up to ten seconds) as a tenant document. Does not link it",
				ToolName: "UteamupWorkorderClipPrepareHuman", HTTPMethod: "POST", RESTPath: "prepare",
				SensitiveBodyFields: private, RejectExtraArgs: true, DisableResponseExport: true,
				Flags: []FlagDef{capture, {Name: "video", Type: "string", Required: true, UploadFile: true, Description: "Original local silent MP4, at most 24 MiB"}, confirm}},
			{Name: "clip-receipt", Description: "Preview. Recover the matching Uploaded or Linked receipt after interruption without sending media",
				ToolName: "UteamupWorkorderClipReceiptHuman", HTTPMethod: "POST", RESTPath: "receipt", JSONBody: true,
				SensitiveBodyFields: private, RejectExtraArgs: true, DisableResponseExport: true, Flags: []FlagDef{capture}},
			{Name: "clip-add", Description: "Preview. Confirm a reviewed document version and link it to the original work order and asset together",
				ToolName: "UteamupWorkorderClipAttachHuman", HTTPMethod: "POST", RESTPath: "attach", JSONBody: true,
				SensitiveBodyFields: private, RejectExtraArgs: true, DisableResponseExport: true,
				Flags: []FlagDef{capture,
					{Name: "document-guid", BodyName: "documentGuid", Type: "non-empty-uuid", Required: true, Description: "Document GUID from the reviewed receipt"},
					{Name: "version-guid", BodyName: "documentVersionGuid", Type: "non-empty-uuid", Required: true, Description: "Exact version GUID from the same receipt"},
					confirm}},
		},
	})
}

func cameraPayload(action Action, args, query map[string]any) (map[string]any, error) {
	if action.Name == "list" {
		if query["workorderGuid"] == nil && query["assetGuid"] == nil {
			return nil, fmt.Errorf("specify --workorder-guid or --asset-guid")
		}
		return args, nil
	}
	capture := make(map[string]any, 9)
	for key, value := range args {
		if action.Name == "clip-add" && (key == "documentGuid" || key == "documentVersionGuid") {
			continue
		}
		capture[key] = value
	}
	if len(capture) != 9 || capture["confirmed"] != true {
		return nil, fmt.Errorf("use the original nine capture fields with confirmed set to true")
	}
	for _, field := range []string{"operationGuid", "tenantGuid", "actorGuid", "workorderGuid", "assetGuid"} {
		id, _ := capture[field].(string)
		if !uuidValuePattern.MatchString(id) || id == emptyUUIDValue {
			return nil, fmt.Errorf("invalid %s in capture", field)
		}
	}
	when, _ := capture["capturedAtUtc"].(string)
	instant, err := time.Parse(time.RFC3339Nano, when)
	if err != nil || instant.IsZero() || (!strings.HasSuffix(when, "Z") && !strings.HasSuffix(when, "+00:00")) || instant.Nanosecond()%100 != 0 || instant.After(time.Now().UTC().Add(5*time.Minute)) {
		return nil, fmt.Errorf("use the original UTC capturedAtUtc with at most seven significant fractional digits")
	}
	if _, ok := capture["wasRunning"].(bool); !ok {
		return nil, fmt.Errorf("wasRunning must be true or false")
	}
	digest, _ := capture["sourceSha256"].(string)
	if len(digest) != 64 || strings.ToLower(digest) != digest {
		return nil, fmt.Errorf("use the original lowercase sourceSha256")
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return nil, fmt.Errorf("invalid sourceSha256")
	}
	if action.Name == "clip-add" {
		return map[string]any{"request": capture, "documentGuid": args["documentGuid"], "documentVersionGuid": args["documentVersionGuid"], "confirmed": true}, nil
	}
	return capture, nil
}
