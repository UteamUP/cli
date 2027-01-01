package registry

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestITProblemCommandsSendTheContractRequest(t *testing.T) {
	base := "/api/itmanagement/problems"
	one := base + "/" + codingTestGUID
	other := stakeholderNoticeTestItemGUID
	cases := []struct {
		args   []string
		method string
		path   string
		query  string
		body   map[string]any
	}{
		{[]string{"list"}, http.MethodGet, base, "page=1&pageSize=50", nil},
		{[]string{"list", "--include-resolved", "--limit", "10", "--page", "2"}, http.MethodGet, base, "includeResolved=true&page=2&pageSize=10", nil},
		{[]string{"show", codingTestGUID}, http.MethodGet, one, "", nil},
		{[]string{"history", codingTestGUID}, http.MethodGet, one + "/history", "", nil},
		{[]string{"take", codingTestGUID}, http.MethodPost, one + "/take", "", nil},
		// The URL names the problem that is kept; the body names the one that closes.
		{[]string{"merge", codingTestGUID, "--source-problem-guid", other}, http.MethodPost, one + "/merge", "", map[string]any{"sourceProblemGuid": other}},
		{[]string{"split", codingTestGUID, "--alert-guid", other}, http.MethodPost, one + "/split", "", map[string]any{"alertGuids": []any{other}}},
		{[]string{"split", codingTestGUID, "--alert-guid", other, "--alert-guid", codingTestGUID}, http.MethodPost, one + "/split", "",
			map[string]any{"alertGuids": []any{other, codingTestGUID}}},
		{[]string{"snooze", codingTestGUID, "--until", "2027-01-10T08:00:00Z"}, http.MethodPost, one + "/snooze", "", map[string]any{"untilUtc": "2027-01-10T08:00:00Z"}},
		{[]string{"snooze", codingTestGUID, "--until", "2027-01-10T08:00:00+01:00"}, http.MethodPost, one + "/snooze", "", map[string]any{"untilUtc": "2027-01-10T08:00:00+01:00"}},
		{[]string{"confirm", codingTestGUID, "--cause-alert-guid", other}, http.MethodPost, one + "/confirm", "", map[string]any{"causeAlertGuid": other}},
		{[]string{"confirm", codingTestGUID, "--cause-alert-guid", other, "--root-cause-analysis-guid", codingTestGUID}, http.MethodPost, one + "/confirm", "",
			map[string]any{"causeAlertGuid": other, "rootCauseAnalysisGuid": codingTestGUID}},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			request, err := runCodingCommand(t, "itmanagement", append([]string{"problem"}, tc.args...)...)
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

func TestITProblemCommandsRejectInvalidInputBeforeSending(t *testing.T) {
	cases := [][]string{
		{"list", "extra"},
		{"show"},
		{"show", "not-a-guid"},
		{"show", emptyUUIDValue},
		{"history"},
		{"history", "not-a-guid"},
		{"history", codingTestGUID, "extra"},
		{"take"},
		{"take", codingTestGUID, "extra"},
		{"merge", codingTestGUID},
		// A second positional GUID must not be dropped: it is unclear which problem closes.
		{"merge", codingTestGUID, stakeholderNoticeTestItemGUID},
		{"merge", codingTestGUID, "--source-problem-guid", "nope"},
		{"split", codingTestGUID},
		{"split", codingTestGUID, "--alert-guid", strings.Repeat(codingTestGUID+",", 500) + codingTestGUID},
		// Only the first value belongs to the flag, so the second alert would be left behind.
		{"split", codingTestGUID, "--alert-guid", codingTestGUID, stakeholderNoticeTestItemGUID},
		{"snooze", codingTestGUID},
		{"snooze", codingTestGUID, "--until", ""},
		{"snooze", codingTestGUID, "--until", "tomorrow"},
		{"snooze", codingTestGUID, "--until", "2027-01-10T08:00:00"},
		{"confirm", codingTestGUID},
		{"confirm", codingTestGUID, "--cause-alert-guid", emptyUUIDValue},
		{"confirm", codingTestGUID, "--cause-alert-guid", codingTestGUID, "--root-cause-analysis-guid", "nope"},
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "itmanagement", append([]string{"problem"}, args...)...)
		if err == nil {
			t.Errorf("%.120v: expected a validation error", args)
		}
		if request != nil {
			t.Errorf("%.120v: sent %s %s", args, request.method, request.path)
		}
	}
}

func TestITProblemCommandsShowHelp(t *testing.T) {
	for _, name := range []string{"list", "show", "history", "take", "merge", "split", "snooze", "confirm"} {
		request, err := runCodingCommand(t, "itmanagement", "problem", name, "--help")
		if err != nil || request != nil {
			t.Errorf("problem %s --help: request %v, err %v", name, request, err)
		}
	}
}
