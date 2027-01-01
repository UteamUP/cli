package registry

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	assistantTestGUID  = "708be9c7-a5f4-430f-ae7e-e010c7779a68"
	assistantTestOther = "fb4bde96-2cdd-4599-9dd0-43280cb65406"
)

func runAssistant(t *testing.T, apiClient *client.APIClient, args ...string) error {
	t.Helper()
	format := "json"
	factory := func() (*client.APIClient, error) { return apiClient, nil }
	for _, command := range DefaultRegistry.BuildCommands(factory, logging.New(logging.LevelError), &format, &ExportConfig{}) {
		if command.Name() != args[0] {
			continue
		}
		command.SilenceErrors, command.SilenceUsage = true, true
		command.SetOut(io.Discard)
		command.SetErr(io.Discard)
		command.SetArgs(args[1:])
		return command.Execute()
	}
	t.Fatalf("missing command %s", args[0])
	return nil
}

func assistantUndoAnswer(status string) string {
	return `{"changesetGuid":"` + assistantTestOther + `","kind":"undo","status":"` + status + `","version":1,"undoOfGuid":"` + assistantTestGUID + `","changes":[]}`
}

func TestAssistantCommandsUseTheTransportOfTheSession(t *testing.T) {
	undo := []string{"changeset", "undo", assistantTestGUID, "--reviewed-version", "3", "--confirm"}
	for _, test := range []struct {
		name, tool, method, uri, status, answer string
		args                                    []string
		toolArgs, body                          map[string]any
	}{
		{
			name: "why", args: []string{"why", assistantTestGUID}, tool: "uteamup_assistant_why",
			method: "GET", uri: "/api/assistant-controls/changes/" + assistantTestGUID + "/why",
			toolArgs: map[string]any{"entryGuid": assistantTestGUID},
			answer:   `{"change":{"entryGuid":"` + assistantTestGUID + `"}}`,
		},
		{
			name: "changes", args: []string{"assistant", "changes", assistantTestGUID, "--page", "2"}, tool: "uteamup_assistant_changes_list",
			method: "GET", uri: "/api/assistant-controls/connections/" + assistantTestGUID + "/changes?page=2&pageSize=25",
			toolArgs: map[string]any{"grantGuid": assistantTestGUID, "page": 2.0, "pageSize": 25.0},
			answer:   `{"items":[],"page":2,"pageSize":25,"totalCount":0}`,
		},
		{
			name: "show", args: []string{"changeset", "show", assistantTestGUID}, tool: "uteamup_assistant_changeset_show",
			method: "GET", uri: "/api/assistant-controls/changesets/" + assistantTestGUID,
			toolArgs: map[string]any{"changesetGuid": assistantTestGUID},
			answer:   `{"changesetGuid":"` + assistantTestGUID + `","kind":"change","status":"applied","version":3,"changes":[]}`,
		},
		{
			name: "undo", args: undo, tool: "uteamup_assistant_changeset_undo",
			method: "POST", uri: "/api/assistant-controls/changesets/" + assistantTestGUID + "/undo",
			toolArgs: map[string]any{"changesetGuid": assistantTestGUID, "expectedVersion": 3.0},
			body:     map[string]any{"expectedVersion": 3.0},
			answer:   assistantUndoAnswer("pending"),
		},
	} {
		for _, mode := range []string{"apikey", "login"} {
			t.Run(test.name+"/"+mode, func(t *testing.T) {
				var calls atomic.Int32
				apiClient := projectTransportClient(t, mode, client.RetryOptions{}, func(response http.ResponseWriter, request *http.Request) {
					calls.Add(1)
					data, _ := io.ReadAll(request.Body)
					if mode == "login" {
						if request.Method != test.method || request.URL.RequestURI() != test.uri {
							t.Errorf("request = %s %s, want %s %s", request.Method, request.URL.RequestURI(), test.method, test.uri)
						}
						if test.body != nil {
							assertJSONEqual(t, data, test.body)
						}
						_, _ = io.WriteString(response, test.answer)
						return
					}
					var call struct {
						Params struct {
							Name      string
							Arguments json.RawMessage
						}
					}
					if request.URL.Path != "/mcp" || json.Unmarshal(data, &call) != nil || call.Params.Name != test.tool {
						t.Errorf("unexpected tool call %s %s", request.URL.Path, data)
					}
					assertJSONEqual(t, call.Params.Arguments, test.toolArgs)
					writeToolAnswer(t, response, test.answer, false)
				})
				if err := runAssistant(t, apiClient, test.args...); err != nil {
					t.Fatal(err)
				}
				if calls.Load() != 1 {
					t.Fatalf("calls = %d, want 1", calls.Load())
				}
			})
		}
	}
}

