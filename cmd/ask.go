package cmd

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/security"
)

func newAskCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var from, through string
	var page int
	cmd := &cobra.Command{
		Use: "ask <question>", Args: cobra.ExactArgs(1),
		Short:   "Preview approved purchases or overdue stock deliveries with source orders",
		Long:    "Preview. Only predefined measures are supported. Use stock.spend for approved order lines, or stock.late for overdue deliveries. No paid AI call. Use -o csv, -o json, -o yaml or the default table.",
		Example: "  ut ask \"Hvaða birgðir kostuðu mest í ár?\"\n  ut ask stock.spend --from 2026-10-01 --through 2026-10-31 -o csv\n  ut ask stock.late --page 2",
		RunE: func(cmd *cobra.Command, args []string) error {
			params, err := askParams(args[0], from, through, page)
			if err != nil {
				return err
			}
			style := strings.ToLower(*format)
			switch style {
			case "table", "csv", "json", "yaml", "yml":
			default:
				return errors.New("choose table, csv, json or yaml")
			}
			api, err := factory()
			if err != nil {
				return err
			}
			data, err := api.CallRESTJSON(cmd.Context(), "POST", "/api/upmateassistant/ask", params, nil)
			if err != nil {
				return err
			}
			var answer purchaseAnswer
			if err = json.Unmarshal(data, &answer); err != nil || !answer.matches(page) {
				return errors.New("invalid purchase answer from UteamUP")
			}
			switch style {
			case "table":
				return answer.table(cmd.OutOrStdout(), strings.HasPrefix(strings.ToLower(strings.TrimSpace(args[0])), "hvaða "))
			case "csv":
				return answer.csv(cmd.OutOrStdout())
			default:
				return output.Print(output.ParseFormat(style), data)
			}
		},
	}
	cmd.AddCommand(newAskWeeklyCommand(factory, format))
	cmd.Flags().StringVar(&from, "from", "", "First order date for stock.spend (YYYY-MM-DD)")
	cmd.Flags().StringVar(&through, "through", "", "Last order date for stock.spend (YYYY-MM-DD)")
	cmd.Flags().IntVar(&page, "page", 1, "Source order page (50 orders per page). Totals cover every page.")
	return cmd
}

func askParams(question, from, through string, page int) (map[string]any, error) {
	if strings.IndexFunc(question, unicode.IsControl) >= 0 || !utf8.ValidString(question) || strings.TrimSpace(question) == "" ||
		utf8.RuneCountInString(question) > 160 || page < 1 || page > 1000 {
		return nil, errors.New("provide one supported question and a source page from 1 to 1000")
	}
	question = strings.TrimSpace(question)
	params := map[string]any{"question": question, "page": page}
	if (from != "" || through != "") && !strings.EqualFold(question, "stock.spend") {
		return nil, errors.New("use stock.spend with --from or --through")
	}
	for k, v := range map[string]string{"from": from, "through": through} {
		if v == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, v); err != nil {
			return nil, fmt.Errorf("use YYYY-MM-DD for --%s", k)
		}
		params[k] = v
	}
	if from != "" && through != "" {
		start, _ := time.Parse(time.DateOnly, from)
		end, _ := time.Parse(time.DateOnly, through)
		if end.Before(start) || !end.Before(start.AddDate(0, 0, 366)) {
			return nil, errors.New("choose a period of 1 to 366 days")
		}
	}
	return params, nil
}

type purchaseAnswer struct {
	Maturity, Metric, From, Through, TimeZone, AsOfUtc, Basis string
	LimitedLocations, HasMore                                 bool
	Page, OrderCount                                          int
	Totals                                                    []struct {
		Currency   string
		Amount     json.Number
		OrderCount int
	}
	Rows []struct {
		CategoryGuid, Category, Currency string
		Amount, ShareOfCurrency          json.Number
		OrderCount                       int
	}
	Sources []struct {
		OrderGuid, OrderNumber, Path, OrderDate, ExpectedDeliveryDate, Currency string
		IncludedAmount                                                          json.Number
		DaysLate                                                                *int
		CategoryGuids                                                           []string
	}
	Gaps []struct {
		Code  string
		Count int
	}
}

