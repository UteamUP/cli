package registry

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/uteamup/cli/internal/aiprice"
	"github.com/uteamup/cli/internal/auth"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/logging"
)

const paidTestGUID = "11111111-1111-4111-8111-111111111111"

type paidCall struct {
	method, path, accepted string
	query                  string
	body                   map[string]any
}

// runPaid sends one real command. The server answers the price list and cost routes from costs, and
// each paid request with the next of answers.
func runPaid(t *testing.T, stdin string, costs map[string]string, answers []string, status int, domainName string, args ...string) (paid []paidCall, stderr string, err error) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if cost, ok := costs[r.URL.Path]; ok && r.Method == http.MethodGet {
			_, _ = io.WriteString(w, cost)
			return
		}
		call := paidCall{method: r.Method, path: r.URL.Path, accepted: r.URL.Query().Get("acceptedCredits"), query: r.URL.RawQuery}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &call.body)
		paid = append(paid, call)
		if status != 0 {
			w.WriteHeader(status)
		}
		_, _ = io.WriteString(w, answers[min(len(paid), len(answers))-1])
	}))
	t.Cleanup(server.Close)
	if err := auth.SaveToken(&auth.TokenData{APIOrigin: server.URL, AccessToken: "price-token", ExpiresAt: time.Now().Add(time.Hour), TenantGUID: paidTestGUID}); err != nil {
		t.Fatal(err)
	}
	logger := logging.New(logging.LevelError)
	format := "json"
	factory := func() (*client.APIClient, error) {
		return client.NewAPIClient(server.URL, 5*time.Second, true, client.RetryOptions{}, logger), nil
	}
	command := buildDomainCommand(findDomain(domainName), factory, logger, &format, &ExportConfig{})
	command.SilenceErrors, command.SilenceUsage = true, true
	var messages bytes.Buffer
	command.SetErr(&messages)
	command.SetIn(strings.NewReader(stdin))
	command.SetArgs(args)
	err = command.Execute()
	return paid, messages.String(), err
}

func priceListOf(prices string) map[string]string {
	return map[string]string{aiprice.PriceListPath: prices}
}

func requireAIExit(t *testing.T, err error, contains string) {
	t.Helper()
	var failure *aiprice.Error
	if !errors.As(err, &failure) || failure.ExitCode() != 3 || !strings.Contains(err.Error(), contains) || strings.Contains(err.Error(), "\n") {
		t.Fatalf("error = %v, want one line with exit code 3 and %q", err, contains)
	}
}