func assertJSONEqual(t *testing.T, got []byte, want map[string]any) {
	t.Helper()
	var decoded any
	if err := json.Unmarshal(got, &decoded); err != nil {
		t.Errorf("invalid JSON %q: %v", got, err)
		return
	}
	left, _ := json.Marshal(decoded)
	right, _ := json.Marshal(want)
	if string(left) != string(right) {
		t.Errorf("sent %s, want %s", left, right)
	}
}

func writeToolAnswer(t *testing.T, response http.ResponseWriter, text string, isError bool) {
	t.Helper()
	if err := json.NewEncoder(response).Encode(map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{
		"isError": isError, "content": []any{map[string]any{"type": "text", "text": text}},
	}}); err != nil {
		t.Error(err)
	}
}

func TestAssistantUndoReportsRefusalsOnceAndNeverRepeats(t *testing.T) {
	retry := client.RetryOptions{MaxRetries: 2, BaseDelay: time.Millisecond, MaxDelay: time.Millisecond}
	for _, test := range []struct {
		name, mode, answer, want string
		status                   int
	}{
		{"conflict", "login", `{"code":"assistant_changeset_conflict","message":"Changed.","details":{"conflicts":[{"recordType":"Workorder","field":"priority","reason":"changed_since"}]},"saved":false}`, "changed_since", 409},
		{"stale", "login", `{"code":"assistant_version_changed","saved":false}`, "assistant_version_changed", 409},
		{"denied", "login", `{}`, "403", 403},
		{"other company", "login", `{}`, "404", 404},
		{"uncertain", "login", `{}`, "503", 503},
		{"tool refusal", "apikey", `{"code":"assistant_changeset_conflict","saved":false,"saveStatus":"not_saved","details":{"conflicts":[{"recordType":"Asset","field":"name","reason":"changed_since"}]}}`, "changed_since", 200},
		{"wrong group", "login", strings.ReplaceAll(assistantUndoAnswer("applied"), assistantTestGUID, assistantTestOther), "does not match", 200},
		{"rejected", "login", assistantUndoAnswer("rejected"), "does not match", 200},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			apiClient := projectTransportClient(t, test.mode, retry, func(response http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				if test.mode == "apikey" {
					writeToolAnswer(t, response, test.answer, true)
					return
				}
				response.WriteHeader(test.status)
				_, _ = io.WriteString(response, test.answer)
			})
			err := runAssistant(t, apiClient, "changeset", "undo", assistantTestGUID, "--reviewed-version", "3", "--confirm")
			if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), "ut changeset show") {
				t.Fatalf("error = %v, want %s and the next step", err, test.want)
			}
			if calls.Load() != 1 {
				t.Fatalf("calls = %d, want 1", calls.Load())
			}
		})
	}
}

