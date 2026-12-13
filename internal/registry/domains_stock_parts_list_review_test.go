package registry

import (
	"net/http"
	"testing"
)

const partsListReviewSecondGUID = "22222222-2222-4222-8222-222222222222"

func TestStockPartsListReviewActionsMirrorTheBackendRoutes(t *testing.T) {
	session := map[string]any{"sessionGuid": codingTestGUID}
	base := "/api/stock/partslist/review"
	tests := []struct {
		action, tool, method, path string
		args                       map[string]any
	}{
		{"parts-list-review-create", "uteamup_stock_parts_list_review_create", "POST", base, nil},
		{"parts-list-review-get", "uteamup_stock_parts_list_review_get", "GET", base + "/" + codingTestGUID, session},
		{"parts-list-review-apply", "uteamup_stock_parts_list_review_apply", "POST", base + "/" + codingTestGUID + "/apply", session},
		{"parts-list-review-archive", "uteamup_stock_parts_list_review_archive", "POST", base + "/" + codingTestGUID + "/archive", session},
	}
	domain := findStockDomain(t)
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			action := findStockAction(t, test.action)
			if action.ToolName != test.tool || action.HTTPMethod != test.method || action.MCPOnly {
				t.Fatalf("action = %+v, want REST %s routed as %s", action, test.method, test.tool)
			}
			args := test.args
			if args == nil {
				args = map[string]any{}
			}
			if path, _ := buildRESTPath(domain, *action, args); path != test.path {
				t.Errorf("path = %q, want %q", path, test.path)
			}
		})
	}
}

