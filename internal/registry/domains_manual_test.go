package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

const manualAsset = "11111111-1111-4111-8111-111111111111"
const manualDocument = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
const manualKey = "22222222-2222-4222-8222-222222222222"

func manualRefs(t *testing.T, raw string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "manual.json")
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestManualFreeReviewPreservesSourceVersionsAndRetryKey(t *testing.T) {
	refs := manualRefs(t, "[{\"documentGuid\":\""+manualDocument+"\",\"version\":3}]")
	req, err := runRegisteredDomainCommand(t, "manual", "read", "--asset", manualAsset, "--idempotency-key", manualKey, "--sources-file", refs)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"idempotencyKey": manualKey, "sources": []any{map[string]any{"documentGuid": manualDocument, "version": float64(3)}}}
	if len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/v1/manuals/asset/"+manualAsset+"/read" || len(req[0].query) != 0 || !reflect.DeepEqual(req[0].body, want) {
		t.Fatalf("expected a single versioned read, got %+v", req)
	}
	for _, a := range findDomain("manual").Actions {
		if !a.DisableResponseExport || !a.RejectExtraArgs {
			t.Fatalf("unsafe defaults for %s", a.Name)
		}
		if a.Name == "read" {
			logged, _ := redactSensitiveActionValues(a, want, nil)
			if logged["sources"] != "[REDACTED]" || logged["idempotencyKey"] != "[REDACTED]" {
				t.Fatal("manual diagnostics contain review details")
			}
		}
	}
}

func TestManualReadRoutes(t *testing.T) {
	for _, tc := range []struct {
		args []string
		path string
	}{
		{[]string{"sources", "--asset", manualAsset}, "asset/" + manualAsset + "/sources"},
		{[]string{"history", "--asset", manualAsset}, "asset/" + manualAsset + "/history"},
		{[]string{"article-history", manualKey}, "article/" + manualKey + "/history"},
		{[]string{"review", manualKey}, manualKey},
		{[]string{"selection", manualKey}, manualKey + "/selection"},
		{[]string{"receipt", manualKey}, manualKey + "/receipt"},
		{[]string{"pages", manualKey, "--page", "2", "--page-size", "85"}, manualKey + "/pages"},
	} {
		req, err := runRegisteredDomainCommand(t, "manual", tc.args...)
		if err != nil {
			t.Fatal(err)
		}
		if len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/v1/manuals/"+tc.path {
			t.Fatalf("unexpected manual route %+v", req)
		}
		if tc.args[0] == "pages" {
			if !reflect.DeepEqual(req[0].query, map[string][]string{"page": {"2"}, "pageSize": {"85"}}) {
				t.Fatalf("unexpected pagination %v", req[0].query)
			}
		} else if len(req[0].query) != 0 {
			t.Fatalf("unexpected extra arguments %v", req[0].query)
		}
	}
}

func TestManualReadRejectsInvalidSourcesWithoutSending(t *testing.T) {
	prefix := "{\"documentGuid\":\"" + manualDocument + "\",\"version\":"
	row := prefix + "1}"
	for _, raw := range []string{"[]", "{}", "[" + row + "," + row + "]", "[" + prefix + "0}]", "[" + prefix + "1.1}]", "[" + prefix + "2147483648}]",
		"[" + prefix + "1,\"content\":\"private\"}]", "[" + prefix + "1,\"version\":2}]", "[{\"documentGuid\":\"42\",\"version\":1}]"} {
		req, err := runRegisteredDomainCommand(t, "manual", "read", "--asset", manualAsset, "--idempotency-key", manualKey, "--sources-file", manualRefs(t, raw))
		if err == nil || len(req) > 0 {
			t.Fatal("invalid selection reached transport")
		}
	}
	for _, args := range [][]string{{"read", "--asset", manualAsset}, {"sources", "--asset", emptyUUIDValue}, {"pages", manualKey, "--page", "0"}, {"pages", manualKey, "--page-size", "101"}, {"review", "42"}, {"review", manualKey, "extra"}} {
		req, err := runRegisteredDomainCommand(t, "manual", args...)
		if err == nil || len(req) > 0 {
			t.Fatalf("invalid arguments reached transport: %v", args)
		}
	}
}

