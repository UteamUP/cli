package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/output"
)

type inboxItem struct {
	Kind, RequestGuid, Title, SourcePath      string
	RequestedBy, Summary, Location, Operation string
	Unit, Currency, From, Through             string
	ReviewVersion, Maturity                   string
	RequestedAtUtc                            time.Time
	ExpiresAtUtc                              *time.Time
	Quantity, OnHand, Cost, Lines, Hours      json.Number
	CurrentLowerLimit, CurrentUpperLimit      json.Number
	CanApprove, CanReject                     bool

	Entries []struct {
		StartUtc time.Time
		EndUtc   *time.Time
		Minutes  int
		Billable bool
	}
	Readings []struct {
		TimeUtc time.Time
		Value   json.Number
	}
}

func (i inboxItem) safeSource() bool {
	id := i.RequestGuid
	switch i.Kind {
	case "alert":
		return i.SourcePath == "/iot/alerts?alert="+id
	case "stock":
		return i.SourcePath == "/stock/approvals"
	case "automation":
		return i.SourcePath == "/automations/approvals?request="+id
	case "timesheet":
		return i.SourcePath == "/workforce/timesheets/approvals"
	case "purchase":
		return i.SourcePath == "/stock/purchase-orders/"+id
	case "permit":
		return i.SourcePath == "/work-permits/"+id
	case "upmate":
		const prefix = "/upmate?runGuid="
		return i.SourcePath == "/upmate" || strings.HasPrefix(i.SourcePath, prefix) && validPublicGUID(strings.TrimPrefix(i.SourcePath, prefix))
	}
	return false
}

func (i inboxItem) valid(kind string, detail bool) bool {
	decision := i.CanApprove || i.CanReject
	if i.Maturity != "Preview" || i.Kind != kind || !validPublicGUID(i.RequestGuid) || !i.safeSource() || i.RequestedAtUtc.IsZero() ||
		decision && !inboxDecidable(kind) || len(i.Readings) > 32 || len(i.Entries) > 100 ||
		i.Cost != "" && len(i.Currency) != 3 {
		return false
	}
	if detail && decision {
		return inboxVersion.MatchString(i.ReviewVersion)
	}
	return i.ReviewVersion == ""
}

func inboxDate(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func (i inboxItem) title() string {
	if i.Title != "" {
		return plainTableText(i.Title)
	}
	return plainTableText(strings.TrimSpace(i.Kind + " " + i.From + " " + i.Through))
}

func printInboxList(cmd *cobra.Command, style, kind string, page, size int, data json.RawMessage) error {
	var r struct {
		Maturity       string
		AsOfUtc        time.Time
		Page, PageSize int
		Groups         []struct {
			Kind    string
			Items   []inboxItem
			HasMore bool
		}
	}
	invalid := errors.New("unexpected personal approvals list")
	if json.Unmarshal(data, &r) != nil || r.Maturity != "Preview" || r.AsOfUtc.IsZero() || r.Page != page || r.PageSize != size ||
		len(r.Groups) == 0 || len(r.Groups) > 7 || kind != "" && len(r.Groups) != 1 {
		return invalid
	}
	seen := map[string]bool{}
	for _, g := range r.Groups {
		if !inboxKind(g.Kind) || kind != "" && g.Kind != kind || seen[g.Kind] || g.Items == nil || len(g.Items) > size {
			return invalid
		}
		seen[g.Kind] = true
		for _, i := range g.Items {
			key := g.Kind + "/" + strings.ToLower(i.RequestGuid)
			if seen[key] || !i.valid(g.Kind, false) {
				return invalid
			}
			seen[key] = true
		}
	}
	if style != "table" {
		return output.Print(output.ParseFormat(style), data)
	}
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "Preview · Waiting for you ·", inboxDate(&r.AsOfUtc))
	fmt.Fprintln(w, "Group\tRequest GUID\tTitle\tRequested by\tDue (UTC)")
	for _, g := range r.Groups {
		for _, i := range g.Items {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", i.Kind, i.RequestGuid, i.title(), plainTableText(i.RequestedBy), inboxDate(i.ExpiresAtUtc))
		}
		if len(g.Items) == 0 && !g.HasMore {
			fmt.Fprintln(w, g.Kind+"\t—")
		}
		if g.HasMore && page < 1000 {
			fmt.Fprintf(w, "More\tut inbox --kind %s --page %d --page-size %d\n", g.Kind, page+1, size)
		}
		if g.HasMore && page == 1000 {
			fmt.Fprintln(w, g.Kind+"\tPage limit reached. Open the original queue.")
		}
	}
	return w.Flush()
}

func printInboxDetail(cmd *cobra.Command, style, kind, id string, data json.RawMessage) error {
	var i inboxItem
	if json.Unmarshal(data, &i) != nil || !i.valid(kind, true) || !strings.EqualFold(i.RequestGuid, id) {
		return errors.New("unexpected approval details, refresh ut inbox")
	}
	if style != "table" {
		return output.Print(output.ParseFormat(style), data)
	}
	return i.write(cmd.OutOrStdout())
}

func (i inboxItem) write(dst io.Writer) error {
	w := tabwriter.NewWriter(dst, 0, 2, 2, ' ', 0)
	line := func(label, s string) {
		if s != "" {
			fmt.Fprintln(w, label+"\t"+plainTableText(s))
		}
	}
	measure := func(label string, n json.Number, unit string) {
		if n != "" {
			line(label, strings.TrimSpace(n.String()+" "+unit))
		}
	}
	fmt.Fprintf(w, "Preview · %s · %s\n", i.Kind, i.RequestGuid)
	line("Request", i.title())
	line("Source", i.SourcePath)
	line("Requested (UTC)", inboxDate(&i.RequestedAtUtc))
	line("Requested by", i.RequestedBy)
	line("Due (UTC)", inboxDate(i.ExpiresAtUtc))
	line("Summary", i.Summary)
	line("Operation", i.Operation)
	line("Location", i.Location)
	measure("Quantity", i.Quantity, i.Unit)
	measure("On hand", i.OnHand, i.Unit)
	measure("Cost", i.Cost, i.Currency)
	measure("Lines", i.Lines, "")
	line("From", i.From)
	line("Through", i.Through)
	measure("Hours", i.Hours, "")
	measure("Current lower limit", i.CurrentLowerLimit, i.Unit)
	measure("Current upper limit", i.CurrentUpperLimit, i.Unit)
	for _, r := range i.Readings {
		measure(inboxDate(&r.TimeUtc), r.Value, i.Unit)
	}
	for _, e := range i.Entries {
		line(inboxDate(&e.StartUtc), fmt.Sprintf("%s · %d min · billable %t", inboxDate(e.EndUtc), e.Minutes, e.Billable))
	}
	if i.Kind == "alert" {
		fmt.Fprintln(w, "Approval creates a work order. Rejection dismisses your suggestion only. Neither resolves the alert.")
	}
	if i.CanApprove {
		line("Approve", "Available")
	}
	if i.CanReject {
		line("Reject", "Available")
	}
	if i.ReviewVersion == "" {
		fmt.Fprintln(w, "Complete this review at the source.")
	} else {
		line("Review version", i.ReviewVersion)
	}
	return w.Flush()
}
