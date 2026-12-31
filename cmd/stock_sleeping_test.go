package cmd

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/auth"
)

const (
	sleepingItem = "11111111-1111-4111-8111-111111111111"
	sleepingBase = `"stockItemGuid":"` + sleepingItem + `","name":"Old \u001b[31mpump","stockName":"Main","quantity":3.000,"unitCode":"pcs"`
	sleepingPage = `{"months":24,"computedAt":"2026-12-31T02:00:00Z","totals":[{"currencyCode":"ISK","value":1200.50,"itemCount":1},{"currencyCode":"EUR","value":70.00,"itemCount":1}],
		"totalItems":4,"unpricedItems":2,"page":1,"pageSize":3,"items":[
		{` + sleepingBase + `,"totalValue":1200.50,"currencyCode":"ISK","valueStatus":"Known","sleepingSince":"2023-01-05T00:00:00Z","suggestedAction":"Sell","suggestionReason":"machine_retired","proposal":{"decision":"Sell","status":"Proposed"}},
		{"stockItemGuid":"b","name":"Belt","stockName":"Main","quantity":1,"totalValue":null,"currencyCode":null,"valueStatus":"Missing","sleepingSince":"2022-01-05T00:00:00Z","isCritical":true,"suggestedAction":"Keep","suggestionReason":"critical_machine"},
		{"stockItemGuid":"c","name":"Seal","stockName":"Main","quantity":1,"totalValue":null,"valueStatus":"MixedCurrencies","sleepingSince":"2022-01-05T00:00:00Z","suggestedAction":"Review","suggestionReason":"brand_new_code"}]}`
)

type sleepingRun struct {
	status     int
	body       string
	method     string // AuthMethod of the saved session
	atTerminal bool
	input      string
	format     string

	calls    []string
	sent     map[string]any
	out, err string
}

func (r *sleepingRun) run(t *testing.T, args ...string) error {
	t.Helper()
	factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, req *http.Request) {
		r.calls = append(r.calls, req.Method+" "+req.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		if req.Method == http.MethodGet && strings.HasSuffix(req.URL.Path, sleepingItem) {
			_, _ = w.Write([]byte(`{"item":{` + sleepingBase + `,"valueStatus":"Missing"}}`))
			return
		}
		if req.Method == http.MethodPost {
			decoder := json.NewDecoder(req.Body)
			decoder.UseNumber()
			if err := decoder.Decode(&r.sent); err != nil && err != io.EOF {
				t.Errorf("request body: %v", err)
			}
		}
		if r.status != 0 {
			w.WriteHeader(r.status)
		}
		_, _ = w.Write([]byte(r.body))
	})
	if r.method != "" {
		token, err := auth.LoadToken()
		if err != nil {
			t.Fatal(err)
		}
		token.AuthMethod = r.method
		if err := auth.SaveToken(token); err != nil {
			t.Fatal(err)
		}
	}
	if r.format == "" {
		r.format = "table"
	}
	root := &cobra.Command{Use: "stock", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newStockSleepingCmds(factory, &r.format,
		func(*cobra.Command) bool { return r.atTerminal })...)
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetIn(strings.NewReader(r.input))
	root.SetArgs(args)
	var err error
	printed := captureStdout(t, func() { err = root.Execute() })
	r.out, r.err = out.String()+printed, errOut.String()
	return err
}

func sleepingWants(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("text lacks %q:\n%s", want, text)
		}
	}
}

func TestStockSleepingShowsAmountsPerCurrencyAndMissingPrices(t *testing.T) {
	r := &sleepingRun{body: sleepingPage}
	if err := r.run(t, "sleeping", "--months", "24", "--action", "writeoff", "--currency", "isk"); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || r.calls[0] != "GET /api/stock/sleeping?action=WriteOff&currency=ISK&months=24&page=1&pageSize=50&state=open" {
		t.Fatalf("calls = %v", r.calls)
	}
	sleepingWants(t, r.out, "1200.5 ISK in 1 items", "70 EUR in 1 items", "Price missing for 2 items", "3 pcs",
		"its machine is retired", "Sell proposed", "brand_new_code", "2023-01-05", "--page 2", sleepingItem)
	for _, line := range strings.Split(r.out, "\n") {
		if strings.HasPrefix(line, "Belt") && (!strings.Contains(line, "price missing") || !strings.Contains(line, "yes")) {
			t.Errorf("unpriced critical row = %q", line)
		}
		if strings.HasPrefix(line, "Seal") && !strings.Contains(line, "mixed currencies") {
			t.Errorf("mixed row = %q", line)
		}
	}
	if strings.Contains(r.out, "1270") || strings.Contains(r.out, "\x1b") {
		t.Errorf("output adds currencies or keeps control characters:\n%s", r.out)
	}
}

