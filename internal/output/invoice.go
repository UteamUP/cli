package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/uteamup/cli/internal/security"
)

var invoiceDifferenceText = map[string]string{
	"HoursAboveRecord":        "More hours billed than recorded",
	"AmountAboveAgreed":       "Amount above the agreed amount",
	"PossibleDuplicate":       "Looks like another invoice that is already recorded",
	"PurchaseOrderDifference": "Differs from the purchase order",
}

// A note says what could not be compared. It is never worded as an error or a suspicion.
var invoiceNoteText = map[string]string{
	"NoArrivalRecord":     "Hours: no arrival is recorded on the work order",
	"MissingDeparture":    "Hours: a recorded visit has no departure time",
	"HoursNotStated":      "Hours: the invoice does not state hours",
	"NoAgreedAmount":      "Amount: no agreed amount is recorded",
	"CurrencyNotCompared": "Amount: the invoice is in another currency than the agreed amount",
}

// PlainText escapes control characters and drops invisible formatting characters, so text
// copied from an outside document cannot change what the terminal shows.
func PlainText(value string) string {
	return security.SafeText(strings.Map(func(c rune) rune {
		if unicode.In(c, unicode.Cf) {
			return -1
		}
		return c
	}, value))
}

func plainValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return PlainText(v)
	case json.Number:
		return PlainText(v.String())
	}
	return PlainText(formatValue(value))
}

func objects(value any) []map[string]any {
	list, _ := value.([]any)
	var result []map[string]any
	for _, item := range list {
		if object, ok := item.(map[string]any); ok {
			result = append(result, object)
		}
	}
	return result
}

func isInvoiceDetail(obj map[string]any) bool {
	_, invoice := obj["invoice"].(map[string]any)
	_, comparison := obj["comparison"].(map[string]any)
	return invoice && comparison
}

func printInvoiceDetail(obj map[string]any) error {
	invoice, _ := obj["invoice"].(map[string]any)
	comparison, _ := obj["comparison"].(map[string]any)
	if err := printObjectTable(invoice); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(os.Stdout); err != nil {
		return err
	}
	if err := WriteInvoiceComparison(os.Stdout, comparison); err != nil {
		return err
	}
	decisions := objects(obj["decisions"])
	if len(decisions) == 0 {
		return nil
	}
	fmt.Fprintln(os.Stdout, "\nDecisions:")
	for _, decision := range decisions {
		line := fmt.Sprintf("  %s  %s  %s", plainValue(decision["decidedAtUtc"]), plainValue(decision["decision"]), plainValue(decision["decidedByName"]))
		if decision["selfApproved"] == true {
			line += " (also recorded the invoice)"
		}
		if reason := plainValue(decision["reason"]); reason != "" {
			line += ": " + reason
		}
		fmt.Fprintln(os.Stdout, line)
	}
	return nil
}