var askOrderID = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func (a purchaseAnswer) matches(page int) bool {
	if a.Maturity != "Preview" || a.Page != page || a.Through == "" || a.TimeZone == "" || a.AsOfUtc == "" ||
		a.OrderCount < 0 || a.OrderCount > 10000 || page < 1 || page > 1000 || a.HasMore != (page*50 < a.OrderCount) {
		return false
	}
	if a.Metric == "stock.spend" {
		if a.From == "" || a.Basis != "approvedOrderLinesByOrderDateTaxUnspecified" {
			return false
		}
	} else if a.Metric != "stock.late" || a.Basis != "outstandingQuantityPastExpectedDate" || len(a.Rows) > 0 || len(a.Totals) > 0 {
		return false
	}
	if len(a.Sources) != min(50, a.OrderCount-50*(page-1)) {
		return false
	}
	for _, row := range a.Rows {
		share, err := row.ShareOfCurrency.Float64()
		if err != nil || !(share >= 0 && share <= 1) {
			return false
		}
	}
	seen := map[string]bool{}
	for _, source := range a.Sources {
		if !askOrderID.MatchString(source.OrderGuid) || source.OrderGuid == "00000000-0000-0000-0000-000000000000" ||
			source.Path != "/stock/purchase-orders/"+source.OrderGuid || seen[source.OrderGuid] {
			return false
		}
		if a.Metric == "stock.late" && (source.DaysLate == nil || *source.DaysLate <= 0 || source.ExpectedDeliveryDate == "") {
			return false
		}
		seen[source.OrderGuid] = true
	}
	return true
}

func askPlain(value string) string {
	return security.SafeText(strings.Map(func(c rune) rune {
		if unicode.In(c, unicode.Cf) {
			return -1
		}
		return c
	}, value))
}

// Escape untrusted cells even when a spreadsheet trims leading whitespace before formula detection.
func askCell(value string) string {
	clean := askPlain(value)
	trimmed := strings.TrimSpace(clean)
	if trimmed != "" && strings.ContainsAny(string([]rune(trimmed)[0]), "=+-@＝＋－＠") {
		return "'" + clean
	}
	return clean
}

func (a purchaseAnswer) csv(w io.Writer) error {
	out := csv.NewWriter(w)
	if err := out.Write([]string{"kind", "maturity", "metric", "from", "through", "timeZone", "asOfUtc", "limitedLocations", "basis", "orders", "page", "hasMore", "category", "currency", "amount", "shareOfCurrency", "count", "order", "orderDate", "due", "daysLate", "path", "gap", "categoryGuids"}); err != nil {
		return err
	}
	common := []string{a.Maturity, a.Metric, a.From, a.Through, a.TimeZone, a.AsOfUtc, strconv.FormatBool(a.LimitedLocations), a.Basis, strconv.Itoa(a.OrderCount), strconv.Itoa(a.Page), strconv.FormatBool(a.HasMore)}
	row := func(kind string, cells ...string) {
		fields := append([]string{kind}, common...)
		for _, value := range cells {
			fields = append(fields, askCell(value))
		}
		for i := range fields[:len(common)+1] {
			fields[i] = askCell(fields[i])
		}
		for len(fields) < 24 {
			fields = append(fields, "")
		}
		_ = out.Write(fields)
	}
	row("summary")
	for _, t := range a.Totals {
		row("total", "", t.Currency, string(t.Amount), "", strconv.Itoa(t.OrderCount))
	}
	for _, item := range a.Rows {
		row("category", item.Category, item.Currency, string(item.Amount), string(item.ShareOfCurrency), strconv.Itoa(item.OrderCount), "", "", "", "", "", "", item.CategoryGuid)
	}
	for _, source := range a.Sources {
		days := ""
		if source.DaysLate != nil {
			days = strconv.Itoa(*source.DaysLate)
		}
		row("source", "", source.Currency, string(source.IncludedAmount), "", "", source.OrderNumber, source.OrderDate, source.ExpectedDeliveryDate, days, source.Path, "", strings.Join(source.CategoryGuids, " "))
	}
	for _, g := range a.Gaps {
		row("gap", "", "", "", "", strconv.Itoa(g.Count), "", "", "", "", "", g.Code)
	}
	out.Flush()
	return out.Error()
}

