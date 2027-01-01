package registry

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/uteamup/cli/internal/client"
)

const (
	signatureWorkorderGUID = "55555555-5555-4555-8555-555555555555"
	signatureSignerGUID    = "66666666-6666-4666-8666-666666666666"
)

var signatureCommands = []struct {
	name string
	args []string
	tool string
	want map[string]any
}{
	{"request", []string{"request", signatureWorkorderGUID, "--signer-guid", signatureSignerGUID}, "uteamup_signature_request",
		map[string]any{"workorderGuid": signatureWorkorderGUID, "signerUserGuid": signatureSignerGUID}},
	{"status", []string{"status", signatureWorkorderGUID}, "uteamup_signature_status",
		map[string]any{"workorderGuid": signatureWorkorderGUID}},
}

func TestSignatureDomainOnlyRequestsAndReads(t *testing.T) {
	domain := findDomain("signature")
	if domain == nil {
		t.Fatal("signature domain is not registered")
	}
	var names []string
	for _, action := range domain.Actions {
		names = append(names, action.Name)
	}
	if !reflect.DeepEqual(names, []string{"request", "status"}) {
		t.Fatalf("actions = %v; signing must stay with the person in the app", names)
	}
}

func TestSignatureCommandsSendOnlyGuidsToTheirTool(t *testing.T) {
	for _, command := range signatureCommands {
		t.Run(command.name, func(t *testing.T) {
			var calls atomic.Int32
			apiClient := projectTransportClient(t, "apikey", client.RetryOptions{}, func(response http.ResponseWriter, request *http.Request) {
				calls.Add(1)
				var rpc struct {
					Method string                `json:"method"`
					Params client.ToolCallParams `json:"params"`
				}
				if err := json.NewDecoder(request.Body).Decode(&rpc); err != nil {
					t.Errorf("decode RPC: %v", err)
				}
				if request.URL.Path != "/mcp" || rpc.Method != "tools/call" || rpc.Params.Name != command.tool || !reflect.DeepEqual(rpc.Params.Arguments, command.want) {
					t.Errorf("request = %s %+v, want %s %v", request.URL.Path, rpc, command.tool, command.want)
				}
				_, _ = response.Write([]byte(`{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"[]"}]}}`))
			})
			if err := executeProjectTransport(t, apiClient, "signature", command.args); err != nil {
				t.Fatalf("authorized command failed: %v", err)
			}
			if calls.Load() != 1 {
				t.Fatalf("HTTP calls = %d, want 1", calls.Load())
			}
		})
	}
}

func TestSignatureCommandsFailWhenTheServerDenies(t *testing.T) {
	denials := map[string]struct {
		status int
		body   string
	}{
		"http-403":   {http.StatusForbidden, `{"error":"Forbidden"}`},
		"tool-error": {http.StatusOK, `{"jsonrpc":"2.0","id":1,"result":{"isError":true,"content":[{"type":"text","text":"Permission denied"}]}}`},
	}
	for _, command := range signatureCommands {
		for name, denial := range denials {
			t.Run(command.name+"/"+name, func(t *testing.T) {
				var calls atomic.Int32
				apiClient := projectTransportClient(t, "apikey", client.RetryOptions{MaxRetries: 3}, func(response http.ResponseWriter, _ *http.Request) {
					calls.Add(1)
					response.WriteHeader(denial.status)
					_, _ = response.Write([]byte(denial.body))
				})
				if err := executeProjectTransport(t, apiClient, "signature", command.args); err == nil {
					t.Fatal("a denied command must return an error")
				}
				if calls.Load() != 1 {
					t.Fatalf("HTTP calls = %d, want 1 without retry", calls.Load())
				}
			})
		}
	}
}

func TestSignatureCommandsRefuseBadInputAndHumanSessionsBeforeSending(t *testing.T) {
	const emptyGUID = "00000000-0000-0000-0000-000000000000"
	for name, scenario := range map[string]struct {
		mode    string
		args    []string
		message string
	}{
		"request needs a signer":       {"apikey", []string{"request", signatureWorkorderGUID}, "signer-guid"},
		"request rejects empty signer": {"apikey", []string{"request", signatureWorkorderGUID, "--signer-guid", emptyGUID}, "signer-guid"},
		"request rejects integer id":   {"apikey", []string{"request", "42", "--signer-guid", signatureSignerGUID}, "workorder-guid"},
		"status rejects integer id":    {"apikey", []string{"status", "42"}, "workorder-guid"},
		"status rejects extra input":   {"apikey", []string{"status", signatureWorkorderGUID, "extra"}, ""},
		"request refuses email login":  {"login", signatureCommands[0].args, "--api-key-auth"},
		"status refuses email login":   {"login", signatureCommands[1].args, "--api-key-auth"},
	} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			apiClient := projectTransportClient(t, scenario.mode, client.RetryOptions{}, func(http.ResponseWriter, *http.Request) { calls.Add(1) })
			err := executeProjectTransport(t, apiClient, "signature", scenario.args)
			if err == nil || !strings.Contains(err.Error(), scenario.message) {
				t.Fatalf("error = %v, want one naming %q", err, scenario.message)
			}
			if calls.Load() != 0 {
				t.Fatalf("HTTP calls = %d, want none", calls.Load())
			}
		})
	}
}