func TestStockSleepingEmptyStates(t *testing.T) {
	r := &sleepingRun{body: `{"months":24,"computedAt":null,"totals":[],"totalItems":0,"page":1,"pageSize":50,"items":[]}`}
	if err := r.run(t, "sleeping"); err != nil || !strings.Contains(r.out, "has not been calculated yet") {
		t.Errorf("before the first run: %v %q", err, r.out)
	}
	r = &sleepingRun{body: `{"months":24,"computedAt":"2026-12-31T02:00:00Z","totals":[],"totalItems":0,"page":1,"pageSize":50,"items":[]}`}
	if err := r.run(t, "sleeping"); err != nil || !strings.Contains(r.out, "No matching stock") {
		t.Errorf("nothing idle: %v %q", err, r.out)
	}
}

func TestStockSleepingJSONKeepsMissingPriceAsNull(t *testing.T) {
	r := &sleepingRun{body: sleepingPage, format: "json"}
	if err := r.run(t, "sleeping"); err != nil {
		t.Fatal(err)
	}
	var list struct{ Items []map[string]any }
	if err := json.Unmarshal([]byte(r.out), &list); err != nil {
		t.Fatalf("%v: %s", err, r.out)
	}
	if value, present := list.Items[1]["totalValue"]; !present || value != nil {
		t.Errorf("missing price = %v, present %v", value, present)
	}
}

func TestStockKeepAndSellWithAPIKeyLeaveProposals(t *testing.T) {
	r := &sleepingRun{body: `{` + sleepingBase + `,"decision":null,"proposal":{"decision":"Keep","status":"Proposed"}}`}
	if err := r.run(t, "keep", sleepingItem, "--reason", " spare ", "--review-after", "2027-12-31"); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || r.calls[0] != "POST /api/stock/sleeping/"+sleepingItem+"/decision" {
		t.Fatalf("calls = %v", r.calls)
	}
	if len(r.sent) != 3 || r.sent["decision"] != "Keep" || r.sent["reason"] != "spare" || r.sent["reviewAfter"] != "2027-12-31T00:00:00Z" {
		t.Errorf("keep body = %v", r.sent)
	}
	sleepingWants(t, r.out, "Proposal only", "Nothing is confirmed")

	sell := `{` + sleepingBase + `,"decision":{"decision":"Keep","status":"Confirmed"},"proposal":{"decision":"Sell","status":"Proposed","price":99.50,"currencyCode":"EUR"}}`
	r = &sleepingRun{body: sell}
	if err := r.run(t, "sell", sleepingItem, "--price", "99.50", "--currency", "eur"); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || !strings.HasSuffix(r.calls[0], "/decision") {
		t.Fatalf("calls = %v", r.calls)
	}
	if len(r.sent) != 3 || r.sent["decision"] != "Sell" || r.sent["price"] != json.Number("99.50") || r.sent["currencyCode"] != "EUR" {
		t.Errorf("sell body = %v", r.sent)
	}
	sleepingWants(t, r.out, "Proposal only", "99.5 EUR per unit", "Nothing is sold or listed", "already decided Keep")

	r = &sleepingRun{body: sell, format: "json"}
	if err := r.run(t, "sell", sleepingItem, "--price", "99.50", "--currency", "EUR"); err != nil || !json.Valid([]byte(r.out)) {
		t.Errorf("JSON output: %v %q", err, r.out)
	}
	sleepingWants(t, r.err, "Nothing is sold or listed")
}