func TestPaidActionShowsServerPriceAndSendsTheAcceptedCredits(t *testing.T) {
	paid, stderr, err := runPaid(t, "y\n", priceListOf(`{"asset.rca-draft":7}`), []string{`{"answer":"ok"}`}, 0, "insights", "rca-draft", paidTestGUID, "--focus", "why")
	if err != nil || len(paid) != 1 || paid[0].accepted != "7" || paid[0].method != "POST" {
		t.Fatalf("paid = %+v, err = %v", paid, err)
	}
	if _, inBody := paid[0].body["acceptedCredits"]; inBody || paid[0].body["focus"] != "why" {
		t.Fatalf("body = %v", paid[0].body)
	}
	if !strings.Contains(stderr, "up to 7 AI credits") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestPaidActionDoesNotRunWithoutApprovalOrPrice(t *testing.T) {
	for name, test := range map[string]struct{ stdin, prices, message string }{
		"declined":    {"n\n", `{"asset.rca-draft":7}`, "did not approve"},
		"no answer":   {"", `{"asset.rca-draft":7}`, "did not approve"},
		"no price":    {"y\n", `{"other":7}`, "no AI credit price"},
		"broken list": {"y\n", `[]`, "unreadable"},
	} {
		t.Run(name, func(t *testing.T) {
			paid, _, err := runPaid(t, test.stdin, priceListOf(test.prices), []string{`{}`}, 0, "insights", "rca-draft", paidTestGUID, "--focus", "why")
			requireAIExit(t, err, test.message)
			if len(paid) != 0 {
				t.Fatalf("paid request was sent: %+v", paid)
			}
		})
	}
}

func TestChangedPriceIsAskedAgainButNeverPaidByAScript(t *testing.T) {
	answers := []string{`{"creditCost":9,"creditsCharged":0,"quotaBlockedReason":"price_changed"}`, `{"answer":"ok"}`}
	prices := priceListOf(`{"asset.rca-draft":7}`)
	paid, stderr, err := runPaid(t, "y\ny\n", prices, answers, 0, "insights", "rca-draft", paidTestGUID, "--focus", "why")
	if err != nil || len(paid) != 2 || paid[0].accepted != "7" || paid[1].accepted != "9" || !strings.Contains(stderr, "up to 9 AI credits") {
		t.Fatalf("paid = %+v, stderr = %q, err = %v", paid, stderr, err)
	}
	paid, _, err = runPaid(t, "y\nn\n", prices, answers, 0, "insights", "rca-draft", paidTestGUID, "--focus", "why")
	requireAIExit(t, err, "did not approve")
	if len(paid) != 1 {
		t.Fatalf("declined new price was sent: %+v", paid)
	}
	paid, _, err = runPaid(t, "", prices, answers, 0, "insights", "rca-draft", paidTestGUID, "--focus", "why", "--yes")
	requireAIExit(t, err, "9 AI credits")
	if len(paid) != 1 {
		t.Fatalf("--yes paid a price nobody saw: %+v", paid)
	}
}

func TestMissingAIAnswerIsOneClearLineWithItsOwnExitCode(t *testing.T) {
	for name, test := range map[string]struct {
		body    string
		status  int
		message string
	}{
		"failed":         {`{"isSuccess":false,"errorMessage":"AI returned an empty summary"}`, 0, "did not answer"},
		"quota":          {`{"isSuccess":false,"quotaBlockedReason":"QuotaExceeded"}`, 0, "not enough AI credits"},
		"refund pending": {`{"quotaBlockedReason":"refund_pending"}`, 0, "waiting to be refunded"},
		"no pricing":     {`{"quotaBlockedReason":"pricing_unavailable"}`, 0, "not available"},
		"payment":        {`{"error":"ai_quota"}`, 402, "not enough AI credits"},
		"bad gateway":    {`{"error":"ai_failed"}`, 502, "did not answer"},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := runPaid(t, "", priceListOf(`{"shifthandover.summary":5}`), []string{test.body}, test.status, "shift-handover", "generate-summary", paidTestGUID, "--yes")
			requireAIExit(t, err, test.message)
		})
	}
	_, _, err := runPaid(t, "", priceListOf(`{"shifthandover.summary":5}`), []string{`{"message":"Handover not found"}`}, 404, "shift-handover", "generate-summary", paidTestGUID, "--yes")
	var failure *aiprice.Error
	if err == nil || errors.As(err, &failure) {
		t.Fatalf("a missing record is not an AI failure: %v", err)
	}
}

func TestGenerateSummarySendsSaveDraftOnlyWhenGiven(t *testing.T) {
	prices := priceListOf(`{"shifthandover.summary":5}`)
	paid, _, err := runPaid(t, "", prices, []string{`{"isSuccess":true}`}, 0, "shift-handover", "generate-summary", paidTestGUID, "--yes")
	if err != nil || len(paid) != 1 {
		t.Fatalf("paid = %+v, err = %v", paid, err)
	}
	if _, sent := paid[0].body["saveDraft"]; sent {
		t.Fatalf("saveDraft sent without the flag: %v", paid[0].body)
	}
	paid, _, err = runPaid(t, "", prices, []string{`{"isSuccess":true}`}, 0, "shift-handover", "generate-summary", paidTestGUID, "--yes", "--save-draft=false")
	if err != nil || len(paid) != 1 || paid[0].body["saveDraft"] != false {
		t.Fatalf("paid = %+v, err = %v", paid, err)
	}
}

func TestPricesFollowTheRequest(t *testing.T) {
	paid, stderr, err := runPaid(t, "", priceListOf(`{"asset-ai-builder.checklist":3,"asset-ai-builder.operating-specs":4}`), []string{`{}`}, 0,
		"asset-ai-builder", "generate", paidTestGUID, "--kinds", "Checklist,OperatingSpecs", "--yes")
	if err != nil || len(paid) != 1 || paid[0].accepted != "7" {
		t.Fatalf("paid = %+v, stderr = %q, err = %v", paid, stderr, err)
	}
	paid, _, err = runPaid(t, "", priceListOf(`{"translation.ai-language":2}`), []string{`{}`}, 0,
		"language", "translate", "--source-text", "a", "--source-lang", "en", "--target-langs", "is,pl,is", "--yes")
	if err != nil || len(paid) != 1 || paid[0].accepted != "4" {
		t.Fatalf("paid = %+v, err = %v", paid, err)
	}
	paid, _, err = runPaid(t, "", map[string]string{"/api/floorplanscene/location/" + paidTestGUID + "/generate-estimate": `{"totalCredits":30}`}, []string{`{}`}, 0,
		"floorplan-scene", "generate", paidTestGUID, "--yes")
	if err != nil || len(paid) != 1 || paid[0].accepted != "30" {
		t.Fatalf("paid = %+v, err = %v", paid, err)
	}
}