// WriteInvoiceComparison shows what was compared, the differences, and separately what could
// not be compared.
func WriteInvoiceComparison(out io.Writer, comparison map[string]any) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "Compared with the work order:")
	row := func(label string, value any, missing string) {
		text := plainValue(value)
		if text == "" {
			text = missing
		}
		fmt.Fprintf(w, "  %s:\t%s\n", label, text)
	}
	row("Hours billed", comparison["billedHours"], "not stated")
	row("Hours recorded", comparison["recordedHours"], "not known")
	row("Hours invoiced earlier", comparison["hoursInvoicedEarlier"], "0")
	row("Agreed amount", comparison["agreedAmount"], "not recorded")
	row("Amount invoiced earlier", comparison["amountInvoicedEarlier"], "0")
	for _, visit := range objects(comparison["visits"]) {
		arrived, departed, hours := plainValue(visit["arrivedAtUtc"]), plainValue(visit["departedAtUtc"]), plainValue(visit["hours"])
		if arrived == "" {
			arrived = "not recorded"
		}
		if departed == "" {
			departed = "not recorded"
		}
		if hours != "" {
			hours = " (" + hours + " h)"
		}
		fmt.Fprintf(w, "  Visit (UTC):\t%s to %s%s\n", arrived, departed, hours)
	}
	if err := w.Flush(); err != nil {
		return err
	}

	differences := objects(comparison["differences"])
	notes, _ := comparison["notes"].([]any)
	var noHours, noAmount bool
	for _, note := range notes {
		switch note {
		case "NoArrivalRecord", "MissingDeparture", "HoursNotStated":
			noHours = true
		case "NoAgreedAmount", "CurrencyNotCompared":
			noAmount = true
		}
	}
	var err error
	switch {
	case len(differences) > 0:
		_, err = fmt.Fprintln(out, "\nDifferences to look at:")
		for _, difference := range differences {
			line := invoiceText(invoiceDifferenceText, difference["code"])
			if invoiced, expected := plainValue(difference["invoiced"]), plainValue(difference["expected"]); invoiced != "" && expected != "" {
				line += fmt.Sprintf(": %s invoiced, %s expected, difference %s", invoiced, expected, plainValue(difference["difference"]))
			}
			if text := plainValue(difference["text"]); text != "" {
				line += ". " + text
			}
			fmt.Fprintln(out, "  - "+line)
		}
	case noHours && noAmount:
		_, err = fmt.Fprintln(out, "\nNeither hours nor amount could be compared.")
	default:
		_, err = fmt.Fprintln(out, "\nNo differences in what could be compared.")
	}
	if err != nil || len(notes) == 0 {
		return err
	}
	if _, err = fmt.Fprintln(out, "\nCould not be compared:"); err != nil {
		return err
	}
	for _, note := range notes {
		if _, err = fmt.Fprintln(out, "  - "+invoiceText(invoiceNoteText, note)); err != nil {
			return err
		}
	}
	return nil
}

// invoiceText shows an unknown code from a newer server as it is.
func invoiceText(texts map[string]string, code any) string {
	name, _ := code.(string)
	if text, ok := texts[name]; ok {
		return text
	}
	return plainValue(code)
}

var cancelByStateText = map[string]string{
	"Upcoming":       "Can be cancelled",
	"Missed":         "Last day has passed",
	"AnyTime":        "Any time",
	"Ended":          "Ended",
	"NoNoticePeriod": "No notice period recorded",
	"RenewalUnknown": "Renews, length of the new term not recorded",
}

func isCancelByList(items []map[string]any) bool {
	if len(items) == 0 {
		return false
	}
	_, contract := items[0]["contractGuid"]
	_, cancelBy := items[0]["cancelBy"]
	return contract && cancelBy
}

func printCancelByTable(items []map[string]any) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "CONTRACT\tVENDOR\tSTATE\tCANCEL BY\tDAYS LEFT\tNEXT CHANCE\tVISITS\tCONTRACT GUID")
	fmt.Fprintln(w, "--------\t------\t-----\t---------\t---------\t-----------\t------\t-------------")
	for _, item := range items {
		name := formatValue(item["title"])
		if number := formatValue(item["contractNumber"]); number != "" {
			name += " (" + number + ")"
		}
		fmt.Fprintln(w, strings.Join([]string{
			PlainText(name), PlainText(formatValue(item["vendorName"])), invoiceText(cancelByStateText, item["state"]),
			plainValue(item["cancelBy"]), plainValue(item["daysLeft"]), plainValue(item["nextCancelBy"]),
			visitCountText(item["visits"]), plainValue(item["contractGuid"]),
		}, "\t"))
	}
	return w.Flush()
}

// visitCountText keeps finished work without an arrival record on its own: it may have been
// a visit, so it is never shown as missing.
func visitCountText(value any) string {
	visits, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	text := fmt.Sprintf("%s recorded, %s expected by now, %s agreed a year",
		plainValue(visits["recorded"]), plainValue(visits["expectedByNow"]), plainValue(visits["agreedPerYear"]))
	if other := plainValue(visits["completedWithoutArrivalRecord"]); other != "" && other != "0" {
		text += "; " + other + " finished without an arrival record"
	}
	return text
}