func TestManualProposalsAndRevision(t *testing.T) {
	req, err := runRegisteredDomainCommand(t, "manual", "proposals", manualAsset, "--kind", "maintenance", "--page", "2", "--page-size", "12")
	if err != nil || len(req) != 1 || req[0].path != "/api/v1/manuals/"+manualAsset+"/proposals" || !reflect.DeepEqual(req[0].query, map[string][]string{"kind": {"maintenance"}, "page": {"2"}, "pageSize": {"12"}}) {
		t.Fatalf("unexpected proposal list: %v %+v", err, req)
	}
	file := manualRefs(t, "{\"minutes\":45}")
	req, err = runRegisteredDomainCommand(t, "manual", "revise", manualAsset, "--action", "correct", "--proposal-guid", manualDocument,
		"--revision", "3", "--idempotency-key", manualKey, "--correction-file", file)
	want := map[string]any{"action": "correct", "proposalGuids": []any{manualDocument}, "revision": float64(3), "idempotencyKey": manualKey, "correction": map[string]any{"minutes": float64(45)}}
	if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/v1/manuals/"+manualAsset+"/revise" || !reflect.DeepEqual(req[0].body, want) {
		t.Fatalf("unexpected private revision: %v %+v", err, req)
	}
	req, err = runRegisteredDomainCommand(t, "manual", "revise", manualAsset, "--action", "withdraw", "--revision", "4", "--idempotency-key", manualKey)
	if err != nil || len(req) != 1 || !reflect.DeepEqual(req[0].body["proposalGuids"], []any{}) {
		t.Fatalf("invalid withdrawal: %v %+v", err, req)
	}
}

func TestManualRevisionRefusesApprovalOrInvalidCorrection(t *testing.T) {
	base := []string{"revise", manualAsset, "--idempotency-key", manualKey, "--revision", "2", "--action"}
	for _, tail := range [][]string{
		{"approve", "--proposal-guid", manualDocument},
		{"submit"},
		{"submit", "--proposal-guid", manualDocument + "," + manualDocument},
		{"defer", "--proposal-guid", "42"},
		{"withdraw", "--proposal-guid", manualDocument},
		{"correct", "--proposal-guid", manualDocument},
		{"correct", "--proposal-guid", manualDocument, "--correction-file", manualRefs(t, "{\"approved\":true}")},
		{"exclude", "--proposal-guid", manualDocument, "--correction-file", manualRefs(t, "{\"name\":\"private\"}")},
	} {
		req, err := runRegisteredDomainCommand(t, "manual", append(base, tail...)...)
		if err == nil || len(req) > 0 {
			t.Fatalf("invalid manual revision sent for %s", tail[0])
		}
	}
}

func TestManualDiffUsesReviewAndScopedDocument(t *testing.T) {
	req, err := runRegisteredDomainCommand(t, "manual", "diff", manualKey, "--document", manualDocument, "--page", "2", "--page-size", "5")
	if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/v1/manuals/"+manualKey+"/diff" ||
		!reflect.DeepEqual(req[0].query["documentGuid"], []string{manualDocument}) ||
		!reflect.DeepEqual(req[0].query["page"], []string{"2"}) || !reflect.DeepEqual(req[0].query["pageSize"], []string{"5"}) {
		t.Fatalf("unexpected version comparison %+v, %v", req, err)
	}
}

func TestManualDiffRejectsMissingSourceOrBroadPage(t *testing.T) {
	for _, args := range [][]string{nil, {"--document", "42"}, {"--document", manualDocument, "--page-size", "21"},
		{"--document", manualDocument, "--page", "0"}, {"--document", manualDocument, "--page", "20001"}} {
		req, err := runRegisteredDomainCommand(t, "manual", append([]string{"diff", manualKey}, args...)...)
		if err == nil || len(req) != 0 {
			t.Fatal("invalid comparison left the client")
		}
	}
}

