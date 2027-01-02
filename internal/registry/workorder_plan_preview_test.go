package registry

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const (
	previewPlanGUID = "11111111-1111-4111-8111-111111111111"
	previewListGUID = "22222222-2222-4222-8222-222222222222"
)

func TestWorkorderCreateFromPlanDryRunOnlyCallsListPreview(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	var requests []string
	var body map[string]any
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"time":{"maturity":"Preview","listMinutes":45,"history":{"matchKind":"planLine",
			"timedJobCount":4,"untimedJobCount":7,"minMinutes":31,"averageMinutes":42,"maxMinutes":63}},
			"checkLists":[{"name":"Pump check"}],"taskLists":[]}`))
	}))
	defer server.Close()
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "isolated-test-token", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, time.Second, true, client.RetryOptions{MaxRetries: 0}, logger), nil
	}
	domain, create := domainAction(t, "workorder", "create")
	for _, format := range []string{"json", "table"} {
		requests, body = nil, nil
		out := captureRegistryStdout(t, func() {
			cmd := buildActionCommand(domain, create, factory, logger, &format, nil)
			cmd.SetArgs([]string{"--from-plan", previewPlanGUID, "--dry-run", "--check-list-guids", previewListGUID})
			if err := cmd.Execute(); err != nil {
				t.Errorf("%s: %v", format, err)
			}
		})
		if !reflect.DeepEqual(requests, []string{"POST /api/workorder/list-preview"}) {
			t.Fatalf("%s: requests = %v", format, requests)
		}
		want := map[string]any{"planItemGuid": previewPlanGUID, "checkListGuids": []any{previewListGUID}}
		if !reflect.DeepEqual(body, want) {
			t.Fatalf("%s: body = %v, want %v", format, body, want)
		}
		for _, text := range []string{"listMinutes", "45", "planLine", "untimedJobCount", "7", "averageMinutes", "42", "Pump check"} {
			if !strings.Contains(out, text) {
				t.Errorf("%s output is missing %q:\n%s", format, text, out)
			}
		}
	}
}

func TestWorkorderCreateRefusesUnsafePlanCombinations(t *testing.T) {
	domain, create := domainAction(t, "workorder", "create")
	normal := []string{"--title", "Pump", "--description", "Inspect", "--entry-review", "review.json", "--idempotency-key", "key"}
	for name, test := range map[string]struct {
		args []string
		want string
	}{
		"plan alone":           {[]string{"--from-plan", previewPlanGUID}, "add --dry-run"},
		"plan on full create":  {append([]string{"--from-plan", previewPlanGUID}, normal...), "add --dry-run"},
		"dry run switched off": {[]string{"--from-plan", previewPlanGUID, "--dry-run=false"}, "add --dry-run"},
		"dry run alone":        {append([]string{"--dry-run"}, normal...), "requires --from-plan"},
		"create field":         {[]string{"--from-plan", previewPlanGUID, "--dry-run", "--title", "Pump"}, "--title cannot be combined"},
		"positional":           {[]string{"--from-plan", previewPlanGUID, "--dry-run", "extra"}, "no positional"},
		"invalid guid":         {[]string{"--from-plan", "42", "--dry-run"}, "must be a non-empty GUID"},
		"blank guid":           {[]string{"--from-plan", "", "--dry-run"}, "must be a non-empty GUID"},
		"empty guid":           {[]string{"--from-plan", emptyUUIDValue, "--dry-run"}, "must be a non-empty GUID"},
		"plain create":         {nil, "required flag(s)"},
	} {
		t.Run(name, func(t *testing.T) {
			format := "json"
			cmd := buildActionCommand(domain, create, func() (*client.APIClient, error) {
				t.Error("refused command must not reach the API")
				return nil, nil
			}, logging.New(logging.LevelError), &format, nil)
			cmd.SilenceUsage, cmd.SilenceErrors = true, true
			cmd.SetArgs(append([]string{}, test.args...))
			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestPlanPreviewWithholdsDurations(t *testing.T) {
	const figures = `"minMinutes":31,"averageMinutes":42,"maxMinutes":63,"durationMinutes":[31,42,63]`
	for name, test := range map[string]struct {
		history string
		kind    any
		shown   bool
	}{
		"three timed":   {`"matchKind":1,"timedJobCount":3,"untimedJobCount":2,`, "planLine", true},
		"two timed":     {`"matchKind":2,"timedJobCount":2,"untimedJobCount":2,`, "templateAsset", false},
		"hidden":        {`"matchKind":3,"timedJobCount":9,"hiddenReason":"permission",`, "template", false},
		"unknown count": {`"matchKind":4,`, "lists", false},
		"asset type":    {`"matchKind":5,"timedJobCount":3,`, "assetType", true},
		"named":         {`"matchKind":"lists","timedJobCount":3,`, "lists", true},
	} {
		t.Run(name, func(t *testing.T) {
			raw := json.RawMessage(`{"time":{"listMinutes":45,"history":{` + test.history + figures + `}}}`)
			for _, table := range []bool{false, true} {
				shaped, err := shapePlanPreview(raw, table)
				if err != nil {
					t.Fatal(err)
				}
				var got map[string]any
				if err := json.Unmarshal(shaped, &got); err != nil {
					t.Fatal(err)
				}
				if !table {
					got = got["time"].(map[string]any)["history"].(map[string]any)
				}
				if got["matchKind"] != test.kind {
					t.Errorf("matchKind = %v, want %v", got["matchKind"], test.kind)
				}
				for _, field := range []string{"minMinutes", "averageMinutes", "maxMinutes"} {
					if _, shown := got[field]; shown != test.shown {
						t.Errorf("table=%v %s shown = %v, want %v", table, field, shown, test.shown)
					}
				}
				if _, shown := got["durationMinutes"]; shown && !test.shown {
					t.Error("individual durations must be withheld too")
				}
			}
		})
	}
	if shaped, err := shapePlanPreview(json.RawMessage(`{"time":null,"checkLists":[],"taskLists":[]}`), true); err != nil || !strings.Contains(string(shaped), "not available") {
		t.Fatalf("missing time = %s, %v", shaped, err)
	}
}

// The definition is checked when a command runs, so a refusal here would stop every create.
func TestWorkorderCreateDefinitionAllowsThePlanPreviewFlag(t *testing.T) {
	_, create := domainAction(t, "workorder", "create")
	if err := validateActionDefinition(create); err != nil {
		t.Fatalf("workorder create cannot run: %v", err)
	}
	other := create
	other.Flags = []FlagDef{{Name: "other", Type: "non-empty-uuid", LocalOnly: true}}
	if err := validateActionDefinition(other); err == nil {
		t.Error("another local-only flag that is not a boolean was accepted")
	}
}
