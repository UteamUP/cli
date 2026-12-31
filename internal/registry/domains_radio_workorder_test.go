package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	clierrors "github.com/uteamup/cli/internal/errors"
)

const (
	radioDraftTestGUID     = "77777777-7777-4777-8777-777777777777"
	radioRecordingTestGUID = "66666666-6666-4666-8666-666666666666"
	radioAssetTestGUID     = "88888888-8888-4888-8888-888888888888"
)

func TestRadioCallToWorkorderSendsExactlyOneSource(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want map[string]any
	}{
		{"recording", []string{radioRecordingTestGUID}, map[string]any{"recordingGuid": radioRecordingTestGUID}},
		{"transmission", []string{"--transmission", radioRecordingTestGUID}, map[string]any{"transmissionGuid": radioRecordingTestGUID}},
		{"channel guid", []string{"--channel-guid", radioRecordingTestGUID}, map[string]any{"channelGuid": radioRecordingTestGUID}},
		{"spoken channel", []string{"--channel", "rás 2"}, map[string]any{"channel": "rás 2"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests, err := runRadioCommand(t, http.StatusOK, `{"draftGuid":"`+radioDraftTestGUID+`"}`, append([]string{"call-to-workorder"}, tc.args...)...)
			if err != nil {
				t.Fatalf("call-to-workorder: %v", err)
			}
			if len(requests) != 1 {
				t.Fatalf("requests = %d, want one", len(requests))
			}
			request := requests[0]
			if request.method != http.MethodPost || request.path != "/api/radio/workorder-drafts" || len(request.query) != 0 {
				t.Fatalf("request = %s %s?%s", request.method, request.path, request.query.Encode())
			}
			if !reflect.DeepEqual(request.body, tc.want) {
				t.Fatalf("body = %v, want %v", request.body, tc.want)
			}
		})
	}
}

func TestRadioWorkorderDraftCommandsRejectInvalidInputBeforeRequest(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no source", []string{"call-to-workorder"}, "exactly one"},
		{"two flags", []string{"call-to-workorder", "--channel", "2", "--channel-guid", radioRecordingTestGUID}, "exactly one"},
		{"recording and flag", []string{"call-to-workorder", radioRecordingTestGUID, "--channel", "2"}, "exactly one"},
		{"two recordings", []string{"call-to-workorder", radioRecordingTestGUID, radioRecordingTestGUID}, "at most 1"},
		{"blank channel", []string{"call-to-workorder", "--channel", " "}, "--channel"},
		{"long channel", []string{"call-to-workorder", "--channel", strings.Repeat("á", 257)}, "256"},
		{"malformed recording", []string{"call-to-workorder", "recording-1"}, "recordingGuid"},
		{"malformed transmission", []string{"call-to-workorder", "--transmission", "1"}, "--transmission"},
		{"unknown status", []string{"workorder-drafts", "--status", "Merged"}, "--status"},
		{"no answer", []string{"workorder-draft-asset", radioDraftTestGUID, "--revision", "3"}, "exactly one"},
		{"none switched off", []string{"workorder-draft-asset", radioDraftTestGUID, "--revision", "3", "--none=false"}, "exactly one"},
		{"two answers", []string{"workorder-draft-asset", radioDraftTestGUID, "--revision", "3", "--none", "--asset-guid", radioAssetTestGUID}, "exactly one"},
		{"no revision", []string{"workorder-draft-asset", radioDraftTestGUID, "--none"}, "revision"},
		{"no draft", []string{"workorder-draft-asset", "--revision", "3", "--none"}, "draftGuid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests, err := runRadioCommand(t, http.StatusOK, `{}`, tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if len(requests) != 0 {
				t.Fatalf("invalid input reached the API: %+v", requests)
			}
		})
	}
}

func TestRadioWorkorderDraftsListFiltersTravelAsQuery(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want map[string]string
	}{
		{"the API chooses the default status", nil, map[string]string{"skip": "0", "take": "50"}},
		{"every filter", []string{"--status", "All", "--channel-guid", radioAssetTestGUID, "--recording-guid", radioRecordingTestGUID, "--workorder-guid", radioDraftTestGUID, "--skip", "10", "--take", "5"},
			map[string]string{"status": "All", "channelGuid": radioAssetTestGUID, "recordingGuid": radioRecordingTestGUID, "workorderGuid": radioDraftTestGUID, "skip": "10", "take": "5"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests, err := runRadioCommand(t, http.StatusOK, `[]`, append([]string{"workorder-drafts"}, tc.args...)...)
			if err != nil || len(requests) != 1 {
				t.Fatalf("requests = %d, error = %v", len(requests), err)
			}
			request := requests[0]
			got := map[string]string{}
			for name := range request.query {
				got[name] = request.query.Get(name)
			}
			if request.method != http.MethodGet || request.path != "/api/radio/workorder-drafts" || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("request = %s %s %v, want %v", request.method, request.path, got, tc.want)
			}
		})
	}
}