func TestManualListVersionNeedsBothChecks(t *testing.T) {
	line := map[string]any{"choice": "link", "versionOfListGuid": manualDocument, "existingGuid": manualKey,
		"source": map[string]any{"version": json.Number("2")}, "checkedNumbers": true}
	if validateManualChoice(line) == nil {
		t.Fatal("missing safety review was accepted")
	}
	line["checkedSafety"] = true
	if err := validateManualChoice(line); err != nil {
		t.Fatal(err)
	}
}

func manualApprovedLine() string {
	return "{\"proposalGuid\":\"" + manualDocument + "\",\"choice\":\"create\",\"checkedOriginal\":true,\"checkedModel\":true,\"stopRequired\":false," +
		"\"source\":{\"documentGuid\":\"" + manualAsset + "\",\"version\":1,\"page\":2,\"line\":3,\"endLine\":4}}"
}

func TestManualApprovalAndUndoRequireHumanRestAndConfirm(t *testing.T) {
	lines := manualRefs(t, "["+manualApprovedLine()+"]")
	approvals := []string{"approve", manualAsset, "--asset-model", "LP-02", "--idempotency-key", manualKey, "--revision", "4", "--lines-file", lines}
	undo := []string{"undo", manualAsset, "--idempotency-key", manualKey, "--revision", "5", "--receipt-guid", manualDocument}
	for _, args := range [][]string{approvals, undo} {
		for _, option := range [][]string{nil, {"--confirm=false"}} {
			req, err := runRegisteredDomainCommand(t, "manual", append(append([]string{}, args...), option...)...)
			if err == nil || len(req) != 0 {
				t.Fatal("human-only action sent without confirmation")
			}
		}
		req, err := runRegisteredDomainCommand(t, "manual", append(args, "--confirm")...)
		if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/v1/manuals/"+manualAsset+"/"+args[0] || len(req[0].query) > 0 {
			t.Fatal("manual REST decision did not reach the expected endpoint", err)
		}
		body := req[0].body
		if body["confirmed"] != true || body["idempotencyKey"] != manualKey || body["reviewGuid"] != nil {
			t.Fatal("missing confirmation or route leaked into body")
		}
		if args[0] == "approve" && (body["assetModel"] != "LP-02" || body["revision"] != float64(4) || len(body["lines"].([]any)) != 1) {
			t.Fatal("approval must preserve the reviewed selection")
		}
		if args[0] == "undo" && (body["receiptGuid"] != manualDocument || body["revision"] != float64(5)) {
			t.Fatal("undo must identify one revision and receipt")
		}
	}
	for _, action := range findDomain("manual").Actions {
		if action.Name != "approve" && action.Name != "undo" {
			continue
		}
		if action.MCPOnly {
			t.Fatal("MCP must not issue human decisions")
		}
		logged, _ := redactSensitiveActionValues(action, map[string]any{"assetModel": "LP-02", "idempotencyKey": manualKey, "lines": "private", "manufacturers": "private", "knowledgeHistory": "private", "receiptGuid": manualAsset}, nil)
		for _, name := range action.SensitiveBodyFields {
			if logged[name] != "[REDACTED]" {
				t.Fatal("diagnostics disclosed decision data")
			}
		}
	}
}

func TestManualApprovalRejectsInvalidSourcesAndMachineFields(t *testing.T) {
	row := manualApprovedLine()
	args := []string{"approve", manualKey, "--asset-model", "LP-02", "--revision", "1", "--confirm", "--idempotency-key", manualDocument, "--lines-file"}
	for _, raw := range []string{
		"[]", "{}", "[" + row + "," + row + "]",
		"[" + strings.Replace(row, "\"line\":3", "\"line\":9", 1) + "]",
		"[" + strings.Replace(row, "\"checkedModel\":true", "\"checkedModel\":false", 1) + "]",
		"[" + strings.Replace(row, "\"stopRequired\":false", "\"price\":1", 1) + "]",
		"[" + strings.Replace(row, "\"create\"", "\"link\"", 1) + "]",
		"[" + strings.Replace(row, "\"create\"", "\"draft\"", 1) + "]",
		"[" + strings.Replace(row, "\"create\"", "\"approve\"", 1) + "]",
	} {
		req, err := runRegisteredDomainCommand(t, "manual", append(args, manualRefs(t, raw))...)
		if err == nil || len(req) != 0 {
			t.Fatal("unreviewed decision reached transport")
		}
	}
}

