package registry

import (
	"net/url"
	"reflect"
	"testing"
)

func TestMachineChangeCommandsAreScopedReads(t *testing.T) {
	const guid = "7ef9a020-a404-4e2c-a0e6-4e8187b906a7"
	for _, test := range []struct {
		domain string
		args   []string
		path   string
		query  url.Values
	}{
		{"asset-change", []string{"check", guid}, "/api/asset-changes/check/" + guid, url.Values{}},
		{"asset-change", []string{"list"}, "/api/asset-changes", url.Values{"skip": {"0"}, "take": {"25"}}},
		{"asset-change", []string{"list", "--asset-guid", guid, "--status", "AwaitingApproval", "--restore-overdue", "--skip", "25", "--take", "10"},
			"/api/asset-changes", url.Values{"assetGuid": {guid}, "status": {"AwaitingApproval"}, "restoreOverdue": {"true"}, "skip": {"25"}, "take": {"10"}}},
		{"inspection", []string{"upcoming"}, "/api/official-inspections/upcoming", url.Values{"days": {"60"}, "skip": {"0"}, "take": {"50"}}},
		{"inspection", []string{"upcoming", "--days", "90"}, "/api/official-inspections/upcoming", url.Values{"days": {"90"}, "skip": {"0"}, "take": {"50"}}},
		{"inspection", []string{"list", "--asset-guid", guid, "--open-remarks"}, "/api/official-inspections",
			url.Values{"assetGuid": {guid}, "openRemarks": {"true"}, "skip": {"0"}, "take": {"25"}}},
		{"asset", []string{"settings", guid}, "/api/asset/" + guid + "/settings", url.Values{}},
		{"asset", []string{"settings", "diff", guid, "--component", "Drive 1 & 2"}, "/api/asset/" + guid + "/settings/diff",
			url.Values{"component": {"Drive 1 & 2"}}},
		{"asset", []string{"settings", "diff", guid, "--component", "PLC", "--from-version", "1", "--to-version", "3"},
			"/api/asset/" + guid + "/settings/diff", url.Values{"component": {"PLC"}, "from": {"1"}, "to": {"3"}}},
	} {
		calls, err := runRegisteredDomainCommand(t, test.domain, test.args...)
		if err != nil || len(calls) != 1 {
			t.Fatalf("%s %v: calls %v, error %v", test.domain, test.args, calls, err)
		}
		call := calls[0]
		if call.method != "GET" || call.path != test.path || len(call.body) != 0 || !reflect.DeepEqual(url.Values(call.query), test.query) {
			t.Errorf("%s %v sent %s %s %v %v", test.domain, test.args, call.method, call.path, call.query, call.body)
		}
	}
}

func TestMachineChangeCommandsRejectBadInputBeforeAnyRequest(t *testing.T) {
	const guid = "7ef9a020-a404-4e2c-a0e6-4e8187b906a7"
	for _, test := range []struct {
		domain string
		args   []string
	}{
		{"asset-change", []string{"check"}},
		{"asset-change", []string{"check", "1"}},
		{"asset-change", []string{"check", guid, guid}},
		{"asset-change", []string{"list", "--status", "2"}},
		{"asset-change", []string{"list", "--asset-guid", emptyUUIDValue}},
		{"inspection", []string{"list", "--asset-guid", "1"}},
		{"asset", []string{"settings"}},
		{"asset", []string{"settings", "dif", guid}},
		{"asset", []string{"settings", "diff", guid}},
		{"asset", []string{"settings", "diff", guid, "--component", " "}},
	} {
		calls, err := runRegisteredDomainCommand(t, test.domain, test.args...)
		if err == nil || len(calls) > 0 {
			t.Errorf("%s %v: expected an error and no request", test.domain, test.args)
		}
	}
}
