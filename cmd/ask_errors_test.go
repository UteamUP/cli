package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	clierrors "github.com/uteamup/cli/internal/errors"
)

func TestAskDeniedAnswersExplainAndPrintNoData(t *testing.T) {
	stop := []string{"weekly", "stop", askSavedID, "--confirm"}
	save := []string{"weekly", "save", "stock.late", "--confirm"}
	for _, v := range []struct {
		name   string
		args   []string
		status int
		body   string
		hint   string
	}{
		{"ask unsupported", []string{"Hver er bestur?"}, 400, `{"code":"unsupported_question_or_period"}`, "stock.late"},
		{"ask denied", []string{"stock.spend"}, 403, "", "Preview access"},
		{"ask unavailable", []string{"stock.late"}, 409, `{"code":"stock_answer_unavailable"}`, "unavailable"},
		{"ask too large", []string{"stock.spend"}, 422, `{"code":"narrow_period"}`, "--from"},
		{"save unsupported", save, 400, `{"code":"unsupported_weekly_question"}`, "moving period"},
		{"save denied", save, 403, "", "API keys cannot subscribe"},
		{"save duplicate", save, 409, `{"code":"weekly_already_saved_or_unavailable"}`, "ut ask weekly list"},
		{"list denied", []string{"weekly", "list"}, 403, "", "Sign in"},
		{"stop denied", stop, 403, "", "Sign in"},
		{"stop unknown", stop, 404, "", "no such weekly answer"},
		{"stop unavailable", stop, 409, `{"code":"weekly_stop_unavailable"}`, "could not be stopped"},
		{"unexplained status", []string{"stock.late"}, 429, "", "429"},
	} {
		t.Run(v.name, func(t *testing.T) {
			calls := 0
			factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(v.status)
				_, _ = io.WriteString(w, v.body)
			})
			var out bytes.Buffer
			format := "table"
			command := newAskCommand(factory, &format)
			command.SilenceUsage, command.SilenceErrors = true, true
			command.SetOut(&out)
			command.SetErr(io.Discard)
			command.SetArgs(v.args)
			err := command.Execute()
			var api *clierrors.APIError
			if !errors.As(err, &api) || api.StatusCode != v.status || api.Body != v.body {
				t.Fatalf("lost API error: %v", err)
			}
			if !strings.Contains(err.Error(), v.hint) {
				t.Errorf("missing %q in %v", v.hint, err)
			}
			if calls != 1 || out.Len() != 0 {
				t.Errorf("calls %d, output %q", calls, out.String())
			}
		})
	}
}

func TestAskLateTableStatesMethodGapsAndNextPage(t *testing.T) {
	const guid = "4f424184-a216-4147-85f9-5d69dc545a88"
	body := `{"maturity":"Preview","metric":"stock.late","timeZone":"Atlantic/Reykjavik",
 "basis":"outstandingQuantityPastExpectedDate","through":"2026-12-31","asOfUtc":"2026-12-31T14:50:00Z",
 "limitedLocations":false,"page":2,"hasMore":false,"orderCount":51,"totals":[],"rows":[],
 "sources":[{"orderNumber":"PO-51","orderGuid":"` + guid + `","path":"/stock/purchase-orders/` + guid + `",
 "orderDate":"2026-12-01","expectedDeliveryDate":"2026-12-30","daysLate":1,"categoryGuids":[]}],
 "gaps":[{"code":"missingDeliveryDate","count":3}]}`
	for question, wants := range map[string][]string{
		"Hvaða pantanir eru of seinar?": {"Seinar innkaupapantanir", "ómóttekið magn", "án afhendingardags", "PO-51", "2026-12-30"},
		"stock.late":                    {"Overdue purchase orders", "still outstanding", "no delivery date", "PO-51", "2026-12-30"},
	} {
		t.Run(question, func(t *testing.T) {
			factory := newJournalImagesTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				var sent map[string]any
				if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || sent["page"] != float64(2) {
					t.Errorf("wrong page request %v %v", sent, err)
				}
				_, _ = io.WriteString(w, body)
			})
			var out bytes.Buffer
			format := "table"
			command := newAskCommand(factory, &format)
			command.SetOut(&out)
			command.SetArgs([]string{question, "--page", "2"})
			if err := command.Execute(); err != nil {
				t.Fatal(err)
			}
			for _, want := range wants {
				if !strings.Contains(out.String(), want) {
					t.Errorf("missing %q in %s", want, out.String())
				}
			}
			if strings.Contains(out.String(), "--page 3") {
				t.Error("offered a page past the end")
			}
		})
	}
}