func TestManualMakerChoiceIsOncePerName(t *testing.T) {
	args := []string{"approve", manualKey, "--asset-model", "LP-02", "--revision", "5", "--confirm", "--idempotency-key", manualDocument,
		"--lines-file", manualRefs(t, "["+manualApprovedLine()+"]"), "--manufacturers-file"}
	for _, raw := range []string{"{}", "[{\"name\":\"GE\"}]", "[{\"name\":\"GE\",\"create\":true,\"existingGuid\":\"" + manualAsset + "\"}]",
		"[{\"name\":\"GE\",\"create\":true},{\"name\":\"ge\",\"create\":true}]"} {
		req, err := runRegisteredDomainCommand(t, "manual", append(args, manualRefs(t, raw))...)
		if err == nil || len(req) != 0 {
			t.Fatal("ambiguous manufacturer reached transport")
		}
	}
	req, err := runRegisteredDomainCommand(t, "manual", append(args, manualRefs(t, "[{\"name\":\"GE\",\"create\":true}]"))...)
	if err != nil || len(req) != 1 || len(req[0].body["manufacturers"].([]any)) != 1 {
		t.Fatal("lost explicit maker selection", err)
	}
}

func TestManualEstimatePreservesSelectionsAndNeverAcceptsPayment(t *testing.T) {
	refs := manualRefs(t, "[{\"documentGuid\":\""+manualDocument+"\",\"version\":3}]")
	base := []string{"estimate", "--asset", manualAsset, "--idempotency-key", manualKey, "--sources-file", refs}
	for _, operations := range [][]string{{}, {"--operation", "scan", "--operation", "text"}, {"--operation", "knowledge,translate", "--translate-to", "is"}} {
		req, err := runRegisteredDomainCommand(t, "manual", append(base, operations...)...)
		if err != nil {
			t.Fatal(err)
		}
		if len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/v1/manuals/asset/"+manualAsset+"/estimate" || len(req[0].query) != 0 {
			t.Fatal("estimate must target a single selected asset")
		}
		body := req[0].body
		selected, ok := body["operations"].([]any)
		if !ok || len(operations) == 0 && len(selected) != 0 || len(operations) != 0 && len(selected) != 2 || body["confirmed"] != nil || body["maximumCredits"] != nil || body["idempotencyKey"] != manualKey {
			t.Fatal("invalid operation selection or payment authorization")
		}
		if body["translateTo"] != nil && (body["translateTo"] != "is" || selected[1] != "translate") {
			t.Fatal("wrong language")
		}
	}
	req, err := runRegisteredDomainCommand(t, "manual", "estimate-receipt", manualKey)
	if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/v1/manuals/estimates/"+manualKey || len(req[0].query) != 0 {
		t.Fatal("receipt must use a private public GUID only")
	}
}

func TestManualEstimateRejectsUnexpectedWorkBeforeNetwork(t *testing.T) {
	refs := manualRefs(t, "[{\"documentGuid\":\""+manualDocument+"\",\"version\":3}]")
	base := []string{"estimate", "--asset", manualAsset, "--idempotency-key", manualKey, "--sources-file", refs}
	for _, flags := range [][]string{
		{"--confirm"}, {"--maximum-credits", "1"}, {"--operation", "translate", "--translate-to", "is"},
		{"--translate-to", "en"}, {"--operation", "knowledge,translate", "--translate-to", "xx"},
		{"--operation", "scan,scan"}, {"--operation", "other"}, {"--sources-file", manualRefs(t, "[]")},
	} {
		if req, err := runRegisteredDomainCommand(t, "manual", append(base, flags...)...); err == nil || len(req) != 0 {
			t.Fatal("invalid manual estimate reached network")
		}
	}
}