func TestStockPartsListReviewCreateUploadsTheSheetWithTheCode(t *testing.T) {
	sheet := "PK\x03\x04 parts list"
	sheetPath := writeUploadFixture(t, "PM_8525 Part List.xlsx", sheet)
	request, err := runUploadCommand(t, "stock", "parts-list-review-create", "--file", sheetPath, "--code-guid", partsListReviewSecondGUID)
	if err != nil {
		t.Fatalf("parts-list-review-create: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/stock/partslist/review" {
		t.Fatalf("request = %s %s, want POST /api/stock/partslist/review", request.method, request.path)
	}
	if len(request.query) != 0 {
		t.Errorf("fields leaked to the query string: %v", request.query)
	}
	if request.fileField != "file" || request.fileName != "PM_8525 Part List.xlsx" || request.fileContent != sheet {
		t.Errorf("file part = %q %q, want file PM_8525 Part List.xlsx", request.fileField, request.fileName)
	}
	if got := request.fields.Get("CodeGuid"); got != partsListReviewSecondGUID {
		t.Errorf("CodeGuid = %q, want %q", got, partsListReviewSecondGUID)
	}
	if got := request.fields.Get("DocumentGuid"); got != "" {
		t.Errorf("DocumentGuid = %q, want it omitted", got)
	}
}

func TestStockPartsListReviewCreateReadsAStoredDocumentWithoutAFile(t *testing.T) {
	request, err := runUploadCommand(t, "stock", "parts-list-review-create", "--document-guid", codingTestGUID)
	if err != nil {
		t.Fatalf("parts-list-review-create: %v", err)
	}
	if request.method != http.MethodPost || request.path != "/api/stock/partslist/review" {
		t.Fatalf("request = %s %s, want POST /api/stock/partslist/review", request.method, request.path)
	}
	if request.fileField != "" {
		t.Errorf("file part %q sent without --file", request.fileField)
	}
	if got := request.fields.Get("DocumentGuid"); got != codingTestGUID {
		t.Errorf("DocumentGuid = %q, want %q", got, codingTestGUID)
	}
	if got := request.fields.Get("CodeGuid"); got != "" {
		t.Errorf("CodeGuid = %q, want it omitted", got)
	}
}

func TestStockPartsListReviewGetAndArchiveUseTheSessionRoute(t *testing.T) {
	tests := []struct{ action, method, path string }{
		{"parts-list-review-get", http.MethodGet, "/api/stock/partslist/review/" + codingTestGUID},
		{"parts-list-review-archive", http.MethodPost, "/api/stock/partslist/review/" + codingTestGUID + "/archive"},
	}
	for _, test := range tests {
		t.Run(test.action, func(t *testing.T) {
			request, err := runCodingCommand(t, "stock", test.action, codingTestGUID)
			if err != nil {
				t.Fatalf("%s: %v", test.action, err)
			}
			if request.method != test.method || request.path != test.path {
				t.Fatalf("request = %s %s, want %s %s", request.method, request.path, test.method, test.path)
			}
			if _, leaked := request.body["sessionGuid"]; leaked {
				t.Errorf("sessionGuid leaked into the body: %#v", request.body)
			}
			if len(request.query) != 0 {
				t.Errorf("query = %v, want empty", request.query)
			}
		})
	}
}

func TestStockPartsListReviewApplySendsTheRevisionAcknowledgementAndRows(t *testing.T) {
	rowsPath := writeUploadFixture(t, "rows.json", `[
		{"candidateGuid":"`+codingTestGUID+`","matchedPartGuid":"`+partsListReviewSecondGUID+`","codeGuid":"`+partsListReviewSecondGUID+`"},
		{"candidateGuid":"`+partsListReviewSecondGUID+`","createNewPart":true,"description":"Mechanical seal","partNumber":"SEAL-01","uncertaintyAcknowledged":true}
	]`)
	request, err := runCodingCommand(t, "stock", "parts-list-review-apply", codingTestGUID,
		"--revision", "3", "--acknowledged", "--rows-file", rowsPath)
	if err != nil {
		t.Fatalf("parts-list-review-apply: %v", err)
	}
	wantPath := "/api/stock/partslist/review/" + codingTestGUID + "/apply"
	if request.method != http.MethodPost || request.path != wantPath {
		t.Fatalf("request = %s %s, want POST %s", request.method, request.path, wantPath)
	}
	if request.body["revision"] != float64(3) || request.body["acknowledged"] != true {
		t.Errorf("revision/acknowledged = %#v/%#v, want 3/true", request.body["revision"], request.body["acknowledged"])
	}
	rows, ok := request.body["rows"].([]any)
	if !ok || len(rows) != 2 {
		t.Fatalf("rows = %#v, want two rows", request.body["rows"])
	}
	first, _ := rows[0].(map[string]any)
	second, _ := rows[1].(map[string]any)
	if first["matchedPartGuid"] != partsListReviewSecondGUID || first["codeGuid"] != partsListReviewSecondGUID {
		t.Errorf("first row = %#v", first)
	}
	if second["createNewPart"] != true || second["partNumber"] != "SEAL-01" || second["uncertaintyAcknowledged"] != true {
		t.Errorf("second row = %#v", second)
	}
	for _, leaked := range []string{"sessionGuid", "rowsFile"} {
		if _, sent := request.body[leaked]; sent {
			t.Errorf("%s leaked into the body: %#v", leaked, request.body)
		}
	}
}

func TestStockPartsListReviewRejectsInvalidInputBeforeSending(t *testing.T) {
	rowsPath := writeUploadFixture(t, "rows.json", `[{"candidateGuid":"`+codingTestGUID+`","createNewPart":true}]`)
	notJSON := writeUploadFixture(t, "rows.txt", "candidateGuid;createNewPart")
	cases := [][]string{
		{"parts-list-review-create", "--document-guid", "not-a-guid"},
		{"parts-list-review-create", "--document-guid", "00000000-0000-0000-0000-000000000000"},
		{"parts-list-review-create", "--document-guid", codingTestGUID, "--code-guid", "nope"},
		{"parts-list-review-get", "not-a-guid"},
		{"parts-list-review-get", codingTestGUID, "extra"},
		{"parts-list-review-archive", "00000000-0000-0000-0000-000000000000"},
		{"parts-list-review-apply", codingTestGUID, "--acknowledged", "--rows-file", rowsPath},
		{"parts-list-review-apply", codingTestGUID, "--revision", "3", "--rows-file", rowsPath},
		{"parts-list-review-apply", codingTestGUID, "--revision", "3", "--acknowledged=false", "--rows-file", rowsPath},
		{"parts-list-review-apply", codingTestGUID, "--revision", "3", "--acknowledged"},
		{"parts-list-review-apply", codingTestGUID, "--revision", "3", "--acknowledged", "--rows-file", notJSON},
		{"parts-list-review-apply", "not-a-guid", "--revision", "3", "--acknowledged", "--rows-file", rowsPath},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "stock", args...)
		if err == nil {
			t.Fatalf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Fatalf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}
