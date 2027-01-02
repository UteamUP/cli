package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/uteamup/cli/internal/security"
)

// The stock previews need their own tables. The generic one shortens long values and drops
// page metadata, which would hide the review value, the next page and email suggestions.

type stockDemandReport struct {
	Months      int           `json:"months"`
	AsOfUtc     string        `json:"asOfUtc"`
	NeedsReview int           `json:"needsReview"`
	Totals      []stockAmount `json:"totals"`
	Review      string        `json:"review"`
	CanDraft    bool          `json:"canDraft"`
	Lines       []struct {
		StockItemGUID string      `json:"stockItemGuid"`
		Name          string      `json:"name"`
		Location      string      `json:"location"`
		StockUnit     string      `json:"stockUnit"`
		Free          json.Number `json:"free"`
		Expected      json.Number `json:"expected"`
		Shortage      json.Number `json:"shortage"`
		NeedByUtc     string      `json:"needByUtc"`
		OrderByUtc    string      `json:"orderByUtc"`
		Causes        []struct {
			Kind      string      `json:"kind"`
			Name      string      `json:"name"`
			NeedByUtc string      `json:"needByUtc"`
			Quantity  json.Number `json:"quantity"`
		} `json:"causes"`
		Purchase *struct {
			Vendor   string      `json:"vendor"`
			Quantity json.Number `json:"quantity"`
			Unit     string      `json:"unit"`
			Amount   json.Number `json:"amount"`
			Currency string      `json:"currency"`
		} `json:"purchase"`
		Transfer *struct {
			From     string      `json:"from"`
			Quantity json.Number `json:"quantity"`
		} `json:"transfer"`
	} `json:"lines"`
}

type stockAmount struct {
	Currency string      `json:"currency"`
	Amount   json.Number `json:"amount"`
}

type stockAnswerPage struct {
	Items []struct {
		OrderGUID   string `json:"orderGuid"`
		OrderNumber string `json:"orderNumber"`
		Expected    string `json:"expected"`
		Answer      struct {
			Decision   string `json:"decision"`
			Date       string `json:"date"`
			ReceivedAt string `json:"receivedAt"`
		} `json:"answer"`
		CheckDelivery bool `json:"checkDelivery"`
	} `json:"items"`
	Before      string `json:"before"`
	Suggestions []struct {
		Number      json.Number `json:"number"`
		Description string      `json:"description"`
		Field       string      `json:"field"`
		Value       string      `json:"value"`
		Sentence    string      `json:"sentence"`
		ReceivedAt  string      `json:"receivedAt"`
	} `json:"suggestions"`
}

type stockDraftReceipt struct {
	Drafts []struct {
		GUID   string `json:"guid"`
		Number string `json:"number"`
		stockAmount
	} `json:"drafts"`
}

// PrintStockDemand shows every shortage and its causes. The review value is printed in full,
// and only when the server says that this person may create drafts.
func PrintStockDemand(format Format, data json.RawMessage) error {
	var report stockDemandReport
	if format != FormatTable || !readStock(data, &report) {
		return Print(format, data)
	}
	fmt.Printf("Preview: stock demand for %d months from %s (UTC)\n\n", report.Months, stockDay(report.AsOfUtc))
	var lines, causes [][]string
	for _, line := range report.Lines {
		source := "no preferred supplier price or transfer"
		amount := ""
		if t := line.Transfer; t != nil {
			source = fmt.Sprintf("transfer %s %s from %s", t.Quantity, line.StockUnit, t.From)
		}
		if p := line.Purchase; p != nil {
			source = fmt.Sprintf("buy %s %s from %s", p.Quantity, p.Unit, p.Vendor)
			amount = p.Amount.String() + " " + p.Currency
		}
		lines = append(lines, []string{line.Name, line.Location, line.Shortage.String() + " " + line.StockUnit,
			line.Free.String(), line.Expected.String(), stockDay(line.OrderByUtc), stockDay(line.NeedByUtc),
			source, amount, line.StockItemGUID})
		for _, c := range line.Causes {
			causes = append(causes, []string{line.Name, line.Location, c.Kind, c.Name,
				c.Quantity.String() + " " + line.StockUnit, stockDay(c.NeedByUtc)})
		}
	}
	if len(lines) == 0 {
		fmt.Println("(no known shortages)")
	} else if err := printStockRows([]string{"PART", "LOCATION", "SHORTAGE", "FREE", "EXPECTED", "ORDER BY",
		"NEED BY", "PROPOSAL", "AMOUNT", "STOCK ITEM GUID"}, lines); err != nil {
		return err
	}
	if len(causes) > 0 {
		fmt.Println("\nWhy:")
		if err := printStockRows([]string{"PART", "LOCATION", "KIND", "SOURCE", "QUANTITY", "NEED BY"}, causes); err != nil {
			return err
		}
	}
	for _, total := range report.Totals {
		fmt.Printf("\nPurchase total: %s %s", total.Amount, stockText(total.Currency))
	}
	if len(report.Totals) > 0 {
		fmt.Println()
	}
	if report.NeedsReview > 0 {
		fmt.Printf("\nMissing evidence: %d. These needs are not covered by the quantities above.\n", report.NeedsReview)
	}
	if report.CanDraft && report.Review != "" {
		fmt.Printf("\nReview: %s\nA buyer can create drafts with demand-drafts, this review value and --months %d. "+
			"Approval and sending are separate.\n", stockText(report.Review), report.Months)
	} else {
		fmt.Println("\nDrafts cannot be created from this result.")
	}
	return nil
}