func TestStockKeepSignedInNeedsAPersonAtTheTerminal(t *testing.T) {
	confirmed := `{` + sleepingBase + `,"decision":{"decision":"Keep","status":"Confirmed","reviewAfter":"2027-12-31T00:00:00Z"}}`
	r := &sleepingRun{body: confirmed, method: "login", input: "y\n"}
	if err := r.run(t, "keep", sleepingItem); err == nil || len(r.calls) != 0 {
		t.Errorf("without a terminal: err %v, calls %v", err, r.calls)
	}
	r = &sleepingRun{body: confirmed, method: "login", atTerminal: true, input: "\n"}
	if err := r.run(t, "keep", sleepingItem); err == nil || r.sent != nil {
		t.Errorf("without a yes: err %v, sent %v", err, r.sent)
	}
	r = &sleepingRun{body: confirmed, method: "login", atTerminal: true, input: "y\n"}
	if err := r.run(t, "keep", sleepingItem); err != nil || len(r.calls) != 2 {
		t.Fatalf("with a yes: err %v, calls %v", err, r.calls)
	}
	sleepingWants(t, r.err, "Keep Old", "price missing")
	sleepingWants(t, r.out, "Confirmed: keep", "2027-12-31")
}

func TestStockSellSignedInSendsNothing(t *testing.T) {
	r := &sleepingRun{method: "login", atTerminal: true, input: "y\n"}
	err := r.run(t, "sell", sleepingItem, "--price", "10", "--currency", "ISK")
	if err == nil || len(r.calls) != 0 {
		t.Fatalf("err %v, calls %v", err, r.calls)
	}
	sleepingWants(t, err.Error(), "/stock/sleeping", "Nothing was sent or sold")
}

func TestStockSleepingRefusals(t *testing.T) {
	for _, test := range []struct {
		status     int
		body, want string
	}{
		{409, `{"code":"critical_machine","error":"no"}`, "critical machine needs this part"},
		{409, `{"code":"no_stock","error":"no"}`, "Nothing is left"},
		{409, `{"code":"later_code","error":"no"}`, "later_code"},
		{403, ``, "Stock.Update"},
		{404, ``, "not found"},
		{502, `bad gateway`, "not known whether this was recorded"},
		{400, `{"error":"A proposed sale needs a price."}`, "needs a price"},
		// The answer names another decision, so nothing may be claimed.
		{200, `{` + sleepingBase + `,"decision":{"decision":"Keep","status":"Confirmed"}}`, "did not show what was recorded"},
	} {
		r := &sleepingRun{status: test.status, body: test.body}
		err := r.run(t, "sell", sleepingItem, "--price", "10", "--currency", "ISK")
		if err == nil || !strings.Contains(err.Error(), test.want) || r.out != "" {
			t.Errorf("%d %s: err %v, out %q", test.status, test.body, err, r.out)
		}
	}
}

func TestStockSleepingRejectsBadInputBeforeSending(t *testing.T) {
	for _, args := range [][]string{
		{"sleeping", "--months", "0"}, {"sleeping", "--months", "241"}, {"sleeping", "--page-size", "101"},
		{"sleeping", "--state", "closed"}, {"sleeping", "--action", "Burn"}, {"sleeping", "--currency", "kr"},
		{"sleeping", "--stock-guid", "7"},
		{"keep"}, {"keep", "7"}, {"keep", sleepingItem, "--review-after", "31.12.2027"},
		{"keep", sleepingItem, "--reason", strings.Repeat("a", 501)},
		{"sell", sleepingItem}, {"sell", sleepingItem, "--price", "10"},
		{"sell", sleepingItem, "--price", "0.00", "--currency", "ISK"},
		{"sell", sleepingItem, "--price", "-5", "--currency", "ISK"},
		{"sell", sleepingItem, "--price", "1.500", "--currency", "ISK"},
		{"sell", sleepingItem, "--price", "10,5", "--currency", "ISK"},
	} {
		r := &sleepingRun{body: `{}`}
		if err := r.run(t, args...); err == nil || len(r.calls) != 0 {
			t.Errorf("%v: err %v, calls %v", args, err, r.calls)
		}
	}
}

func TestStockSleepingCommandsAreRegistered(t *testing.T) {
	for _, action := range []string{"sleeping", "keep", "sell"} {
		found, _, err := rootCmd.Find([]string{"stock", action})
		if err != nil || found.Name() != action || found.Long == "" || found.Example == "" {
			t.Errorf("stock %s resolves to %v, err %v", action, found, err)
		}
	}
}
