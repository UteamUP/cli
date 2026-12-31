package registry

import (
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestITPackCommandsSendTheContractRequest(t *testing.T) {
	base := "/api/itmanagement/packs"
	check := stakeholderNoticeTestItemGUID
	cases := []struct {
		args   []string
		method string
		path   string
		body   map[string]any
	}{
		{[]string{"list"}, http.MethodGet, base, nil},
		{[]string{"enable", codingTestGUID}, http.MethodPut, base + "/" + codingTestGUID + "/enable", map[string]any{"enabled": true}},
		{[]string{"enable", codingTestGUID, "--enabled=false"}, http.MethodPut, base + "/" + codingTestGUID + "/enable", map[string]any{"enabled": false}},
		{[]string{"test", codingTestGUID}, http.MethodPost, base + "/" + codingTestGUID + "/test", nil},
		{[]string{"set", codingTestGUID, "--check-guid", check, "--threshold", "15"}, http.MethodPut, base + "/" + codingTestGUID + "/set",
			map[string]any{"checkGuid": check, "threshold": 15.0}},
		{[]string{"set", codingTestGUID, "--check-guid", check, "--threshold", "10", "--free-gib", "1024"}, http.MethodPut, base + "/" + codingTestGUID + "/set",
			map[string]any{"checkGuid": check, "threshold": 10.0, "freeGiB": 1024.0}},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			request, err := runCodingCommand(t, "itmanagement", append([]string{"pack"}, tc.args...)...)
			if err != nil {
				t.Fatal(err)
			}
			if request.method != tc.method || request.path != tc.path || len(request.query) != 0 {
				t.Errorf("request = %s %s %v, want %s %s", request.method, request.path, request.query, tc.method, tc.path)
			}
			if len(request.body) != len(tc.body) || (len(tc.body) > 0 && !reflect.DeepEqual(request.body, tc.body)) {
				t.Errorf("body = %#v, want %#v", request.body, tc.body)
			}
		})
	}
}

func TestITPackCommandsRejectInvalidInputBeforeSending(t *testing.T) {
	change := func(extra ...string) []string {
		return append([]string{"set", codingTestGUID, "--check-guid", stakeholderNoticeTestItemGUID}, extra...)
	}
	cases := [][]string{
		{"list", "extra"},
		{"enable"},
		{"enable", "server"},
		{"enable", emptyUUIDValue},
		// A bool flag takes its value after "=". A stray word must not switch the pack on.
		{"enable", codingTestGUID, "--enabled", "false"},
		{"enable", codingTestGUID, "off"},
		{"test"},
		{"test", "not-a-guid"},
		{"set", codingTestGUID, "--threshold", "10"},
		{"set", codingTestGUID, "--check-guid", "disk", "--threshold", "10"},
		change(),
		change("--threshold", "0"),
		change("--threshold", "7.5"),
		change("--threshold", "10", "--free-gib", "0"),
		change("--threshold", "10", "--free-gib", "1025"),
	}
	for _, args := range cases {
		request, err := runCodingCommand(t, "itmanagement", append([]string{"pack"}, args...)...)
		if err == nil {
			t.Errorf("%v: expected a validation error", args)
		}
		if request != nil {
			t.Errorf("%v: sent %s %s", args, request.method, request.path)
		}
	}
}
