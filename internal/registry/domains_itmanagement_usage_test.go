package registry

import (
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

const itUsageFindingJSON = `{"findingGuid":"` + safetyGUIDA + `","resourceName":"vm-old","resourceType":"microsoft.compute/virtualmachines",
	"kind":"looksUnused","reason":"noWorkSeen","isFact":false,"why":"Processor and network use stayed close to nothing on every one of the 35 days that were measured.",
	"advice":"Ask the owner first.","observedDays":35,"isLocked":null,"canOfferDeletion":false,"monthlyCost":120.5,"estimatedMonthlySavings":null,
	"currency":"EUR","status":"inProgress","workorderGuid":"` + safetyGUIDB + `","retireStep":"askOwner","retireSteps":["askOwner","turnOff","wait","delete"]}`

func TestITUsageCommandsSendTheContractRequest(t *testing.T) {
	base := "/api/itmanagement/usage"
	one := base + "/" + safetyGUIDA
	overview := `{"history":{"state":"ready"},"items":[]}`
	plan := `{"workorderGuid":"` + safetyGUIDB + `","finding":` + itUsageFindingJSON + `}`
	cases := []struct {
		args     []string
		response string
		method   string
		path     string
		query    string
		body     map[string]any
	}{
		{[]string{"list"}, overview, http.MethodGet, base, "take=100", nil},
		{[]string{"list", "--kind", "oversized", "--kind", "unattached", "--status", "open,kept", "--limit", "200"}, overview,
			http.MethodGet, base, "kinds=oversized&kinds=unattached&statuses=open&statuses=kept&take=200", nil},
		{[]string{"show", safetyGUIDA}, itUsageFindingJSON, http.MethodGet, one, "", nil},
		{[]string{"keep", safetyGUIDA, "--reason", "Month-end only"}, itUsageFindingJSON, http.MethodPost, one + "/keep", "", map[string]any{"reason": "Month-end only"}},
		{[]string{"keep", safetyGUIDA, "--reason", "Month-end only", "--ask-again-on", "2027-06-30"}, itUsageFindingJSON,
			http.MethodPost, one + "/keep", "", map[string]any{"reason": "Month-end only", "askAgainOn": "2027-06-30"}},
		{[]string{"plan", safetyGUIDA, "--template-guid", safetyGUIDC}, plan, http.MethodPost, one + "/plan", "", map[string]any{"workorderTemplateGuid": safetyGUIDC}},
		{[]string{"step", safetyGUIDA, "--step", "turnOff"}, itUsageFindingJSON, http.MethodPost, one + "/complete-step", "", map[string]any{"step": "turnOff"}},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			run := runSafetyCommand(t, http.StatusOK, tc.response, "table", "itmanagement", append([]string{"usage"}, tc.args...)...)
			if run.err != nil {
				t.Fatal(run.err)
			}
			if len(run.requests) != 1 {
				t.Fatalf("sent %d requests, want 1", len(run.requests))
			}
			request := run.requests[0]
			query := url.Values(request.query).Encode()
			if request.method != tc.method || request.path != tc.path || query != tc.query {
				t.Errorf("request = %s %s?%s, want %s %s?%s", request.method, request.path, query, tc.method, tc.path, tc.query)
			}
			if len(request.body) != len(tc.body) || (len(tc.body) > 0 && !reflect.DeepEqual(request.body, tc.body)) {
				t.Errorf("body = %#v, want %#v", request.body, tc.body)
			}
		})
	}
}

func TestITUsageCommandsRejectInvalidInputBeforeSending(t *testing.T) {
	for _, args := range [][]string{
		{"list", "oversized"},
		{"list", "--limit", "0"},
		{"list", "--limit", "201"},
		{"show"},
		{"show", "vm-old"},
		{"show", emptyUUIDValue},
		{"keep", safetyGUIDA},
		{"keep", safetyGUIDA, "--reason", " "},
		{"plan", safetyGUIDA},
		{"plan", safetyGUIDA, "--template-guid", "nope"},
		{"step", safetyGUIDA},
		{"step", safetyGUIDA, "--step", "finished"},
		{"step", safetyGUIDA, "--step", "handedToOwner"},
	} {
		run := runSafetyCommand(t, http.StatusOK, `{}`, "json", "itmanagement", append([]string{"usage"}, args...)...)
		if run.err == nil || len(run.requests) != 0 {
			t.Errorf("%v: err = %v, requests = %d, want a refusal before sending", args, run.err, len(run.requests))
		}
	}
}

func TestITUsageCommandsArePreviewAndShowTheRefusalUnchanged(t *testing.T) {
	const refusal = `{"error":"The usage check is a Preview feature that is not turned on for this company."}`
	commands := map[string][]string{
		"list": {"list"},
		"show": {"show", safetyGUIDA},
		"keep": {"keep", safetyGUIDA, "--reason", "Month-end only"},
		"plan": {"plan", safetyGUIDA, "--template-guid", safetyGUIDC},
		"step": {"step", safetyGUIDA, "--step", "askOwner"},
	}
	actions := itUsageActions()
	if len(actions) != len(commands) {
		t.Fatalf("%d usage actions, want %d", len(actions), len(commands))
	}
	for _, action := range actions {
		if !strings.HasPrefix(action.Description, "Preview: ") {
			t.Errorf("%s help does not say Preview: %q", action.Name, action.Description)
		}
		run := runSafetyCommand(t, http.StatusForbidden, refusal, "table", "itmanagement", append([]string{"usage"}, commands[action.Name]...)...)
		if run.err == nil || !strings.Contains(run.err.Error(), "403") || !strings.Contains(run.err.Error(), refusal) {
			t.Errorf("%s: err = %v, want the 403 answer unchanged", action.Name, run.err)
		}
		if len(run.requests) != 1 || run.stdout != "" {
			t.Errorf("%s: requests = %d, stdout = %q", action.Name, len(run.requests), run.stdout)
		}
	}
}

