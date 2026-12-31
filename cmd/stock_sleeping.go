package cmd

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
)

const stockSleepingPath = "/api/stock/sleeping"

var (
	// Three decimals are refused: 1.500 can mean one and a half or fifteen hundred.
	sleepingPrice    = regexp.MustCompile(`^\d{1,9}(\.\d{1,2})?$`)
	sleepingCurrency = regexp.MustCompile(`^[A-Z]{3}$`)
	sleepingActions  = []string{"Keep", "Move", "Return", "Sell", "WriteOff", "Review"}
)

var sleepingReasons = map[string]string{
	"listed_critical":   "listed for sale but a critical machine needs it",
	"unusable":          "damaged, lost or expired",
	"critical_machine":  "a critical machine needs it",
	"short_elsewhere":   "another location is short of it",
	"recent_purchase":   "bought recently",
	"chemical":          "chemical",
	"price_missing":     "price missing",
	"machine_not_rated": "a machine that uses it has no criticality rating",
	"machine_retired":   "its machine is retired",
	"not_moving":        "not moving",
}

var sleepingConflicts = map[string]string{
	"critical_machine": "A critical machine needs this part, so it cannot be sold.",
	"no_stock":         "Nothing is left of this item.",
	"stock_changed":    "The stock changed. Read it again with ut stock sleeping before you retry.",
}

type sleepingDecision struct {
	Decision     string      `json:"decision"`
	Status       string      `json:"status"`
	ReviewAfter  string      `json:"reviewAfter"`
	Price        json.Number `json:"price"`
	CurrencyCode string      `json:"currencyCode"`
}

type sleepingRow struct {
	StockItemGUID    string            `json:"stockItemGuid"`
	Name             string            `json:"name"`
	StockName        string            `json:"stockName"`
	Quantity         json.Number       `json:"quantity"`
	UnitCode         string            `json:"unitCode"`
	TotalValue       json.Number       `json:"totalValue"`
	CurrencyCode     string            `json:"currencyCode"`
	ValueStatus      string            `json:"valueStatus"`
	SleepingSince    string            `json:"sleepingSince"`
	IsCritical       bool              `json:"isCritical"`
	SuggestedAction  string            `json:"suggestedAction"`
	SuggestionReason string            `json:"suggestionReason"`
	TargetStockName  string            `json:"targetStockName"`
	Decision         *sleepingDecision `json:"decision"`
	Proposal         *sleepingDecision `json:"proposal"`
}

type sleepingList struct {
	Months     int     `json:"months"`
	ComputedAt *string `json:"computedAt"`
	Totals     []struct {
		CurrencyCode string      `json:"currencyCode"`
		Value        json.Number `json:"value"`
		ItemCount    int         `json:"itemCount"`
	} `json:"totals"`
	TotalItems    int           `json:"totalItems"`
	UnpricedItems int           `json:"unpricedItems"`
	Page          int           `json:"page"`
	PageSize      int           `json:"pageSize"`
	Items         []sleepingRow `json:"items"`
}

func newStockSleepingCmds(factory func() (*client.APIClient, error), format *string, person func(*cobra.Command) bool) []*cobra.Command {
	return []*cobra.Command{
		newStockSleepingListCmd(factory, format),
		newStockKeepCmd(factory, format, person),
		newStockSellCmd(factory, format),
	}
}

func newStockSleepingListCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var months, page, pageSize int
	var state, action, currency, stock string
	cmd := &cobra.Command{
		Use:   "sleeping",
		Short: "List stock that has not moved for a number of months, highest value first",
		Long: `List stock that has not moved for a number of months, with a suggested next step for each item.

Amounts are shown per currency and are never added together. An item without a usable price is shown
as "price missing" and is not part of any amount. The figures come from the latest night run.`,
		Example: "  ut stock sleeping --months 24\n  ut stock sleeping --action Sell --currency ISK\n  ut stock sleeping --state all -o json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			style, err := sleepingStyle(*format)
			if err != nil {
				return err
			}
			if months < 1 || months > 240 {
				return errors.New("--months must be between 1 and 240")
			}
			if page < 1 || pageSize < 1 || pageSize > 100 {
				return errors.New("--page starts at 1 and --page-size must be between 1 and 100")
			}
			state = strings.ToLower(state)
			if state != "open" && state != "decided" && state != "all" {
				return errors.New("--state must be open, decided or all")
			}
			params := map[string]any{"months": months, "state": state, "page": page, "pageSize": pageSize}
			if action != "" {
				for _, known := range sleepingActions {
					if strings.EqualFold(action, known) {
						params["action"] = known
					}
				}
				if params["action"] == nil {
					return fmt.Errorf("--action must be one of %s", strings.Join(sleepingActions, ", "))
				}
			}
			if currency != "" {
				if params["currency"], err = sleepingCurrencyCode(currency); err != nil {
					return err
				}
			}
			if stock != "" {
				if !validPublicGUID(stock) {
					return errors.New("--stock-guid must be a stock location GUID")
				}
				params["stockGuid"] = stock
			}
			api, err := factory()
			if err != nil {
				return err
			}
			data, err := api.CallREST(cmd.Context(), http.MethodGet, stockSleepingPath, params, nil, "stock.sleeping")
			if err != nil {
				return explainSleeping(err, "Stock.View")
			}
			var list sleepingList
			if err := json.Unmarshal(data, &list); err != nil || list.Items == nil {
				return errors.New("the server sent an idle stock list that could not be read")
			}
			if style != "table" {
				return output.Print(output.ParseFormat(style), data)
			}
			return printSleepingList(cmd.OutOrStdout(), list)
		},
	}
	flags := cmd.Flags()
	flags.IntVar(&months, "months", 24, "Months without movement (1-240)")
	flags.StringVar(&state, "state", "open", "open (nobody has decided), decided or all")
	flags.StringVar(&action, "action", "", "Only this suggested step: "+strings.Join(sleepingActions, ", "))
	flags.StringVar(&currency, "currency", "", "Only items priced in this currency, for example ISK")
	flags.StringVar(&stock, "stock-guid", "", "Only this stock location")
	flags.IntVar(&page, "page", 1, "Page number")
	flags.IntVar(&pageSize, "page-size", 50, "Items per page (1-100)")
	return cmd
}

func newStockKeepCmd(factory func() (*client.APIClient, error), format *string, atTerminal func(*cobra.Command) bool) *cobra.Command {
	var reason, reviewAfter string
	cmd := &cobra.Command{
		Use:   "keep <itemGuid>",
		Short: "Keep an idle stock item. An API key only leaves a proposal",
		Long: `Decide to keep an idle stock item, so it is not asked about again until the review date.

With an API key this only leaves a proposal that a person confirms in UteamUP. A signed-in person
confirms the decision here, in a terminal. No stock is moved.`,
		Example: "  ut stock keep <itemGuid> --reason \"Spare for the old press\" --review-after 2027-12-31",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := sleepingStyle(*format)
			if err != nil {
				return err
			}
			body, err := sleepingRequest("Keep", args[0], reason)
			if err != nil {
				return err
			}
			if reviewAfter != "" {
				if _, err := time.Parse(time.DateOnly, reviewAfter); err != nil {
					return errors.New("--review-after must be a date such as 2027-12-31")
				}
				body["reviewAfter"] = reviewAfter + "T00:00:00Z"
			}
			api, err := factory()
			if err != nil {
				return err
			}
			signedIn, apiKey, err := api.SessionPrincipal()
			if err != nil {
				return err
			}
			// The server records a signed-in decision as confirmed, so a script or assistant must not send it.
			if !apiKey {
				if !signedIn || !atTerminal(cmd) {
					return errors.New("a signed-in decision must be confirmed by a person in a terminal. Nothing was recorded")
				}
				if err := confirmKeep(cmd, api, args[0]); err != nil {
					return err
				}
			}
			return sendSleepingDecision(cmd, api, style, args[0], body)
		},
	}
	cmd.Flags().StringVar(&reason, "reason", "", "Short reason, up to 500 characters")
	cmd.Flags().StringVar(&reviewAfter, "review-after", "", "Ask about the item again after this date (default 12 months)")
	return cmd
}

func newStockSellCmd(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	var reason, price, currency string
	cmd := &cobra.Command{
		Use:   "sell <itemGuid>",
		Short: "Propose selling an idle stock item. This never sells anything",
		Long: `Leave a proposal to sell an idle stock item, with an API key. This never sells or lists anything.

The sale itself needs a signed-in person who has counted the item. Do that on the idle stock page
in the UteamUP web app (/stock/sleeping). A part for a critical machine cannot be sold.`,
		Example: "  ut stock sell <itemGuid> --price 12500 --currency ISK --reason \"Machine is retired\"",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			style, err := sleepingStyle(*format)
			if err != nil {
				return err
			}
			body, err := sleepingRequest("Sell", args[0], reason)
			if err != nil {
				return err
			}
			if !sleepingPrice.MatchString(price) || strings.Trim(price, "0.") == "" {
				return errors.New("--price must be the asking price per unit, above 0 with at most two decimals, for example 12500 or 99.50")
			}
			// Leading zeros are not valid in a JSON number.
			if price = strings.TrimLeft(price, "0"); strings.HasPrefix(price, ".") {
				price = "0" + price
			}
			body["price"] = json.Number(price)
			if body["currencyCode"], err = sleepingCurrencyCode(currency); err != nil {
				return err
			}
			api, err := factory()
			if err != nil {
				return err
			}
			_, apiKey, err := api.SessionPrincipal()
			if err != nil {
				return err
			}
			if !apiKey {
				return errors.New("a signed-in person sells an item on the idle stock page in the web app (/stock/sleeping), after counting it. This command only leaves a proposal with an API key. Nothing was sent or sold")
			}
			return sendSleepingDecision(cmd, api, style, args[0], body)
		},
	}
	cmd.Flags().StringVar(&price, "price", "", "Asking price per unit, for example 12500 or 99.50")
	cmd.Flags().StringVar(&currency, "currency", "", "Currency of the price, for example ISK")
	cmd.Flags().StringVar(&reason, "reason", "", "Short reason, up to 500 characters")
	_ = cmd.MarkFlagRequired("price")
	_ = cmd.MarkFlagRequired("currency")
	return cmd
}

