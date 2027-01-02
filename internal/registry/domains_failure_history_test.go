package registry

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
)

const failureHistoryAsset = "7ef9a020-a404-4e2c-a0e6-4e8187b906a7"

func TestFailureHistoryProposeOnlyQueuesWithQueue(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want map[string]any
	}{
		{"default", []string{"--since", "2023"}, map[string]any{"sinceUtc": "2023-01-01T00:00:00Z", "dryRun": true}},
		{"dry run", []string{"--since", "2023", "--dry-run", "--asset-query", " pump "},
			map[string]any{"sinceUtc": "2023-01-01T00:00:00Z", "assetQuery": "pump", "dryRun": true}},
		{"queue", []string{"--since", "2023-05-02", "--queue"}, map[string]any{"sinceUtc": "2023-05-02T00:00:00Z", "dryRun": false}},
		{"queue without dry run", []string{"--since", "2023-05-02T02:00:00+02:00", "--dry-run=false", "--queue"},
			map[string]any{"sinceUtc": "2023-05-02T00:00:00Z", "dryRun": false}},
		{"longest query", []string{"--since", "2023", "--asset-query", strings.Repeat("æ", 100)},
			map[string]any{"sinceUtc": "2023-01-01T00:00:00Z", "assetQuery": strings.Repeat("æ", 100), "dryRun": true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls, err := runRegisteredDomainCommand(t, "failure-history", append([]string{"propose"}, test.args...)...)
			if err != nil || len(calls) != 1 {
				t.Fatalf("calls = %d, err = %v", len(calls), err)
			}
			call := calls[0]
			if call.method != "POST" || call.path != "/api/failure-history/propose" || len(call.query) != 0 {
				t.Fatalf("unexpected request: %+v", call)
			}
			if !reflect.DeepEqual(call.body, test.want) {
				t.Fatalf("body = %v, want %v", call.body, test.want)
			}
		})
	}
}

func TestFailureHistoryReadsArePaged(t *testing.T) {
	for _, test := range []struct {
		args       []string
		path       string
		page, size string
	}{
		{[]string{"groups"}, "/api/failure-history/groups", "1", "30"},
		{[]string{"groups", "--page", "2", "--page-size", "100"}, "/api/failure-history/groups", "2", "100"},
		{[]string{"asset", failureHistoryAsset}, "/api/failure-history/assets/" + failureHistoryAsset, "1", "30"},
		{[]string{"asset", failureHistoryAsset, "-p", "3", "-s", "1"}, "/api/failure-history/assets/" + failureHistoryAsset, "3", "1"},
	} {
		calls, err := runRegisteredDomainCommand(t, "failure-history", test.args...)
		if err != nil || len(calls) != 1 {
			t.Fatalf("%v: calls = %d, err = %v", test.args, len(calls), err)
		}
		query := url.Values(calls[0].query)
		if calls[0].method != "GET" || calls[0].path != test.path || len(calls[0].body) != 0 ||
			len(query) != 2 || query.Get("page") != test.page || query.Get("pageSize") != test.size {
			t.Fatalf("%v: unexpected request: %+v", test.args, calls[0])
		}
	}
}

func TestFailureHistoryRejectsInvalidInputBeforeSending(t *testing.T) {
	for _, args := range [][]string{
		{"propose"},
		{"propose", "--since", ""},
		{"propose", "--since", "23"},
		{"propose", "--since", "0001"},
		{"propose", "--since", "2023-13-01"},
		{"propose", "--since", "9999"},
		{"propose", "--since", "2023", "extra"},
		{"propose", "--since", "2023", "--asset-query", " "},
		{"propose", "--since", "2023", "--asset-query", strings.Repeat("a", 101)},
		{"propose", "--since", "2023", "--dry-run", "--queue"},
		{"propose", "--since", "2023", "--dry-run=false"},
		{"propose", "--since", "2023", "--dry-run=false", "--queue=false"},
		{"groups", "extra"},
		{"groups", "--page", "0"},
		{"groups", "--page", "1000001"},
		{"groups", "--page-size", "0"},
		{"groups", "--page-size", "101"},
		{"asset"},
		{"asset", "42"},
		{"asset", emptyUUIDValue},
		{"asset", failureHistoryAsset, "--page-size", "101"},
	} {
		calls, err := runRegisteredDomainCommand(t, "failure-history", args...)
		if err == nil || len(calls) != 0 {
			t.Errorf("%v: calls = %d, err = %v", args, len(calls), err)
		}
	}
}

func TestFailureHistoryHasNoDecisionCommand(t *testing.T) {
	domain := findDomain("failure-history")
	if domain == nil {
		t.Fatal("failure-history domain is not registered")
	}
	var names []string
	for _, action := range domain.Actions {
		names = append(names, action.Name)
		if err := validateActionDefinition(action); err != nil {
			t.Errorf("%s: %v", action.Name, err)
		}
	}
	if !reflect.DeepEqual(names, []string{"propose", "groups", "asset"}) {
		t.Fatalf("actions = %v; decisions belong to a signed-in person on the web", names)
	}
}