func TestManualSourceBindsBothGuidsAndReference(t *testing.T) {
	req, err := runRegisteredDomainCommand(t, "manual", "source", manualKey, manualDocument, "--reference", "2")
	if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != "/api/v1/manuals/"+manualKey+"/proposals/"+manualDocument+"/source" ||
		!reflect.DeepEqual(req[0].query["reference"], []string{"2"}) {
		t.Fatal("missing review, proposal, or reference")
	}
	for _, args := range [][]string{{"source", manualKey, "11"}, {"source", manualKey, manualDocument, "--reference=-1"}} {
		if req, err := runRegisteredDomainCommand(t, "manual", args...); err == nil || len(req) > 0 {
			t.Fatal("bad manual reference sent")
		}
	}
}

func emptyManualProductRow() string {
	return strings.Replace(manualApprovedLine(), `"stopRequired":false`,
		`"checkedIdentity":true,"emptyStock":{"stockGuid":"`+manualAsset+`","initialQuantity":0,"confirmed":true}`, 1)
}

func TestManualHelpSeparatesOptionalPreviewSteps(t *testing.T) {
	domain := findDomain("manual")
	selection := findAction(domain, "selection")
	approve := findAction(domain, "approve")
	receipt := findAction(domain, "receipt")
	if selection == nil || approve == nil || receipt == nil {
		t.Fatal("missing manual selection, approval or receipt")
	}
	flags := flagsToMap(approve.Flags)
	if !strings.Contains(selection.Description, "ManualEmptyStock Preview") ||
		!strings.Contains(flags["lines-file"].Description, "emptyStockMaturity=Preview") ||
		!strings.Contains(flags["history-file"].Description, "Preview") ||
		!strings.Contains(receipt.Description, "knowledgeHistoryMaturity") ||
		!strings.Contains(receipt.Description, "emptyStock.maturity") {
		t.Fatal("manual help must distinguish optional Preview steps from direct import")
	}
}

func TestManualOptionalStockAndPrivateLinks(t *testing.T) {
	draft := strings.Replace(manualApprovedLine(), manualDocument, manualKey, 1)
	draft = strings.Replace(draft, `"create"`, `"draft"`, 1)
	draft = strings.Replace(draft, `"stopRequired":false`, `"knowledgeSpaceGuid":"`+manualAsset+`"`, 1)
	file := manualRefs(t, "["+emptyManualProductRow()+","+draft+"]")
	req, err := runRegisteredDomainCommand(t, "manual", "approve", manualAsset, "--asset-model", "LP-02",
		"--revision", "4", "--idempotency-key", manualKey, "--confirm", "--lines-file", file, "--link-selected-products")
	if err != nil || len(req) != 1 || req[0].body["linkSelectedProducts"] != true {
		t.Fatal("missing link selection", err)
	}
	stock := req[0].body["lines"].([]any)[0].(map[string]any)["emptyStock"].(map[string]any)
	if stock["stockGuid"] != manualAsset || stock["initialQuantity"] != float64(0) || stock["confirmed"] != true {
		t.Fatal("zero quantity or location changed")
	}
}

func TestManualRejectsUnapprovedStock(t *testing.T) {
	for _, change := range [][2]string{
		{`"initialQuantity":0`, `"initialQuantity":2`}, {`"initialQuantity":0,`, ""},
		{`"checkedIdentity":true`, `"checkedIdentity":false`}, {`"confirmed":true`, `"confirmed":false`},
		{`"stockGuid":"` + manualAsset + `"`, `"stockGuid":42`}, {`"confirmed":true`, `"confirmed":true,"stockId":4`},
	} {
		file := manualRefs(t, "["+strings.Replace(emptyManualProductRow(), change[0], change[1], 1)+"]")
		req, err := runRegisteredDomainCommand(t, "manual", "approve", manualAsset, "--asset-model", "LP-02",
			"--revision", "4", "--idempotency-key", manualKey, "--confirm", "--lines-file", file)
		if err == nil || len(req) != 0 {
			t.Fatal("unreviewed stock body sent")
		}
	}
}

