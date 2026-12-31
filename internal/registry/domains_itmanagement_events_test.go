package registry

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestITEventCommandsSendTheContractRequest(t *testing.T) {
	base := "/api/itmanagement/events"
	one := base + "/" + codingTestGUID
	other := stakeholderNoticeTestItemGUID
	cases := []struct {
		args   []string
		method string
		path   string
		query  string
		body   map[string]any
	}{
		{[]string{"search"}, http.MethodGet, base, "page=1&pageSize=50", nil},
		{[]string{"search", "--query", "SQL-01", "--agent-guid", other, "--source", "windows", "--from", "2026-12-30T22:00:00Z", "--to", "2026-12-31T06:00:00Z", "--limit", "100", "--page", "2"},
			http.MethodGet, base, "agentGuid=" + other + "&fromUtc=2026-12-30T22%3A00%3A00Z&page=2&pageSize=100&q=SQL-01&source=windows&toUtc=2026-12-31T06%3A00%3A00Z", nil},
		// An unescaped plus would reach the API as a space and move the range.
		{[]string{"search", "--from", "2026-12-30T22:00:00+01:00"}, http.MethodGet, base, "fromUtc=2026-12-30T22%3A00%3A00%2B01%3A00&page=1&pageSize=50", nil},
		{[]string{"show", codingTestGUID}, http.MethodGet, one, "", nil},
		{[]string{"sources"}, http.MethodGet, base + "/sources", "", nil},
		{[]string{"sources", "--agent-guid", other, "--daily-limit", "500"}, http.MethodGet, base + "/sources", "agentGuid=" + other + "&dailyLimit=500", nil},
		{[]string{"rules"}, http.MethodGet, base + "/rules", "", nil},
		// The API refuses a missing senderGuids, so an empty list must be sent.
		{[]string{"sources-set", codingTestGUID, "--source", "windows", "--source", "security", "--retention-days", "30", "--daily-limit", "500", "--accepted-cost-per-day", "0.012345"},
			http.MethodPut, one + "/sources", "", map[string]any{"sources": []any{"windows", "security"}, "senderGuids": []any{}, "retentionDays": 30.0, "dailyLimit": 500.0, "acceptedCostPerDay": 0.012345}},
		{[]string{"sources-set", codingTestGUID, "--source", "network", "--sender-guid", other, "--retention-days", "1", "--daily-limit", "1", "--accepted-cost-per-day", "0"},
			http.MethodPut, one + "/sources", "", map[string]any{"sources": []any{"network"}, "senderGuids": []any{other}, "retentionDays": 1.0, "dailyLimit": 1.0, "acceptedCostPerDay": 0.0}},
		{[]string{"sources-off", codingTestGUID}, http.MethodPut, one + "/sources", "", map[string]any{"sources": []any{}, "senderGuids": []any{}, "retentionDays": 1.0, "dailyLimit": 1.0}},
		// The API refuses unknown fields, so the event GUID must stay out of the body.
		{[]string{"draft", codingTestGUID, "--template-guid", other}, http.MethodPost, one + "/actions", "", map[string]any{"mode": "draft", "templateGuid": other}},
		{[]string{"workorder", codingTestGUID, "--template-guid", other}, http.MethodPost, one + "/actions", "", map[string]any{"mode": "workorder", "templateGuid": other}},
		{[]string{"comment", codingTestGUID, "--workorder-guid", other}, http.MethodPost, one + "/actions", "", map[string]any{"mode": "comment", "workorderGuid": other}},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			request, err := runCodingCommand(t, "itmanagement", append([]string{"events"}, tc.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			if request == nil {
				t.Fatal("no request was sent")
			}
			if request.method != tc.method || request.path != tc.path || request.query.Encode() != tc.query {
				t.Errorf("request = %s %s?%s, want %s %s?%s", request.method, request.path, request.query.Encode(), tc.method, tc.path, tc.query)
			}
			if len(request.body) != len(tc.body) || (len(tc.body) > 0 && !reflect.DeepEqual(request.body, tc.body)) {
				t.Errorf("body = %#v, want %#v", request.body, tc.body)
			}
		})
	}
}

func TestITEventCommandsRejectInvalidInputBeforeSending(t *testing.T) {
	guid := codingTestGUID
	cases := [][]string{
		{"search", "SQL-01"},
		{"search", "--source", "powershell"},
		{"search", "--agent-guid", "nope"},
		{"search", "--from", "yesterday"},
		{"search", "--to", "2026-12-31T06:00:00"},
		{"show"},
		{"show", "../rules"},
		{"show", emptyUUIDValue},
		{"sources", guid},
		{"rules", "extra"},
		{"sources-set", guid, "--retention-days", "30", "--daily-limit", "500", "--accepted-cost-per-day", "1"},
		{"sources-set", guid, "--source", "windows", "--daily-limit", "500", "--accepted-cost-per-day", "1"},
		{"sources-set", guid, "--source", "windows", "--retention-days", "30", "--accepted-cost-per-day", "1"},
		// Collection must never start without a cost the caller accepted.
		{"sources-set", guid, "--source", "windows", "--retention-days", "30", "--daily-limit", "500"},
		{"sources-set", guid, "--source", "windows", "--retention-days", "30", "--daily-limit", "500", "--accepted-cost-per-day", "free"},
		{"sources-off"},
		{"sources-off", guid, guid},
		{"draft", guid},
		{"workorder", guid, "--template-guid", emptyUUIDValue},
		{"workorder", guid, "--workorder-guid", guid},
		{"comment", guid},
		{"comment", guid, "--template-guid", guid},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "itmanagement", append([]string{"events"}, args...)...)
		if err == nil {
			t.Errorf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Errorf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}