func TestAssistantRequestsSendOnlyTheContractFields(t *testing.T) {
	change := `{"recordType":"Workorder","recordGuid":"` + assistantTestGUID + `","field":"priority","value":"2"}`
	for _, test := range []struct {
		name, tool, answer string
		args               []string
		want               map[string]any
	}{
		{
			name: "mandate", tool: "uteamup_assistant_mandate_request",
			args: []string{"assistant", "mandate-request", "--areas", "stock,purchasing", "--amount-limit", "100.50",
				"--currency", "isk", "--expires-at", "2027-01-31T18:00:00+01:00"},
			want: map[string]any{"input": map[string]any{"areas": []string{"stock", "purchasing"}, "amountLimit": 100.5,
				"currency": "ISK", "expiresAt": "2027-01-31T17:00:00Z"}},
			answer: `{"mandateGuid":"` + assistantTestGUID + `","status":"pending","version":1}`,
		},
		{
			name: "proposal", tool: "uteamup_assistant_changeset_propose",
			args: []string{"changeset", "propose", "--from-json", writeRegistryJSONFixture(t, `{"changes":[`+change+`]}`)},
			want: map[string]any{"input": map[string]any{"changes": []any{map[string]any{
				"recordType": "Workorder", "recordGuid": assistantTestGUID, "field": "priority", "value": "2"}}}},
			answer: `{"changesetGuid":"` + assistantTestGUID + `","kind":"proposal","status":"pending","version":1}`,
		},
	} {
		for _, approved := range []bool{false, true} {
			answer := test.answer
			if approved {
				answer = strings.Replace(answer, "pending", "approved", 1)
			}
			apiClient := projectTransportClient(t, "apikey", client.RetryOptions{}, func(response http.ResponseWriter, request *http.Request) {
				var call struct {
					Params struct {
						Name      string
						Arguments json.RawMessage
					}
				}
				if json.NewDecoder(request.Body).Decode(&call) != nil || call.Params.Name != test.tool {
					t.Errorf("wrong tool %q", call.Params.Name)
				}
				assertJSONEqual(t, call.Params.Arguments, test.want)
				writeToolAnswer(t, response, answer, false)
			})
			// A request that comes back as already approved was not decided by a person.
			if err := runAssistant(t, apiClient, test.args...); (err != nil) != approved {
				t.Errorf("%s approved=%t: %v", test.name, approved, err)
			}
		}
	}
}

func TestAssistantCommandsRefuseBadInputBeforeSending(t *testing.T) {
	proposal := func(text string) []string {
		return []string{"changeset", "propose", "--from-json", writeRegistryJSONFixture(t, text)}
	}
	change := `{"recordType":"Workorder","recordGuid":"` + assistantTestGUID + `","field":"priority"`
	mandate := []string{"assistant", "mandate-request", "--expires-at", "2027-01-31T17:00:00Z", "--areas"}
	for _, args := range [][]string{
		{"why", "42"},
		{"why", emptyUUIDValue},
		{"changeset", "show", "../settings"},
		{"assistant", "changes", assistantTestGUID, "--page", "0"},
		{"assistant", "changes", assistantTestGUID, "--page-size", "101"},
		{"changeset", "undo", assistantTestGUID, "--confirm"},
		{"changeset", "undo", assistantTestGUID, "--reviewed-version", "3"},
		{"changeset", "undo", assistantTestGUID, "--reviewed-version", "3", "--confirm=false"},
		{"changeset", "undo", assistantTestGUID, "--reviewed-version", "0", "--confirm"},
		append(mandate[:len(mandate):len(mandate)], "billing"),
		append(mandate[:len(mandate):len(mandate)], "stock", "--amount-limit", "10"),
		append(mandate[:len(mandate):len(mandate)], "stock", "--currency", "ISK"),
		{"assistant", "mandate-request", "--areas", "stock", "--expires-at", "2027-01-31"},
		proposal(`{"changes":[]}`),
		proposal(`{"changes":[` + change + `}],"approvedBy":"` + assistantTestOther + `"}`),
		proposal(`{"changes":[` + change + `,"status":"applied"}]}`),
		proposal(`{"changes":[` + change + `,"value":2}]}`),
	} {
		apiClient := projectTransportClient(t, "apikey", client.RetryOptions{}, func(http.ResponseWriter, *http.Request) {
			t.Errorf("sent a request for %v", args)
		})
		if runAssistant(t, apiClient, args...) == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestAssistantCommandsOfferNoApproval(t *testing.T) {
	for _, name := range []string{"assistant", "changeset"} {
		for _, action := range findDomain(name).Actions {
			if strings.Contains(action.RESTPath, "decide") || strings.Contains(action.Name, "approve") {
				t.Errorf("%s %s can decide on a request", name, action.Name)
			}
			for _, flag := range action.Flags {
				if strings.Contains(flag.Name, "approv") || strings.Contains(flag.Name, "user") {
					t.Errorf("%s %s takes an identity in --%s", name, action.Name, flag.Name)
				}
			}
		}
	}
}
