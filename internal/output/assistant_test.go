package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestAssistantChangesetSaysWhatIsSavedAndWhatOnlyWaits(t *testing.T) {
	for _, test := range []struct{ kind, status, want, not string }{
		{"undo", "pending", "Undo requested, not done.", "ut changeset undo"},
		{"undo", "applied", "Undo saved.", "ut changeset undo"},
		{"undo", "rejected", "Nothing was put back.", "Undo saved"},
		{"proposal", "pending", "Proposed, not saved.", "ut changeset undo"},
		{"change", "applied", "ut changeset undo set-1 --reviewed-version 4 --confirm", "Undo requested"},
		{"change", "undone", "then undone", "ut changeset undo"},
		{"change", "paused", "Status: paused", "Saved"},
	} {
		var out bytes.Buffer
		writeAssistantChangeset(&out, AssistantChangeset{ChangesetGUID: "set-1", Kind: test.kind, Status: test.status, Version: 4, CanUndo: true})
		if !strings.Contains(out.String(), test.want) || strings.Contains(out.String(), test.not) {
			t.Errorf("%s %s: %s", test.kind, test.status, out.String())
		}
	}
}

func TestAssistantMandateShowsTheServerScope(t *testing.T) {
	var mandate AssistantMandate
	if err := json.Unmarshal([]byte(`{"areas":["stock"],"amountLimit":100.50,"currency":"ISK","spentAmount":60,"status":"pending","version":1,
		"decidedBy":null,"decidedAtUtc":null}`), &mandate); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	writeAssistantMandate(&out, mandate)
	for _, want := range []string{"Requested, not approved.", "up to 100.50 ISK in total, 60 used", "stock"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "Decided") {
		t.Errorf("shows a decision that was not made: %s", out.String())
	}
}

func TestAssistantWhyShowsValuesAsSafeText(t *testing.T) {
	var why AssistantWhy
	if err := json.Unmarshal([]byte(`{"change":{"recordType":"Workorder","operation":"updated","hiddenFieldCount":2,"appliedAtUtc":"2026-12-31T00:00:00Z",
		"before":{"priority":2,"name":null},"after":{"priority":4,"name":"Pump\u001b[31m\u202e"}},"approvedBy":null,"readReferences":[]}`), &why); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	writeAssistantWhy(&out, why)
	text := out.String()
	for _, want := range []string{"2 → 4", "empty → Pump", "2 more changed", "no approval recorded", "nothing recorded"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %s", want, text)
		}
	}
	if strings.ContainsAny(text, "\x1b\u202e") {
		t.Errorf("unsafe text %q", text)
	}
}
