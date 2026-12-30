package registry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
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
		{[]string{"review", manualKey}, manualKey},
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

func TestManualNoDecisionOrPaymentRoutes(t *testing.T) {
	for _, domain := range []string{"manual", "ai"} {
		for _, action := range findDomain(domain).Actions {
			if !action.DisableResponseExport || !action.RejectExtraArgs || action.MCPOnly {
				t.Fatalf("unsafe defaults on %s %s", domain, action.Name)
			}
			if action.HTTPMethod != "GET" {
				if action.HTTPMethod != "POST" || !action.JSONBody {
					t.Fatalf("unexpected method for %s", action.Name)
				}
				switch action.RESTPath {
				case "asset/{assetGuid}/read", "asset/{assetGuid}/estimate", "{reviewGuid}/revise":
				default:
					t.Fatalf("unexpected mutation %s", action.RESTPath)
				}
			}
			for _, flag := range action.Flags {
				switch flag.Name {
				case "confirm", "maximum-credits", "price-revision", "checked-model", "checked-numbers", "tenant", "user":
					t.Fatalf("unexpected flag %s on %s", flag.Name, action.Name)
				}
			}
		}
	}
}

func TestManualCorrectionBoundaries(t *testing.T) {
	args := map[string]any{"action": "correct", "proposalGuids": []string{manualDocument}, "revision": 1}
	for _, raw := range []string{
		`{"calendarIntervalDays":36501}`, `{"minutes":10081}`, `{"meterInterval":100000001}`,
		`{"meterUnit":"hours"}`, `{"meterInterval":1,"meterUnit":"km"}`, `{"listKind":"other"}`,
		`{"checkedModel":true}`, `{"checkNumber":false}`, `{"checkLimits":false}`, `{"warnings":[]}`,
		`{"measurement":{"lower":1}}`, `{"flags":[]}`, `{"confirmed":true}`, `{"maximumCredits":1}`,
	} {
		var edit map[string]any
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&edit); err != nil {
			t.Fatal(err)
		}
		args["correction"] = edit
		if err := validateManualRevision(args); err == nil {
			t.Fatalf("accepted correction %s", raw)
		}
	}
	args["correction"] = map[string]any{"calendarIntervalDays": json.Number("36500"), "minutes": json.Number("10080"), "meterInterval": json.Number("100000000"), "meterUnit": "hours", "listKind": "checklist"}
	if err := validateManualRevision(args); err != nil {
		t.Fatal(err)
	}
}

func TestManualSubmitForHumanReview(t *testing.T) {
	req, err := runRegisteredDomainCommand(t, "manual", "revise", manualAsset, "--revision", "6", "--idempotency-key", manualKey, "--action", "submit", "--proposal-guid", manualDocument)
	want := map[string]any{"revision": float64(6), "idempotencyKey": manualKey, "action": "submit", "proposalGuids": []any{manualDocument}}
	if err != nil || len(req) != 1 || req[0].path != "/api/v1/manuals/"+manualAsset+"/revise" || !reflect.DeepEqual(req[0].body, want) {
		t.Fatalf("unexpected submission %+v (%v)", req, err)
	}
}

func TestManualCombinedEstimate(t *testing.T) {
	refs := manualRefs(t, `[{"documentGuid":"`+manualDocument+`","version":3},{"documentGuid":"`+manualKey+`","version":7}]`)
	for _, domain := range []string{"manual", "ai"} {
		req, err := runRegisteredDomainCommand(t, domain, "estimate", "--asset", manualAsset, "--idempotency-key", manualKey, "--sources-file", refs, "--operation", "scan,text,maintenance,supply,knowledge,translate", "--translate-to", "is")
		want := map[string]any{"idempotencyKey": manualKey, "translateTo": "is", "operations": []any{"scan", "text", "maintenance", "supply", "knowledge", "translate"},
			"sources": []any{map[string]any{"documentGuid": manualDocument, "version": float64(3)}, map[string]any{"documentGuid": manualKey, "version": float64(7)}}}
		if err != nil || len(req) != 1 || req[0].path != "/api/v1/manuals/asset/"+manualAsset+"/estimate" || !reflect.DeepEqual(req[0].body, want) {
			t.Fatalf("unexpected combined estimate %+v (%v)", req, err)
		}
	}
}

func TestManualPrivateJSONResponses(t *testing.T) {
	for _, tc := range []struct {
		domain  string
		args    []string
		payload string
	}{
		{"manual", []string{"proposals", manualKey}, `{"revision":4,"items":[{"flags":["checkModel","checkNumber","checkLimits"],"maintenance":{"calendarIntervalDays":90,"meterInterval":500,"meterUnit":"hours","instructions":[{"line":3,"text":"Stop first","isStep":true,"isWarning":true},{"line":4,"text":"Measure","isStep":true,"isWarning":false,"measurement":{"unit":"mm","lower":0,"upper":2.5}}]}}]}`},
		{"manual", []string{"sources", "--asset", manualAsset}, `{"modelNumber":"LP-02","reusableMaintenance":[{"itemGuid":"` + manualKey + `","modelNumber":"LP-02","source":{"documentGuid":"` + manualDocument + `","version":3},"creditsCharged":0}]}`},
		{"manual", []string{"estimate-receipt", manualKey}, `{"receiptNumber":108,"sources":[{"pages":4,"newScans":1,"reusedPages":3}],"lines":[{"key":"scan","quantity":1,"maximumCredits":5,"usedCredits":3}],"balance":{"remaining":100,"availableForOneRequest":80},"maximumCredits":5,"reservedCredits":0,"usedCredits":3,"refundedCredits":2,"canReuse":true}`},
		{"ai", []string{"balance"}, `{"remaining":12,"totalLimit":20,"used":8,"walletBalance":5,"creditPreview":{"voiceRate":10,"usage":{"includedDaysLeft":12}}}`},
		{"ai", []string{"prices"}, `{"transcription.batch":10}`},
	} {
		req, out, err := runRegisteredDomainResponse(t, tc.domain, tc.payload, tc.args...)
		if err != nil || len(req) != 1 || req[0].method != "GET" {
			t.Fatalf("read %s: %v", tc.args[0], err)
		}
		var got, want any
		if json.Unmarshal([]byte(out), &got) != nil || json.Unmarshal([]byte(tc.payload), &want) != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("lost fields in %s output: %s", tc.args[0], out)
		}
	}
}
