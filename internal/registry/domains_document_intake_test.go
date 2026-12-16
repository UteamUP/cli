package registry

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Phase 2 document intake: SharePoint folder import, the photo gallery and bulk code tagging.

func TestDocumentIntakeActionsMirrorTheBackendTools(t *testing.T) {
	tests := []struct {
		domain, action, tool, method, path string
	}{
		{"document-import", "sharepoint-preview", "UteamupDocumentimportSharepointPreview", "GET", "/api/documentimport/sharepoint/preview"},
		{"document-import", "sharepoint-commit", "UteamupDocumentimportSharepointCommit", "POST", "/api/documentimport/sharepoint/commit"},
		{"document", "photos", "UteamupDocumentPhotos", "GET", "/api/document/photos"},
		{"document", "attach-many", "UteamupDocumentplacementAttachMany", "POST", "/api/documentplacement/attach-many"},
	}
	for _, test := range tests {
		t.Run(test.domain+"/"+test.action, func(t *testing.T) {
			domain := findDomain(test.domain)
			if domain == nil {
				t.Fatalf("expected %s domain to be registered", test.domain)
			}
			action := findAction(domain, test.action)
			if action == nil {
				t.Fatalf("expected %q action on %s", test.action, test.domain)
			}
			if action.ToolName != test.tool {
				t.Errorf("ToolName = %q, want %q", action.ToolName, test.tool)
			}
			if action.HTTPMethod != test.method {
				t.Errorf("HTTPMethod = %q, want %q", action.HTTPMethod, test.method)
			}
			if path, _ := buildRESTPath(domain, *action, map[string]any{}); path != test.path {
				t.Errorf("path = %q, want %q", path, test.path)
			}
		})
	}
}

func TestSharePointPreviewSendsTheFolderAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "document-import", "sharepoint-preview", "--folder", "Projects/Krokur")
	if err != nil {
		t.Fatalf("sharepoint-preview: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/documentimport/sharepoint/preview" {
		t.Fatalf("request = %s %s, want GET /api/documentimport/sharepoint/preview", request.method, request.path)
	}
	if got := request.query.Get("folder"); got != "Projects/Krokur" {
		t.Errorf("folder = %q, want Projects/Krokur", got)
	}
}

func TestSharePointCommitSendsTheItemsFileAndFolder(t *testing.T) {
	const codeGUID = "66666666-6666-4666-8666-666666666666"
	itemsFile := filepath.Join(t.TempDir(), "items.json")
	if err := os.WriteFile(itemsFile,
		[]byte(`[{"itemId":"item-1","title":"Pump drawing","kind":"drawing","revision":"2.0","codeGuids":["`+codeGUID+`"]}]`), 0o600); err != nil {
		t.Fatalf("write items file: %v", err)
	}

	request, err := runCodingCommand(t, "document-import", "sharepoint-commit",
		"--folder", "Projects/Krokur", "--items-file", itemsFile)
	if err != nil {
		t.Fatalf("sharepoint-commit: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/documentimport/sharepoint/commit" {
		t.Fatalf("request = %s %s, want POST /api/documentimport/sharepoint/commit", request.method, request.path)
	}
	if request.body["folderPath"] != "Projects/Krokur" {
		t.Errorf("folderPath = %#v, want Projects/Krokur", request.body["folderPath"])
	}
	items, ok := request.body["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items = %#v, want one item", request.body["items"])
	}
	item, _ := items[0].(map[string]any)
	if item["itemId"] != "item-1" || item["kind"] != "drawing" {
		t.Errorf("item = %#v, want item-1 drawing", item)
	}
}

func TestSharePointCommitRequiresAValidItemsFile(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "items.json")
	if err := os.WriteFile(broken, []byte(`[{"itemId":`), 0o600); err != nil {
		t.Fatalf("write items file: %v", err)
	}
	for _, args := range [][]string{
		{"sharepoint-commit", "--folder", "Projects"},
		{"sharepoint-commit", "--items-file", broken},
	} {
		request, err := runCodingCommand(t, "document-import", args...)
		if err == nil {
			t.Fatalf("%v: expected an error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s despite the missing or broken items file", args, request.method, request.path)
		}
	}
}

func TestDocumentPhotosSendsFiltersAsQuery(t *testing.T) {
	request, err := runCodingCommand(t, "document", "photos",
		"--from", "2026-09-01T00:00:00Z", "--code-guid", codingTestGUID, "--untagged-only",
		"--project-guid", codingTestGUID, "--page", "2", "--page-size", "100")
	if err != nil {
		t.Fatalf("photos: %v", err)
	}
	if request.method != http.MethodGet || request.path != "/api/document/photos" {
		t.Fatalf("request = %s %s, want GET /api/document/photos", request.method, request.path)
	}
	want := map[string]string{
		"from": "2026-09-01T00:00:00Z", "codeGuid": codingTestGUID, "untaggedOnly": "true",
		"projectGuid": codingTestGUID, "page": "2", "pageSize": "100",
	}
	for key, value := range want {
		if got := request.query.Get(key); got != value {
			t.Errorf("query %s = %q, want %q", key, got, value)
		}
	}
}

func TestDocumentPhotosRejectsANonGuidCodeBeforeSending(t *testing.T) {
	request, err := runCodingCommand(t, "document", "photos", "--code-guid", "not-a-guid")
	if err == nil {
		t.Fatal("expected a GUID validation error")
	}
	if request != nil {
		t.Fatalf("sent %s %s despite the invalid GUID", request.method, request.path)
	}
}

func TestDocumentAttachManySendsTheCodeAndDocuments(t *testing.T) {
	const docA = "77777777-7777-4777-8777-777777777777"
	const docB = "88888888-8888-4888-8888-888888888888"

	request, err := runCodingCommand(t, "document", "attach-many",
		"--code-guid", codingTestGUID, "--documents", docA+","+docB)
	if err != nil {
		t.Fatalf("attach-many: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/documentplacement/attach-many" {
		t.Fatalf("request = %s %s, want POST /api/documentplacement/attach-many", request.method, request.path)
	}
	if request.body["codeGuid"] != codingTestGUID {
		t.Errorf("codeGuid = %#v, want %s", request.body["codeGuid"], codingTestGUID)
	}
	documents, ok := request.body["documentGuids"].([]any)
	if !ok || len(documents) != 2 || documents[0] != docA || documents[1] != docB {
		t.Errorf("documentGuids = %#v, want [%s %s]", request.body["documentGuids"], docA, docB)
	}
}

func TestDocumentAttachManyRequiresAGuidCode(t *testing.T) {
	for _, args := range [][]string{
		{"attach-many", "--documents", codingTestGUID},
		{"attach-many", "--code-guid", "00000000-0000-0000-0000-000000000000", "--documents", codingTestGUID},
	} {
		request, err := runCodingCommand(t, "document", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s despite the invalid code", args, request.method, request.path)
		}
	}
}

func TestEmailByCodeMirrorsTheBackendRoute(t *testing.T) {
	domain := findDomain("document-import")
	if domain == nil {
		t.Fatal("expected document-import domain to be registered")
	}
	action := findAction(domain, "email-by-code")
	if action == nil {
		t.Fatal("expected email-by-code action on document-import")
	}
	if action.ToolName != "UteamupDocumentimportEmailListByCode" || action.HTTPMethod != "GET" {
		t.Errorf("action = %s %s, want UteamupDocumentimportEmailListByCode GET", action.ToolName, action.HTTPMethod)
	}
	want := "/api/documentimport/email/by-code/" + codingTestGUID
	if path, _ := buildRESTPath(domain, *action, map[string]any{"codeGuid": codingTestGUID}); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
}

func TestEmailByCodeSendsAGetForTheCode(t *testing.T) {
	request, err := runCodingCommand(t, "document-import", "email-by-code", codingTestGUID)
	if err != nil {
		t.Fatalf("email-by-code: %v", err)
	}
	want := "/api/documentimport/email/by-code/" + codingTestGUID
	if request.method != http.MethodGet || request.path != want {
		t.Fatalf("request = %s %s, want GET %s", request.method, request.path, want)
	}
}

func TestEmailByCodeRejectsANonGuidCodeBeforeSending(t *testing.T) {
	request, err := runCodingCommand(t, "document-import", "email-by-code", "not-a-guid")
	if err == nil {
		t.Fatal("expected a GUID validation error")
	}
	if request != nil {
		t.Fatalf("sent %s %s despite the invalid GUID", request.method, request.path)
	}
}
