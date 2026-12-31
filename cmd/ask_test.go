package cmd

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

const askResponse = `{
 "maturity":"Preview","metric":"stock.spend","timeZone":"Atlantic/Reykjavik",
 "basis":"approvedOrderLinesByOrderDateTaxUnspecified",
 "from":"2026-01-01","through":"2026-12-31","asOfUtc":"2026-12-31T14:50:00Z",
 "limitedLocations":true,"page":1,"hasMore":false,"orderCount":1,
 "totals":[{"currency":"ISK","amount":123456789012345.67,"orderCount":1}],
 "rows":[{"category":" =IMPORTED","currency":"ISK","amount":123456789012345.67,"shareOfCurrency":1,"orderCount":1}],
 "sources":[{"orderNumber":"@order","orderGuid":"4f424184-a216-4147-85f9-5d69dc545a88",
 "path":"/stock/purchase-orders/4f424184-a216-4147-85f9-5d69dc545a88",
 "orderDate":"2026-08-15","includedAmount":123456789012345.67,"currency":"ISK"}],
 "gaps":[{"code":"unpricedLine","count":1}]
}`

func TestAskCommandUsesCompanyClientAndPreservesIcelandic(t *testing.T) {
	question := "Hvaða birgðir kostuðu mest í ár?"
	var gotPath, method string
	var received map[string]any
	factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, method = r.URL.RequestURI(), r.Method
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, askResponse)
	})
	var stdout bytes.Buffer
	format := "table"
	cmd := newAskCommand(factory, &format)
	cmd.SetArgs([]string{question})
	cmd.SetOut(&stdout)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/api/upmateassistant/ask" || method != "POST" || received["question"] != question || received["page"] != float64(1) {
		t.Fatal("invalid request")
	}
	for _, value := range []string{"Preview", "Samþykkt innkaup", "lagerstöðum", "VSK", "123456789012345.67", "100.0%", "Heimildir", "/stock/purchase-orders/", "staðfests verðs"} {
		if !strings.Contains(stdout.String(), value) {
			t.Errorf("missing %q", value)
		}
	}
}

func TestAskCSVIncludesSourcesAndEscapesUserData(t *testing.T) {
	var result purchaseAnswer
	if err := json.Unmarshal([]byte(askResponse), &result); err != nil || !result.matches(1) {
		t.Fatal("bad response")
	}
	var out bytes.Buffer
	if err := result.csv(&out); err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(&out).ReadAll()
	if err != nil || len(records) != 6 || len(records[0]) != 24 {
		t.Fatalf("invalid CSV %v", err)
	}
	if records[3][12] != "' =IMPORTED" || records[3][14] != "123456789012345.67" ||
		records[4][17] != "'@order" || records[5][22] != "unpricedLine" {
		t.Fatal("incorrect, unsafe or rounded cells")
	}
	if askCell("\u200b+1") != "'+1" || strings.Contains(askCell("\x1B[31m"), "\x1B") {
		t.Error("unsafe control characters")
	}
}

func TestAskRejectsInvalidPeriodsAndMismatchedSources(t *testing.T) {
	for _, p := range [][3]string{{"", "", ""}, {"stock.spend", "2026-02-29", ""}, {"stock.spend", "2026-01-01", "2027-01-05"},
		{"stock.late", "", "2026-01-01"}, {"stock.spend", "2026-01-02", "2026-01-01"}} {
		if _, err := askParams(p[0], p[1], p[2], 1); err == nil {
			t.Error("invalid period accepted")
		}
	}
	if _, err := askParams("stock.spend", "2024-01-01", "2024-12-31", 1); err != nil {
		t.Error(err)
	}
	var answer purchaseAnswer
	if err := json.Unmarshal([]byte(askResponse), &answer); err != nil {
		t.Fatal(err)
	}
	if answer.matches(2) {
		t.Fatal("wrong page")
	}
	answer.Sources[0].Path = "/admin/users"
	if answer.matches(1) {
		t.Fatal("accepted a different route")
	}
	answer.Sources = nil
	if answer.matches(1) {
		t.Fatal("silent truncation")
	}
}