func sleepingStyle(format string) (string, error) {
	style := strings.ToLower(format)
	switch style {
	case "table", "json", "yaml", "yml":
		return style, nil
	}
	return "", errors.New("choose table, json or yaml for idle stock")
}

func sleepingCurrencyCode(value string) (string, error) {
	code := strings.ToUpper(strings.TrimSpace(value))
	if !sleepingCurrency.MatchString(code) {
		return "", errors.New("--currency must be a three-letter code such as ISK or EUR")
	}
	return code, nil
}

func sleepingRequest(decision, item, reason string) (map[string]any, error) {
	if !validPublicGUID(item) {
		return nil, errors.New("use the item GUID shown by ut stock sleeping")
	}
	reason = strings.TrimSpace(reason)
	if !utf8.ValidString(reason) || flowTextLength(reason) > 500 {
		return nil, errors.New("--reason can be up to 500 characters")
	}
	body := map[string]any{"decision": decision}
	if reason != "" {
		body["reason"] = reason
	}
	return body, nil
}

func confirmKeep(cmd *cobra.Command, api *client.APIClient, item string) error {
	data, err := api.CallREST(cmd.Context(), http.MethodGet, stockSleepingPath+"/"+item, nil, nil, "stock.sleeping.get")
	if err != nil {
		return explainSleeping(err, "Stock.View")
	}
	var detail struct {
		Item sleepingRow `json:"item"`
	}
	if json.Unmarshal(data, &detail) != nil || !strings.EqualFold(detail.Item.StockItemGUID, item) {
		return errors.New("the item could not be read. Nothing was recorded")
	}
	row := detail.Item
	_, _ = fmt.Fprintf(cmd.ErrOrStderr(), "Keep %s, %s in %s, %s? [y/N] ",
		plainTableText(row.Name), row.amount(), plainTableText(row.StockName), row.value())
	answer, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes", "j", "já":
		return nil
	}
	return errors.New("cancelled. Nothing was recorded")
}

func sendSleepingDecision(cmd *cobra.Command, api *client.APIClient, style, item string, body map[string]any) error {
	decision, _ := body["decision"].(string)
	data, err := api.CallREST(cmd.Context(), http.MethodPost, stockSleepingPath+"/"+item+"/decision", body, nil, "stock.sleeping.decision")
	if err != nil {
		if client.IsRetryable(err) && deskStatus(err) != http.StatusTooManyRequests {
			return &deskError{"no clear answer arrived, so it is not known whether this was recorded. It is safe to run the same command again", err}
		}
		return explainSleeping(err, "Stock.Update")
	}
	var row sleepingRow
	unclear := errors.New("the server did not show what was recorded. Check it with ut stock sleeping --state all before you retry")
	if json.Unmarshal(data, &row) != nil || !strings.EqualFold(row.StockItemGUID, item) {
		return unclear
	}
	// Report what the server recorded, not what was asked for.
	var message string
	switch {
	case row.Proposal != nil && row.Proposal.Decision == decision && row.Proposal.Status == "Proposed":
		if decision == "Sell" {
			message = fmt.Sprintf("Proposal only: sell %s for %s %s per unit.\nNothing is sold or listed. A signed-in person must count the item and sell it on the idle stock page in the web app.",
				plainTableText(row.Name), sleepingNumber(row.Proposal.Price), plainTableText(row.Proposal.CurrencyCode))
		} else {
			message = fmt.Sprintf("Proposal only: keep %s.\nNothing is confirmed until a signed-in person confirms it in UteamUP.", plainTableText(row.Name))
		}
		if row.Decision != nil {
			message += fmt.Sprintf("\nA person has already decided %s for this item. That decision still applies.", plainTableText(row.Decision.Decision))
		}
	case decision == "Keep" && row.Decision != nil && row.Decision.Decision == "Keep" && row.Decision.Status == "Confirmed":
		message = fmt.Sprintf("Confirmed: keep %s.", plainTableText(row.Name))
		if row.Decision.ReviewAfter != "" {
			message += " You are asked again after " + sleepingDate(row.Decision.ReviewAfter) + "."
		}
	default:
		return unclear
	}
	if style == "table" {
		_, err = fmt.Fprintln(cmd.OutOrStdout(), message)
		return err
	}
	_, _ = fmt.Fprintln(cmd.ErrOrStderr(), message)
	return output.Print(output.ParseFormat(style), data)
}