// PrintStockAnswers always shows the next cursor. A page may be empty while older replies remain,
// because the server leaves out replies to orders that are no longer current.
func PrintStockAnswers(format Format, data json.RawMessage) error {
	var page stockAnswerPage
	if format != FormatTable || !readStock(data, &page) {
		return Print(format, data)
	}
	var rows [][]string
	for _, item := range page.Items {
		rows = append(rows, []string{item.OrderNumber, item.Answer.Decision, item.Answer.Date, item.Expected,
			yesNo(item.CheckDelivery), item.Answer.ReceivedAt, item.OrderGUID})
	}
	if len(rows) == 0 {
		fmt.Println("(no current replies on this page)")
	} else if err := printStockRows([]string{"ORDER", "ANSWER", "SUPPLIER DATE", "EXPECTED", "CHECK DELIVERY",
		"RECEIVED", "ORDER GUID"}, rows); err != nil {
		return err
	}
	if len(page.Suggestions) > 0 {
		rows = nil
		for _, s := range page.Suggestions {
			rows = append(rows, []string{s.Number.String(), s.Description, s.Field, s.Value, s.ReceivedAt, s.Sentence})
		}
		fmt.Println("\nSuggestions from supplier email. A buyer must review them. Nothing has changed on the order:")
		if err := printStockRows([]string{"LINE", "DESCRIPTION", "FIELD", "VALUE", "RECEIVED", "SENTENCE"}, rows); err != nil {
			return err
		}
	}
	if page.Before != "" {
		fmt.Printf("\nMore replies: repeat the command with --before %s\n", stockText(page.Before))
	}
	return nil
}

// PrintStockDrafts lists every draft from one confirmation.
func PrintStockDrafts(format Format, data json.RawMessage) error {
	var receipt stockDraftReceipt
	if format != FormatTable || !readStock(data, &receipt) || len(receipt.Drafts) == 0 {
		return Print(format, data)
	}
	var rows [][]string
	for _, d := range receipt.Drafts {
		rows = append(rows, []string{d.Number, d.Amount.String(), d.Currency, d.GUID})
	}
	if err := printStockRows([]string{"DRAFT", "AMOUNT", "CURRENCY", "GUID"}, rows); err != nil {
		return err
	}
	fmt.Println("\nDrafts only. Nothing has been approved or sent.")
	return nil
}

// readStock refuses anything but a JSON object of the expected shape, so the generic table can show it.
func readStock(data json.RawMessage, target any) bool {
	trimmed := bytes.TrimSpace(data)
	return len(trimmed) > 0 && trimmed[0] == '{' && json.Unmarshal(trimmed, target) == nil
}

func printStockRows(headers []string, rows [][]string) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	for _, row := range rows {
		safe := make([]string, len(row))
		for i, value := range row {
			safe[i] = stockText(value)
		}
		fmt.Fprintln(w, strings.Join(safe, "\t"))
	}
	return w.Flush()
}

// Supplier and part names are untrusted. Keep each value in its own cell on its own row.
func stockText(value string) string {
	return security.SafeText(strings.Join(strings.Fields(value), " "))
}

func stockDay(value string) string {
	day, _, _ := strings.Cut(value, "T")
	return stockText(day)
}