func TestDossierKeepsTheApprovedPriceAsItsCeiling(t *testing.T) {
	options := filepath.Join(t.TempDir(), "options.json")
	if err := os.WriteFile(options, []byte(`{"includeWebResearch":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	paid, _, err := runPaid(t, "", map[string]string{"/api/assetdossier/estimate": `{"credits":42}`}, []string{`{"status":"queued"}`}, 0,
		"asset-dossier", "request", "--subject-guid", paidTestGUID, "--request-guid", paidTestGUID, "--options", options, "--yes")
	if err != nil || len(paid) != 1 {
		t.Fatalf("paid = %+v, err = %v", paid, err)
	}
	sent, _ := paid[0].body["options"].(map[string]any)
	if sent["maxCredits"] != float64(42) || sent["includeWebResearch"] != true {
		t.Fatalf("options = %v", sent)
	}
}

func TestFreeCommandsNeverAsk(t *testing.T) {
	paid, stderr, err := runPaid(t, "", nil, []string{`{}`}, 0, "workforce-ai", "daily-brief", "--regenerate")
	if err != nil || len(paid) != 1 || paid[0].accepted != "" || stderr != "" {
		t.Fatalf("daily brief: paid = %+v, stderr = %q, err = %v", paid, stderr, err)
	}
	paid, stderr, err = runPaid(t, "", nil, []string{`{}`}, 0, "radio", "always-transcribe", "--enabled=false")
	if err != nil || len(paid) != 1 || paid[0].accepted != "" || stderr != "" {
		t.Fatalf("turning transcription off: paid = %+v, stderr = %q, err = %v", paid, stderr, err)
	}
}

func TestProfileLanguage(t *testing.T) {
	paid, _, err := runPaid(t, "", nil, []string{`{"language":"is"}`}, 0, "profile", "language", "is")
	if err != nil || len(paid) != 1 || paid[0].method != "PUT" || paid[0].path != "/api/profile/language" || paid[0].body["language"] != "is" {
		t.Fatalf("request = %+v, err = %v", paid, err)
	}
	if paid, _, err = runPaid(t, "", nil, []string{`{}`}, 0, "profile", "language", "xx"); err == nil || len(paid) != 0 {
		t.Fatalf("unsupported language was sent: %+v, %v", paid, err)
	}
}

// Every paid action must be priced, and no help text may promise a fixed number of credits.
func TestEveryActionThatSpendsCreditsHasAPrice(t *testing.T) {
	spends := regexp.MustCompile(`(?i)\b(uses|spends|charges?|charged)\b.*\bAI[- ](credits|quota)`)
	saysFree := regexp.MustCompile(`(?i)uses no AI credits|does not charge|without charging|refund its credits`)
	fixed := regexp.MustCompile(`(?i)\b[1-9]\d* (AI )?credits\b`)
	registered := map[string]bool{}
	for _, domain := range DefaultRegistry.Domains() {
		for _, action := range domain.Actions {
			key := domain.Name + "/" + action.Name
			registered[key] = true
			_, priced := aiPrices[key]
			if spends.MatchString(action.Description) && !saysFree.MatchString(action.Description) && !priced {
				t.Errorf("%s says it spends AI credits but shows no price: %s", key, action.Description)
			}
			if fixed.MatchString(action.Description) {
				t.Errorf("%s promises a fixed price: %s", key, action.Description)
			}
			for _, flag := range action.Flags {
				if priced && flag.Name == aiprice.YesFlag {
					t.Errorf("%s already declares --yes", key)
				}
			}
		}
	}
	for key, price := range aiPrices {
		if !registered[key] {
			t.Errorf("price for unknown action %s", key)
		}
		if (price.lines == nil) == (price.costPath == "") {
			t.Errorf("%s needs exactly one price source", key)
		}
	}
}
