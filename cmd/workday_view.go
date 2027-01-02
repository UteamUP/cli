package cmd

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

var workdayMissingText = map[string]string{
	"checklist": "checklist", "tasks": "tasks", "meters": "meter readings", "signature": "signature",
	"prerequisites": "earlier steps", "open_timer": "a running timer", "open_tool": "a tool not returned",
	"completed_assignment": "an assigned technician", "shift": "shift", "qualification": "qualification",
	"closeout": "close-out report", "completion_policy": "a company completion rule",
	"recorded_minutes": "the time you gave does not match your recorded time",
	"transcription":    "the recording has no finished transcript",
}

func workdayMissing(keys []string) string {
	labels := make([]string, len(keys))
	for i, key := range keys {
		if labels[i] = workdayMissingText[key]; labels[i] == "" {
			labels[i] = plainTableText(key)
		}
	}
	return strings.Join(labels, ", ")
}

func (r *workdayRun) printTable(result workdayResult) error {
	w := r.cmd.OutOrStdout()
	if result.Code == "" {
		return nil
	}
	header := plainTableText(result.Message)
	if result.CompanyName != "" {
		header = plainTableText(result.CompanyName) + " · " + header
	}
	if _, err := fmt.Fprintln(w, header); err != nil {
		return err
	}
	switch {
	case result.Receipt != nil:
		printWorkdayReceipt(w, *result.Receipt)
	case result.Code == "today":
		printWorkdayItems(w, result)
	case len(result.Choices) > 0:
		for _, o := range result.Choices {
			fmt.Fprintln(w, "  "+o.label())
		}
		if result.More {
			fmt.Fprintln(w, "  More matches are not shown.")
		}
	case result.Order != nil:
		r.printReview(w, result)
	}
	return nil
}

func printWorkdayItems(w io.Writer, result workdayResult) {
	if len(result.Items) == 0 {
		fmt.Fprintln(w, "No work orders today.")
	}
	for _, item := range result.Items {
		fmt.Fprintln(w, "\n"+item.Order.label())
		if item.Time == nil {
			fmt.Fprintln(w, "  Time     no access")
		}
		for _, t := range item.Time {
			state := fmt.Sprintf("%d min", t.DurationMinutes)
			if t.Open {
				state = "running"
			}
			fmt.Fprintf(w, "  Time     %s from %s\n", state, t.StartTime.Local().Format("15:04"))
		}
		if item.Parts == nil {
			fmt.Fprintln(w, "  Parts    no access")
		}
		for _, p := range item.Parts {
			fmt.Fprintf(w, "  Part     %g x %s\n", p.PlannedQuantity, plainTableText(p.Name))
		}
		if len(item.Missing) > 0 {
			fmt.Fprintln(w, "  Missing  "+workdayMissing(item.Missing))
		}
	}
	if result.More {
		fmt.Fprintln(w, "\nOnly the first 100 work orders are shown.")
	}
}

func workdayAction(action string) string {
	switch action {
	case "close":
		return "Close the work order"
	case "note":
		return "Add a note"
	case "reverse_note":
		return "Remove a saved note"
	}
	return plainTableText(action)
}

func printWorkdayChange(tw io.Writer, company string, order workdayOrder, change workdayChange) {
	fmt.Fprintf(tw, "Company\t%s\n", plainTableText(company))
	fmt.Fprintf(tw, "Work order\t%s\n", order.label())
	fmt.Fprintf(tw, "Change\t%s\n", workdayAction(change.Action))
	if change.Note != "" {
		fmt.Fprintf(tw, "Note\t%s\n", plainTableText(change.Note))
	}
	if change.ReportedMinutes != nil {
		fmt.Fprintf(tw, "Time you gave\t%d min\n", *change.ReportedMinutes)
	}
	if change.Reverses != "" {
		fmt.Fprintf(tw, "Reverses\t%s\n", plainTableText(change.Reverses))
	}
	files := "none"
	if len(change.DocumentGuids) > 0 {
		files = plainTableText(fmt.Sprintf("%d  %s", len(change.DocumentGuids), strings.Join(change.DocumentGuids, ", ")))
	}
	fmt.Fprintf(tw, "Files\t%s\n", files)
	if change.AudioFileGuid != "" {
		fmt.Fprintf(tw, "Recording\t%s\n", plainTableText(change.AudioFileGuid))
	}
	fmt.Fprintf(tw, "AI credits\t%d\n", change.Credits)
}

// printReview shows everything a person needs to see before the change is saved.
func (r *workdayRun) printReview(w io.Writer, result workdayResult) {
	if result.Order == nil {
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	change := workdayChange{}
	if result.Change != nil {
		change = *result.Change
	}
	printWorkdayChange(tw, result.CompanyName, *result.Order, change)
	if len(result.Missing) > 0 {
		fmt.Fprintf(tw, "Missing\t%s\n", workdayMissing(result.Missing))
	}
	if result.ProposalGuid != "" {
		fmt.Fprintf(tw, "Proposal\t%s\n", plainTableText(result.ProposalGuid))
	}
	if result.ExpiresAtUtc != nil {
		fmt.Fprintf(tw, "Expires\t%s\n", result.ExpiresAtUtc.Local().Format("15:04:05"))
	}
	_ = tw.Flush()
}

func printWorkdayReceipt(w io.Writer, receipt workdayReceipt) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintf(tw, "Receipt\t%s\n", receipt.ReceiptNumber)
	printWorkdayChange(tw, receipt.CompanyName, receipt.Order, receipt.Change)
	undo := "ut upmate undo " + receipt.ReceiptNumber
	if !receipt.Reversible {
		undo = map[string]string{
			"final_closeout":   "not possible, a close-out is final",
			"already_reversed": "not possible, this is already a reversal",
		}[receipt.UndoUnavailableReason]
		if undo == "" {
			undo = "not possible"
		}
	}
	fmt.Fprintf(tw, "Undo\t%s\n", undo)
	_ = tw.Flush()
}
