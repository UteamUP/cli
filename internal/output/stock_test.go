package output

import (
	"encoding/json"
	"strings"
	"testing"
)

func stockOutput(t *testing.T, print func(Format, json.RawMessage) error, format Format, body string) string {
	t.Helper()
	return captureStdout(t, func() {
		if err := print(format, json.RawMessage(body)); err != nil {
			t.Fatal(err)
		}
	})
}

func requireText(t *testing.T, out string, wanted ...string) {
	t.Helper()
	for _, text := range wanted {
		if !strings.Contains(out, text) {
			t.Errorf("missing %q in:\n%s", text, out)
		}
	}
}

const stockDemandLines = `"months":6,"asOfUtc":"2026-12-31T00:00:00Z","needsReview":2,"orderLines":1,
 "totals":[{"currency":"ISK","amount":12500.505},{"currency":"EUR","amount":10}],
 "lines":[{"stockItemGuid":"11111111-1111-4111-8111-111111111111","location":"Main store","name":"Oil\tfilter\u001b[31m",
  "stockUnit":"pcs","free":0.125,"expected":1,"shortage":4,"needByUtc":"2027-03-01T00:00:00Z","orderByUtc":"2027-02-01T00:00:00Z",
  "causes":[{"kind":"MaintenancePlan","name":"Yearly service of the main feed pump, including all filters and gaskets",
   "needByUtc":"2027-03-01T00:00:00Z","quantity":5}],
  "purchase":{"vendor":"Parts Ltd","quantity":2,"unit":"box","amount":12500.505,"currency":"ISK"},"transfer":null},
  {"stockItemGuid":"22222222-2222-4222-8222-222222222222","location":"Van","name":"Belt","stockUnit":"m","shortage":1.5,
  "causes":[],"purchase":null,"transfer":{"from":"Main store","quantity":1.5}},
  {"stockItemGuid":"33333333-3333-4333-8333-333333333333","location":"Van","name":"Seal","stockUnit":"pcs","shortage":1,"causes":[]}]`

func TestStockDemandTableKeepsReviewCausesAndExactQuantities(t *testing.T) {
	review := strings.Repeat("a1", 32)
	out := stockOutput(t, PrintStockDemand, FormatTable, `{`+stockDemandLines+`,"review":"`+review+`","canDraft":true}`)
	requireText(t, out, "Preview", review, "--months 6", "0.125", "12500.505 ISK", "10 EUR", "2027-02-01",
		"buy 2 box from Parts Ltd", "transfer 1.5 m from Main store", "no preferred supplier price or transfer",
		"including all filters and gaskets", "Missing evidence: 2", "Approval and sending are separate")
	if strings.Contains(out, "\x1b") {
		t.Fatal("part name reached the terminal unescaped")
	}
}

func TestStockDemandTableHidesReviewWithoutDraftAccess(t *testing.T) {
	review := strings.Repeat("a1", 32)
	out := stockOutput(t, PrintStockDemand, FormatTable, `{`+stockDemandLines+`,"review":"`+review+`","canDraft":false}`)
	requireText(t, out, "Drafts cannot be created")
	if strings.Contains(out, review) || strings.Contains(out, "demand-drafts") {
		t.Fatal("offered drafts that the server does not allow")
	}
}

func TestStockAnswersTableShowsCursorOnEmptyPage(t *testing.T) {
	const cursor = "22222222-2222-4222-8222-222222222222"
	out := stockOutput(t, PrintStockAnswers, FormatTable, `{"items":[],"before":"`+cursor+`","suggestions":null}`)
	requireText(t, out, "no current replies on this page", "--before "+cursor)
	last := stockOutput(t, PrintStockAnswers, FormatTable, `{"items":[],"before":null}`)
	if strings.Contains(last, "--before") {
		t.Fatal("last page offered another page")
	}
}

func TestStockAnswersTableSeparatesRepliesFromEmailSuggestions(t *testing.T) {
	out := stockOutput(t, PrintStockAnswers, FormatTable, `{"items":[{"orderGuid":"11111111-1111-4111-8111-111111111111",
	 "orderNumber":"PO-7","expected":"2027-01-10","checkDelivery":true,"answer":{"revision":"33333333-3333-4333-8333-333333333333",
	 "decision":"later","date":"2027-01-20","receivedAt":"2026-12-30T10:00:00Z"}}],"before":null,
	 "suggestions":[{"number":3,"description":"Oil filter","field":"date","value":"2027-01-25",
	 "sentence":"We can deliver the last three filters on the 25th of January at the earliest.","receivedAt":"2026-12-30T11:00:00Z"}]}`)
	requireText(t, out, "PO-7", "later", "2027-01-20", "2027-01-10", "yes", "11111111-1111-4111-8111-111111111111",
		"A buyer must review them", "the 25th of January at the earliest.")
}

func TestStockDraftsTableListsEveryDraft(t *testing.T) {
	out := stockOutput(t, PrintStockDrafts, FormatTable, `{"maturity":"Preview","drafts":[
	 {"guid":"11111111-1111-4111-8111-111111111111","number":"PO-8","currency":"ISK","amount":100},
	 {"guid":"22222222-2222-4222-8222-222222222222","number":"PO-9","currency":"EUR","amount":2.125}]}`)
	requireText(t, out, "PO-8", "PO-9", "2.125", "22222222-2222-4222-8222-222222222222", "Nothing has been approved or sent")
}

func TestStockPrintersLeaveOtherFormatsAndShapesUnchanged(t *testing.T) {
	const body = `{"items":[],"before":"22222222-2222-4222-8222-222222222222","review":"abc"}`
	for _, print := range []func(Format, json.RawMessage) error{PrintStockDemand, PrintStockAnswers, PrintStockDrafts} {
		for _, format := range []Format{FormatJSON, FormatYAML} {
			if got, want := stockOutput(t, print, format, body), stockOutput(t, Print, format, body); got != want {
				t.Fatalf("%s changed: %s", format, got)
			}
		}
		if out := stockOutput(t, print, FormatTable, `null`); !strings.Contains(out, "(no data)") {
			t.Fatal("unexpected empty response", out)
		}
	}
}
