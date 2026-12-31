package output

import (
	"encoding/json"
	"strings"
	"testing"
)

func printed(t *testing.T, data string) string {
	t.Helper()
	return captureStdout(t, func() {
		if err := Print(FormatTable, json.RawMessage(data)); err != nil {
			t.Error(err)
		}
	})
}

func TestInvoiceDetailKeepsNotesApartFromDifferences(t *testing.T) {
	got := printed(t, `{"invoice":{"guid":"g","invoiceNumber":"R-1"},"comparison":{"billedHours":8,"recordedHours":null,
		"hoursInvoicedEarlier":0,"agreedAmount":null,"amountInvoicedEarlier":0,"visits":[],"differences":[],
		"notes":["NoArrivalRecord","NoAgreedAmount"]},
		"decisions":[{"decision":"Disputed","reason":"Wrong site\u001b[31m","decidedByName":"Anna","decidedAtUtc":"2026-12-30T10:00:00Z","selfApproved":false}]}`)
	for _, want := range []string{"R-1", "Neither hours nor amount could be compared.", "Could not be compared:",
		"no arrival is recorded", "Disputed", "Wrong site"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	lower := strings.ToLower(got)
	for _, bad := range []string{"\x1b", "differences to look at", "error", "warning", "suspic"} {
		if strings.Contains(lower, bad) {
			t.Errorf("unexpected %q in:\n%s", bad, got)
		}
	}
}

func TestInvoiceComparisonShowsNumbersAndUnknownCodes(t *testing.T) {
	var out strings.Builder
	err := WriteInvoiceComparison(&out, map[string]any{
		"visits": []any{map[string]any{"arrivedAtUtc": "2026-12-30T08:00:00Z", "departedAtUtc": nil}},
		"differences": []any{
			map[string]any{"code": "HoursAboveRecord", "invoiced": json.Number("8.5"), "expected": json.Number("6"), "difference": json.Number("2.5")},
			map[string]any{"code": "NewCode"},
		},
		"notes": []any{"NoAgreedAmount"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"8.5 invoiced, 6 expected, difference 2.5", "NewCode", "to not recorded", "no agreed amount"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestCancelByTableShowsVisitsWithoutCallingThemMissing(t *testing.T) {
	got := printed(t, `{"items":[
		{"contractGuid":"c-1","title":"Lifts","contractNumber":"S-7","vendorName":"Lyftur","state":"Upcoming","cancelBy":"2027-01-31","daysLeft":31,"nextCancelBy":null,
		 "visits":{"agreedPerYear":4,"expectedByNow":3,"recorded":2,"completedWithoutArrivalRecord":1}},
		{"contractGuid":"c-2","title":"Cleaning","state":"NoNoticePeriod","cancelBy":null,"daysLeft":null,"visits":null}],
		"totalCount":2,"page":1,"pageSize":50}`)
	for _, want := range []string{"Lifts (S-7)", "2027-01-31", "31", "2 recorded, 3 expected by now, 4 agreed a year; 1 finished without an arrival record",
		"No notice period recorded", "Showing 2 of 2"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(strings.ToLower(got), "missing") {
		t.Errorf("visits must not be called missing:\n%s", got)
	}
}