func TestITUsageListSaysWhenHistoryIsNotReady(t *testing.T) {
	const message = "The history is too short: 12 of 35 days. Until 2027-01-23 UteamUP does not say what is unused or too big."
	for state, want := range map[string]bool{"tooShort": true, "needsIoT": true, "noMeasurements": true, "ready": false} {
		body := `{"everythingInUse":false,"history":{"state":"` + state + `","message":"` + message + `"},"items":[],"unusedLicences":null}`
		run := runSafetyCommand(t, http.StatusOK, body, "table", "itmanagement", "usage", "list")
		if run.err != nil {
			t.Fatal(run.err)
		}
		if strings.Contains(run.stdout, message) != want {
			t.Errorf("%s: message shown = %v, want %v\n%s", state, !want, want, run.stdout)
		}
		if strings.Contains(run.stdout, "Everything is in use") {
			t.Errorf("%s: claimed everything is in use\n%s", state, run.stdout)
		}
		if !strings.Contains(run.stdout, "ContractCost.View") {
			t.Errorf("%s: hidden licences look like no licences\n%s", state, run.stdout)
		}
	}
}

func TestITUsageListShowsFindingsSuggestionsAndLicences(t *testing.T) {
	body := `{"openCount":1,"inProgressCount":1,"keptCount":2,"history":{"state":"ready","message":"Based on up to 35 days.","machinesWithoutMemoryOrDisk":3},
		"savings":[{"currency":"EUR","estimatedMonthly":80,"realizedMonthly":12.5}],"items":[` + itUsageFindingJSON + `],
		"providerSuggestions":[{"recommendationGuid":"` + safetyGUIDC + `","provider":"aws","title":"Resize","resourceName":"i-1","estimatedMonthlySavings":9,"currency":"USD"}],
		"unusedLicences":[{"title":"Office","licensedSeats":10,"assignedSeats":7,"unusedSeatCost":36,"currency":"EUR"}]}`
	run := runSafetyCommand(t, http.StatusOK, body, "table", "itmanagement", "usage", "list")
	if run.err != nil {
		t.Fatal(run.err)
	}
	for _, want := range []string{"Open: 1  In progress: 1  Kept: 2  Last checked: never", "80.00 EUR estimated, 12.50 EUR measured",
		"unknown memory or disk load: 3", "vm-old", "looksUnused", safetyGUIDA, "aws", "9.00 USD", safetyGUIDC, "Office", "36.00 EUR"} {
		if !strings.Contains(run.stdout, want) {
			t.Errorf("missing %q in\n%s", want, run.stdout)
		}
	}

	raw := runSafetyCommand(t, http.StatusOK, body, "json", "itmanagement", "usage", "list")
	var got, want any
	if raw.err != nil || json.Unmarshal([]byte(raw.stdout), &got) != nil || json.Unmarshal([]byte(body), &want) != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("JSON output changed the response: %v\n%s", raw.err, raw.stdout)
	}
}

func TestITUsageShowKeepsTheWholeExplanation(t *testing.T) {
	run := runSafetyCommand(t, http.StatusOK, itUsageFindingJSON, "table", "itmanagement", "usage", "show", safetyGUIDA)
	if run.err != nil {
		t.Fatal(run.err)
	}
	for _, want := range []string{"on every one of the 35 days that were measured.", "judged from measurements", "120.50 EUR",
		"askOwner > turnOff > wait > delete", "not offered; the owner removes it at the source"} {
		if !strings.Contains(run.stdout, want) {
			t.Errorf("missing %q in\n%s", want, run.stdout)
		}
	}
	// An unknown saving or lock must not read as zero or unlocked.
	for _, line := range strings.Split(run.stdout, "\n") {
		if (strings.HasPrefix(line, "Estimated saving") || strings.HasPrefix(line, "Locked")) && !strings.HasSuffix(line, "unknown") {
			t.Errorf("unknown value shown as known: %q", line)
		}
	}
}

func TestITUsagePlanSaysWhetherAWorkOrderExists(t *testing.T) {
	for name, tc := range map[string]struct{ head, want string }{
		"created":  {`"workorderGuid":"` + safetyGUIDB + `","alreadyExisted":false`, "Work order created: " + safetyGUIDB},
		"existing": {`"workorderGuid":"` + safetyGUIDB + `","alreadyExisted":true,"message":"A work order already exists for this."`, "Existing work order: " + safetyGUIDB},
		"refused":  {`"workorderGuid":null,"alreadyExisted":false,"message":"The template is not approved for automation."`, "No work order was created.\nThe template is not approved for automation."},
	} {
		run := runSafetyCommand(t, http.StatusOK, `{`+tc.head+`,"finding":`+itUsageFindingJSON+`}`, "table", "itmanagement", "usage", "plan", safetyGUIDA, "--template-guid", safetyGUIDC)
		if run.err != nil || !strings.HasPrefix(run.stdout, tc.want) {
			t.Errorf("%s: err = %v, output\n%s\nwant it to start with %q", name, run.err, run.stdout, tc.want)
		}
	}
}