func TestManualLinkRequiresDraftAndProduct(t *testing.T) {
	file := manualRefs(t, "["+emptyManualProductRow()+"]")
	req, err := runRegisteredDomainCommand(t, "manual", "approve", manualAsset, "--asset-model", "LP-02",
		"--revision", "4", "--idempotency-key", manualKey, "--confirm", "--lines-file", file, "--link-selected-products")
	if err == nil || len(req) != 0 {
		t.Fatal("attempted product links without an article")
	}
}

func TestAiCreditReadsNeverSelectAnotherTenantOrStartPaidWork(t *testing.T) {
	for name, want := range map[string]string{
		"balance": "/api/billing/ai-quota-status",
		"prices":  "/api/billing/ai-operation-prices",
	} {
		req, err := runRegisteredDomainCommand(t, "ai", name)
		if err != nil || len(req) != 1 || req[0].method != "GET" || req[0].path != want || len(req[0].query) != 0 {
			t.Fatalf("%s: unexpected request %+v (%v)", name, req, err)
		}
		for _, flag := range []string{manualAsset, "--accept", "--confirm"} {
			req, err := runRegisteredDomainCommand(t, "ai", name, flag)
			if err == nil || len(req) != 0 {
				t.Fatalf("%s accepted %s", name, flag)
			}
		}
	}
}

func TestAiEstimateIsOnlyAnAliasForFreeManualEstimate(t *testing.T) {
	refs := manualRefs(t, "[{\"documentGuid\":\""+manualDocument+"\",\"version\":3}]")
	args := []string{"estimate", "--asset", manualAsset, "--idempotency-key", manualKey, "--sources-file", refs, "--operation", "text"}
	req, err := runRegisteredDomainCommand(t, "ai", args...)
	if err != nil || len(req) != 1 || req[0].method != "POST" || req[0].path != "/api/v1/manuals/asset/"+manualAsset+"/estimate" {
		t.Fatalf("unexpected request %+v (%v)", req, err)
	}
	for _, invalid := range [][]string{{"--confirm"}, {"--operation", "text"}, {"--operation", "other"}} {
		req, err := runRegisteredDomainCommand(t, "ai", append(args, invalid...)...)
		if err == nil || len(req) != 0 {
			t.Fatalf("unsupported or paid action %v", invalid)
		}
	}
}

func TestSiblingPreviewRequiresOneVersionAndDoesNotApprove(t *testing.T) {
	const item = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	row := "{\"documentGuid\":\"" + manualDocument + "\",\"version\":3}"
	refs := manualRefs(t, "["+row+"]")
	args := []string{"read", "--asset", manualAsset, "--idempotency-key", manualKey, "--reuse-item", item, "--sources-file", refs}
	req, err := runRegisteredDomainCommand(t, "manual", args...)
	want := map[string]any{"reuseItemGuid": item, "idempotencyKey": manualKey,
		"sources": []any{map[string]any{"documentGuid": manualDocument, "version": float64(3)}}}
	if err != nil || len(req) != 1 || req[0].path != "/api/v1/manuals/asset/"+manualAsset+"/read" || !reflect.DeepEqual(req[0].body, want) {
		t.Fatalf("unexpected comparison request %+v (%v)", req, err)
	}
	args[len(args)-1] = manualRefs(t, "["+row+","+strings.ReplaceAll(row, manualDocument, manualKey)+"]")
	if req, err = runRegisteredDomainCommand(t, "manual", args...); err == nil || len(req) != 0 {
		t.Fatal("accepted comparison without a unique source")
	}
}