func explainSleeping(err error, permission string) error {
	message := ""
	switch deskStatus(err) {
	case http.StatusForbidden:
		message = "you do not have access to this. " + permission + " is needed"
	case http.StatusNotFound:
		message = "the item was not found, or this server does not have idle stock yet"
	case http.StatusConflict:
		var api *clierrors.APIError
		var body struct {
			Code string `json:"code"`
		}
		if errors.As(err, &api) && json.Unmarshal([]byte(api.Body), &body) == nil {
			message = sleepingConflicts[body.Code]
		}
	case http.StatusBadRequest:
		if reason := deskReason(err); reason != "" {
			message = "the server did not accept the request: " + reason
		}
	}
	if message == "" {
		return err
	}
	return &deskError{message, err}
}

func (r sleepingRow) amount() string {
	return strings.TrimSpace(sleepingNumber(r.Quantity) + " " + plainTableText(r.UnitCode))
}

// value never turns a missing price into zero.
func (r sleepingRow) value() string {
	if r.ValueStatus == "MixedCurrencies" {
		return "mixed currencies"
	}
	if r.ValueStatus != "Known" || r.TotalValue == "" || r.CurrencyCode == "" {
		return "price missing"
	}
	return sleepingNumber(r.TotalValue) + " " + plainTableText(r.CurrencyCode)
}

func (r sleepingRow) next() string {
	text := plainTableText(r.SuggestedAction)
	if r.TargetStockName != "" {
		text += " to " + plainTableText(r.TargetStockName)
	}
	reason := sleepingReasons[r.SuggestionReason]
	if reason == "" {
		reason = plainTableText(r.SuggestionReason)
	}
	if reason != "" {
		text += " (" + reason + ")"
	}
	return text
}

func (r sleepingRow) decided() string {
	var parts []string
	if r.Decision != nil {
		parts = append(parts, plainTableText(r.Decision.Decision))
	}
	if r.Proposal != nil {
		parts = append(parts, plainTableText(r.Proposal.Decision)+" proposed")
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, ", ")
}

func printSleepingList(out io.Writer, list sleepingList) error {
	if list.ComputedAt == nil {
		_, err := fmt.Fprintln(out, "Idle stock has not been calculated yet. It is calculated every night.")
		return err
	}
	if list.TotalItems == 0 {
		_, err := fmt.Fprintf(out, "No matching stock has been idle for %d months or more. Calculated %s.\n", list.Months, sleepingDate(*list.ComputedAt))
		return err
	}
	fmt.Fprintf(out, "Idle for %d months or more: %d items. Calculated %s.\n", list.Months, list.TotalItems, sleepingDate(*list.ComputedAt))
	for _, total := range list.Totals {
		fmt.Fprintf(out, "  %s %s in %d items\n", sleepingNumber(total.Value), plainTableText(total.CurrencyCode), total.ItemCount)
	}
	if list.UnpricedItems > 0 {
		fmt.Fprintf(out, "  Price missing for %d items. They are not part of the amounts.\n", list.UnpricedItems)
	}
	if len(list.Items) == 0 {
		_, err := fmt.Fprintf(out, "\nPage %d has no items.\n", list.Page)
		return err
	}
	fmt.Fprintln(out)
	w := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "Item\tLocation\tQuantity\tValue\tIdle since\tCritical\tSuggested step\tDecision\tItem GUID")
	for _, row := range list.Items {
		critical := "no"
		if row.IsCritical {
			critical = "yes"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", plainTableText(row.Name), plainTableText(row.StockName),
			row.amount(), row.value(), sleepingDate(row.SleepingSince), critical, row.next(), row.decided(), plainTableText(row.StockItemGUID))
	}
	if err := w.Flush(); err != nil {
		return err
	}
	if list.Page*list.PageSize < list.TotalItems {
		_, err := fmt.Fprintf(out, "\nMore items: --page %d\n", list.Page+1)
		return err
	}
	return nil
}

func sleepingNumber(value json.Number) string {
	text := value.String()
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	return text
}

func sleepingDate(value string) string {
	date, _, _ := strings.Cut(value, "T")
	return plainTableText(date)
}
