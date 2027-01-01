package registry

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCameraReadRequiresAtLeastOneGuidAndUsesOnlyTheRequestedPage(t *testing.T) {
	id := "a336b634-bb53-414e-b369-067c8918cf92"
	req, err := runRegisteredDomainCommand(t, "camera", "list", "--asset-guid", id, "--after", id)
	if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/v1/workorder-clips" ||
		url.Values(req[0].query).Get("assetGuid") != id || url.Values(req[0].query).Get("after") != id || len(req[0].query) != 2 || len(req[0].body) != 0 {
		t.Fatal("expected one metadata read", err)
	}
	for _, args := range [][]string{{"list"}, {"list", "--after", id}, {"list", "--workorder-guid", "5"}, {"list", "--asset-guid", emptyUUIDValue},
		{"clip-prepare", "--video", "local.mp4", "--capture-file", "capture.json"}, {"clip-add", "--document-guid", id, "--version-guid", id, "--capture-file", "capture.json", "--confirm=false"},
		{"clip-receipt", "--video", "local.mp4"}, {"pause"}, {"check", "--quote"}} {
		req, err := runRegisteredDomainCommand(t, "camera", args...)
		if err == nil || len(req) != 0 {
			t.Fatalf("unexpected request with %v", args)
		}
	}
}

func TestCameraCommandsPreserveOriginalCaptureAndRequireFreshAttachmentApproval(t *testing.T) {
	id := "55555555-5555-4555-8555-555555555555"
	capture := map[string]any{"actorGuid": id, "tenantGuid": id, "operationGuid": id, "workorderGuid": id, "assetGuid": id,
		"capturedAtUtc": "2026-02-01T00:00:00Z", "wasRunning": false, "sourceSha256": strings.Repeat("a", 64), "confirmed": true}
	path := filepath.Join(t.TempDir(), "capture.json")
	data, _ := json.Marshal(capture)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	req, err := runRegisteredDomainCommand(t, "camera", "clip-receipt", "--capture-file", path)
	// The common recorder returns an empty JSON object. The client must not accept that as a receipt.
	if err == nil || len(req) != 1 || req[0].path != "/api/v1/workorder-clips/receipt" || len(req[0].query) != 0 ||
		len(req[0].body) != 9 || req[0].body["wasRunning"] != false || req[0].body["sourceSha256"] != capture["sourceSha256"] {
		t.Fatal("incorrect receipt request", err)
	}
	add := []string{"clip-add", "--document-guid", id, "--version-guid", id, "--capture-file", path}
	if req, err = runRegisteredDomainCommand(t, "camera", add...); err == nil || len(req) != 0 {
		t.Fatal("missing confirmation sent")
	}
	req, err = runRegisteredDomainCommand(t, "camera", append(add, "--confirm")...)
	if err == nil || len(req) != 1 || req[0].path != "/api/v1/workorder-clips/attach" || len(req[0].body) != 4 ||
		req[0].body["confirmed"] != true || req[0].body["documentVersionGuid"] != id {
		t.Fatal("incorrect attachment request", err)
	}
	original, ok := req[0].body["request"].(map[string]any)
	if !ok || len(original) != 9 || original["operationGuid"] != id || original["wasRunning"] != false {
		t.Fatal("changed original")
	}
	for key, value := range map[string]any{"wasRunning": nil, "actorGuid": emptyUUIDValue, "confirmed": false,
		"capturedAtUtc": "2026-01-01T00:00:00+01:00", "sourceSha256": "123", "url": "unexpected"} {
		prior, exists := capture[key]
		capture[key] = value
		if _, err := cameraPayload(Action{Name: "clip-receipt"}, capture, nil); err == nil {
			t.Fatalf("accepted %s", key)
		}
		if exists {
			capture[key] = prior
		} else {
			delete(capture, key)
		}
	}
	for _, action := range findDomain("camera").Actions {
		if !action.DisableResponseExport || action.MCPOnly {
			t.Fatalf("unsafe camera action %s", action.Name)
		}
		if action.Name != "list" {
			safe, _ := redactSensitiveActionValues(action, capture, nil)
			for key, value := range safe {
				if value != "[REDACTED]" {
					t.Fatalf("leaked %s to diagnostics", key)
				}
			}
		}
	}
}