func TestPrivateOperationalHistoryNeedsExplicitDraftAndVersion(t *testing.T) {
	draft := strings.Replace(manualApprovedLine(), manualDocument, manualKey, 1)
	draft = strings.Replace(draft, `"create"`, `"draft"`, 1)
	draft = strings.Replace(draft, `"stopRequired":false`, `"knowledgeSpaceGuid":"`+manualAsset+`"`, 1)
	approve := func(line, history string) error {
		_, err := runRegisteredDomainCommand(t, "manual", "approve", manualAsset, "--asset-model", "LP-02",
			"--revision", "4", "--idempotency-key", manualKey, "--confirm", "--lines-file", manualRefs(t, "["+line+"]"),
			"--history-file", manualRefs(t, history))
		return err
	}
	row := `{"kind":"failure","referenceGuid":"` + manualAsset + `","version":"` + strings.Repeat("a", 64) + `","confirmed":true}`
	choice := "[" + row + "]"
	if err := approve(draft, choice); err != nil {
		t.Fatal(err)
	}
	if approve(manualApprovedLine(), choice) == nil {
		t.Fatal("history on a service line")
	}
	for _, invalid := range []string{"[]", "[" + row + "," + row + "]", strings.Replace(choice, "true", "false", 1),
		strings.Replace(choice, "failure", "user", 1), strings.Replace(choice, strings.Repeat("a", 64), "4", 1)} {
		if approve(draft, invalid) == nil {
			t.Fatal("accepted an invalid history choice")
		}
	}
}

func TestWalkedManualLockoutPoints(t *testing.T) {
	row := strings.Replace(manualApprovedLine(), `"stopRequired":false`,
		`"stopRequired":true,"checkedSafety":true,"walkedLockoutLines":[4,3]`, 1)
	args := []string{"approve", manualKey, "--asset-model", "LP-02", "--revision", "1", "--confirm", "--idempotency-key", manualDocument, "--lines-file"}
	for _, points := range []string{"[3]", "[4,3]"} {
		line := strings.Replace(row, "[4,3]", points, 1)
		requests, err := runRegisteredDomainCommand(t, "manual", append(args, manualRefs(t, "["+line+"]"))...)
		if err != nil || len(requests) != 1 || requests[0].path != "/api/v1/manuals/"+manualKey+"/approve" {
			t.Fatal("reviewed lockout points did not reach approval", err)
		}
		actual := requests[0].body["lines"].([]any)[0].(map[string]any)
		data, err := json.Marshal(actual["walkedLockoutLines"])
		if err != nil || string(data) != points {
			t.Fatal("changed the operator's reviewed points")
		}
	}
	for _, pair := range [][2]string{
		{"[4,3]", "null"}, {"[4,3]", "[]"}, {"[4,3]", "[4,4]"}, {"[4,3]", "[2]"},
		{"[4,3]", "[5]"}, {"[4,3]", "[3.1]"}, {"[4,3]", `["3"]`}, {"[4,3]", "[true]"},
		{`"checkedSafety":true`, `"checkedSafety":false`}, {`"checkedSafety":true,`, ""},
		{`"stopRequired":true`, `"stopRequired":false`}, {`"checkedOriginal":true`, `"checkedOriginal":false`},
		{`"checkedModel":true`, `"checkedModel":false`}, {`"create"`, `"link","existingGuid":"` + manualAsset + `"`},
		{`"walkedLockoutLines"`, `"siteCheckInferred"`},
	} {
		bad := strings.Replace(row, pair[0], pair[1], 1)
		requests, err := runRegisteredDomainCommand(t, "manual", append(args, manualRefs(t, "["+bad+"]"))...)
		if err == nil || len(requests) != 0 {
			t.Fatalf("accepted invalid site review %q", pair)
		}
	}
}

func TestManualSiteWalkBound(t *testing.T) {
	line := map[string]any{"choice": "create", "checkedSafety": true, "checkedModel": true,
		"checkedOriginal": true, "stopRequired": true, "source": map[string]any{"line": json.Number("1"), "endLine": json.Number("5000")}}
	points := make([]any, 81)
	for index := range points {
		points[index] = json.Number(strconv.Itoa(index + 1))
	}
	if validateWalkedLockoutLines(line, points[:80]) != nil || validateWalkedLockoutLines(line, points) == nil {
		t.Fatal("expected no more than 80 manually walked points")
	}
}