func TestRadioWorkorderDraftAssetSendsTheAnswerWithItsRevision(t *testing.T) {
	for _, tc := range []struct {
		name  string
		args  []string
		asset any
	}{
		{"chosen machine", []string{"--asset-guid", radioAssetTestGUID}, radioAssetTestGUID},
		{"none of them", []string{"--none"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"workorder-draft-asset", radioDraftTestGUID, "--revision", "3"}, tc.args...)
			requests, err := runRadioCommand(t, http.StatusOK, `{}`, args...)
			if err != nil || len(requests) != 1 {
				t.Fatalf("requests = %d, error = %v", len(requests), err)
			}
			request := requests[0]
			if request.method != http.MethodPut || request.path != "/api/radio/workorder-drafts/"+radioDraftTestGUID+"/asset" {
				t.Fatalf("request = %s %s", request.method, request.path)
			}
			if want := (map[string]any{"assetGuid": tc.asset, "revision": float64(3)}); !reflect.DeepEqual(request.body, want) {
				t.Fatalf("body = %v, want %v", request.body, want)
			}
		})
	}

	t.Run("a stale revision is reported", func(t *testing.T) {
		const conflict = `{"code":"RADIO_STATE_CHANGED"}`
		_, err := runRadioCommand(t, http.StatusConflict, conflict, "workorder-draft-asset", radioDraftTestGUID, "--revision", "3", "--none")
		var apiErr *clierrors.APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict || apiErr.Body != conflict {
			t.Fatalf("conflict was not preserved: %v", err)
		}
	})
}

func TestRadioWorkorderDraftNoticeAsksTheQuestionAndNamesTheApprover(t *testing.T) {
	const question = `{"draftGuid":"` + radioDraftTestGUID + `","title":"Pump leaks\u001b[2J","assetQuestion":true,"revision":4,"assetOptions":[{"assetGuid":"` + radioAssetTestGUID + `","name":"Pump 2"}]}`
	const settled = `{"draftGuid":"` + radioRecordingTestGUID + `","title":"Settled","assetQuestion":false,"revision":1,"assetOptions":[]}`
	for _, tool := range []string{radioCallToWorkorderTool, radioWorkorderDraftSetTool, radioWorkorderDraftsTool} {
		result := question
		if tool == radioWorkorderDraftsTool {
			result = "[" + settled + "," + question + "]"
		}
		var out bytes.Buffer
		printRadioWorkorderDraftNotice(&out, Action{ToolName: tool}, json.RawMessage(result))
		text := out.String()
		for _, want := range []string{"Which machine is it?", radioAssetTestGUID + "  Pump 2", "workorder-draft-asset " + radioDraftTestGUID + " --revision 4", "--none", radioDraftApprovalNotice} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: notice lacks %q:\n%s", tool, want, text)
			}
		}
		if strings.Contains(text, "\x1b") || strings.Contains(text, "Settled") {
			t.Errorf("%s: notice printed control characters or a settled draft:\n%q", tool, text)
		}
	}

	var out bytes.Buffer
	printRadioWorkorderDraftNotice(&out, Action{ToolName: radioCallToWorkorderTool}, json.RawMessage(settled))
	if out.String() != radioDraftApprovalNotice+"\n" {
		t.Errorf("settled draft notice = %q", out.String())
	}
	out.Reset()
	printRadioWorkorderDraftNotice(&out, Action{ToolName: "UteamupRadioRecordingGet"}, json.RawMessage(question))
	if out.Len() != 0 {
		t.Errorf("another command printed a draft notice: %q", out.String())
	}
}

func TestRadioWorkorderDraftToolsAndNoDecisionCommand(t *testing.T) {
	want := map[string]string{
		"call-to-workorder":     "uteamup_radio_call_to_workorder",
		"workorder-drafts":      "uteamup_radio_workorder_drafts_list",
		"workorder-draft-asset": "uteamup_radio_workorder_draft_asset_set",
	}
	for _, action := range findDomain("radio").Actions {
		if tool, ok := want[action.Name]; ok {
			if got := mcpToolName(action.ToolName); got != tool {
				t.Errorf("%s tool = %s, want %s", action.Name, got, tool)
			}
			delete(want, action.Name)
		}
		for _, decision := range []string{"approve", "reject"} {
			if strings.Contains(action.Name, decision) || strings.Contains(action.RESTPath, decision) {
				t.Errorf("%s decides on a draft; only a person in the app may", action.Name)
			}
		}
	}
	if len(want) != 0 {
		t.Errorf("missing commands: %v", want)
	}
}

func TestRadioPolicyCarriesWorkorderDraftsEnabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "policy.json")
	if err := os.WriteFile(path, []byte(`{"transcriptionEnabled":true,"workorderDraftsEnabled":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	requests, err := runRadioCommand(t, http.StatusOK, `{}`, "policy", "--file", path)
	if err != nil || len(requests) != 1 {
		t.Fatalf("requests = %d, error = %v", len(requests), err)
	}
	want := map[string]any{"transcriptionEnabled": true, "workorderDraftsEnabled": true}
	if requests[0].method != http.MethodPut || requests[0].path != "/api/radio/policy" || !reflect.DeepEqual(requests[0].body, want) {
		t.Fatalf("request = %+v, want the policy body unchanged", requests[0])
	}
}
