package registry

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	clierrors "github.com/uteamup/cli/internal/errors"
)

func TestITProblemHistoryShowsWhatWorkedAndHowLongItHeld(t *testing.T) {
	data := `{"problemGuid":"` + codingTestGUID + `","cause":"Spooler\u001b[2J stopped","where":"PRINT-01","timesLast30Days":3,
		"askAbout":"` + stakeholderNoticeTestItemGUID + `","lastWorked":{"whatWasDone":"Restarted the spooler","by":"Anna","atUtc":"2026-12-01T10:00:00Z","heldMinutes":3000},
		"rootCause":{"recommended":true,"canOpen":true},"hasMore":true,"occurrences":[
		{"problemGuid":"` + codingTestGUID + `","startedAtUtc":"2026-12-30T10:00:00Z","outcome":"open","differentCause":false},
		{"problemGuid":"` + codingTestGUID + `","startedAtUtc":"2026-12-20T10:00:00Z","outcome":"returned","heldMinutes":90,"answer":{"kind":"recoveredByItself"},"note":"looked fine"},
		{"problemGuid":"` + codingTestGUID + `","startedAtUtc":"2026-12-01T09:00:00Z","outcome":"held","heldMinutes":3000,"differentCause":true,"answer":{"kind":"fixed","whatWasDone":"Changed the disk"}}]}`
	var out strings.Builder
	if err := renderITProblemHistory(&out, json.RawMessage(data)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"What worked last time: Restarted the spooler (2026-12-01 10:00 UTC, by Anna). It held for 2 d 2 h.", "Still open",
		"Came back within a day", "1 h 30 min", "Recovered by itself", "looked fine", "Changed the disk (different cause)", "Older times exist",
		"Nobody has said", "root cause analysis", "it repair from-problem " + codingTestGUID} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "\x1b") {
		t.Error("terminal control characters were printed")
	}
}

func TestITProblemHistorySaysWhenNoFixIsKnown(t *testing.T) {
	var out strings.Builder
	if err := renderITProblemHistory(&out, json.RawMessage(`{"problemGuid":"`+codingTestGUID+`","cause":"Down","occurrences":[]}`)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "No fix is known") || strings.Contains(out.String(), "from-problem") {
		t.Errorf("output: %s", out.String())
	}
	for _, data := range []string{`{}`, `{"problemGuid":"` + codingTestGUID + `"}`, `[]`} {
		if err := renderITProblemHistory(&out, json.RawMessage(data)); err == nil {
			t.Errorf("%s was accepted", data)
		}
	}
}

func TestITProblemHistoryExplainsRefusals(t *testing.T) {
	for status, want := range map[int]string{http.StatusForbidden: "switched off", http.StatusNotFound: "not found"} {
		if err := explainITProblemHistoryError(clierrors.NewAPIError(status, "", "")); !strings.Contains(err.Error(), want) {
			t.Errorf("%d: %v", status, err)
		}
	}
}