func (a purchaseAnswer) table(w io.Writer, icelandic bool) error {
	tr := func(en, is string) string {
		if icelandic {
			return is
		}
		return en
	}
	out := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	line := func(cols ...string) {
		for i := range cols {
			cols[i] = askPlain(cols[i])
		}
		fmt.Fprintln(out, strings.Join(cols, "\t"))
	}
	period := a.Through
	if a.From != "" {
		period = a.From + " – " + a.Through
	}
	title := tr("Overdue purchase orders", "Seinar innkaupapantanir")
	if a.Metric == "stock.spend" {
		title = tr("Approved purchases by category", "Samþykkt innkaup eftir flokki")
	}
	line("Preview", title, period, a.TimeZone)
	line(tr("Orders", "Pantanir"), strconv.Itoa(a.OrderCount), tr("As of", "Miðað við"), a.AsOfUtc)
	if a.LimitedLocations {
		line(tr("Only orders fully within your stock locations.", "Aðeins pantanir sem þú mátt sjá í heild á þínum lagerstöðum."))
	}
	if a.Metric == "stock.spend" {
		line(tr("Recorded order lines by order date. Tax inclusion unknown.", "Skráðar pöntunarlínur eftir pöntunardegi. Óvíst hvort VSK er innifalinn."))
		if len(a.Totals) == 0 {
			line(tr("No priced orders in this period.", "Engar pantanir með þekkt verð á tímabilinu."))
		}
		for _, t := range a.Totals {
			line(tr("Total", "Samtals"), t.Currency, string(t.Amount), strconv.Itoa(t.OrderCount)+" "+tr("orders", "pantanir"))
		}
		if len(a.Rows) > 0 {
			line(tr("Category", "Flokkur"), tr("Currency", "Gjaldmiðill"), tr("Amount", "Fjárhæð"), tr("Orders", "Pantanir"), tr("Share", "Hlutfall"))
		}
		for _, r := range a.Rows {
			category := r.Category
			if strings.TrimSpace(category) == "" {
				category = tr("No visible category", "Enginn sýnilegur flokkur")
			}
			share, _ := r.ShareOfCurrency.Float64()
			line(category, r.Currency, string(r.Amount), strconv.Itoa(r.OrderCount), fmt.Sprintf("%.1f%% %s", share*100, strings.Repeat("█", int(share*24+0.5))))
		}
	}
	gaps := map[string]string{
		"unverifiedApproval":  tr("Orders without verified approval", "Pantanir án staðfests samþykkis"),
		"missingDeliveryDate": tr("Open orders with no delivery date", "Opnar pantanir án afhendingardags"),
		"emptyOrder":          tr("Orders without lines", "Pantanir án lína"),
		"missingCurrency":     tr("Lines with unknown currency", "Línur án þekkts gjaldmiðils"),
		"unpricedLine":        tr("Lines without confirmed prices or quantities", "Línur án staðfests verðs eða magns"),
		"uncategorizedLine":   tr("Lines without a visible category", "Línur án sýnilegs flokks"),
	}
	for _, g := range a.Gaps {
		name := gaps[g.Code]
		if name == "" {
			name = g.Code
		}
		line(name, strconv.Itoa(g.Count))
	}
	if len(a.Sources) > 0 {
		line(tr("Source orders", "Heimildir"), strconv.Itoa(a.Page))
		if a.Metric == "stock.late" {
			line(tr("Order", "Pöntun"), tr("Due", "Afhending"), tr("Days late", "Dagar í seinkun"), tr("Link", "Tengill"))
		} else {
			line(tr("Order", "Pöntun"), tr("Date", "Dagsetning"), tr("Included", "Í samtölu"), tr("Link", "Tengill"))
		}
		for _, s := range a.Sources {
			if s.DaysLate != nil {
				line(s.OrderNumber, s.ExpectedDeliveryDate, strconv.Itoa(*s.DaysLate), s.Path)
			} else {
				amount := "—"
				if s.IncludedAmount != "" {
					amount = string(s.IncludedAmount) + " " + s.Currency
				}
				line(s.OrderNumber, s.OrderDate, amount, s.Path)
			}
		}
	}
	if a.HasMore {
		line(tr("More source orders", "Fleiri heimildir"), "--page "+strconv.Itoa(a.Page+1))
	}
	return out.Flush()
}
