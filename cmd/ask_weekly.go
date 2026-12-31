package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/output"
)

const askWeeklyPath = "/api/upmateassistant/ask/weekly"

type askWeeklyRow struct {
	ScheduleGuid, Metric, Period, TimeZone, DayOfWeek, TimeOfDay, Format, Maturity string
	NextRunAtUtc                                                                   string
	IsActive, Unsubscribed                                                         bool
}

func askWeeklyID(guid string) bool {
	return askOrderID.MatchString(guid) && guid != "00000000-0000-0000-0000-000000000000"
}

func (r askWeeklyRow) valid() bool {
	if !askWeeklyID(r.ScheduleGuid) || r.Maturity != "Preview" || r.Format != "csv" ||
		r.DayOfWeek != "Monday" || r.TimeOfDay != "08:00" || r.TimeZone == "" ||
		(r.IsActive && r.Unsubscribed) {
		return false
	}
	if !(r.Metric == "stock.spend" && (r.Period == "yearToDate" || r.Period == "lastMonth") ||
		r.Metric == "stock.late" && r.Period == "asOf") {
		return false
	}
	if !r.IsActive {
		return r.NextRunAtUtc == ""
	}
	_, err := time.Parse(time.RFC3339, r.NextRunAtUtc)
	return err == nil
}

func newAskWeeklyCommand(factory func() (*client.APIClient, error), format *string) *cobra.Command {
	root := &cobra.Command{Use: "weekly", Short: "Preview weekly CSV answers sent to your own confirmed email", Args: cobra.NoArgs}
	for _, op := range []string{"save", "list", "stop"} {
		var confirm bool
		sub := &cobra.Command{
			Use:   map[string]string{"save": "save <question>", "list": "list", "stop": "stop <schedule-guid>"}[op],
			Short: map[string]string{"save": "Send one answer every Monday at 08:00 company time to your own confirmed email", "list": "List your weekly questions and next deliveries", "stop": "Remove a weekly schedule and its recipient, retaining delivery history"}[op],
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				style := strings.ToLower(*format)
				switch style {
				case "table", "json", "yaml", "yml":
				default:
					return errors.New("choose table, json or yaml for weekly answers")
				}
				method, path := "GET", askWeeklyPath
				var body map[string]any
				switch op {
				case "save":
					if !confirm {
						return errors.New("use --confirm to receive a CSV every Monday at 08:00 company time at your confirmed email")
					}
					params, err := askParams(args[0], "", "", 1)
					if err != nil {
						return err
					}
					method = "POST"
					body = map[string]any{"question": params["question"], "confirm": true}
				case "stop":
					if !askWeeklyID(args[0]) {
						return errors.New("use the schedule GUID from ut ask weekly list")
					}
					if !confirm {
						return errors.New("use --confirm to remove this weekly schedule and its recipient")
					}
					method, path = "DELETE", askWeeklyPath+"/"+args[0]
				}
				api, err := factory()
				if err != nil {
					return err
				}
				data, err := api.CallREST(cmd.Context(), method, path, body, nil, "ask.weekly."+op)
				if err != nil {
					return err
				}
				return printWeeklyReply(cmd, style, op, data, args)
			},
		}
		if op == "list" {
			sub.Args = cobra.NoArgs
		} else {
			sub.Flags().BoolVar(&confirm, "confirm", false, "Confirm this change to your own weekly email")
		}
		if op == "save" {
			sub.Example = "  ut ask weekly save \"Hvaða birgðir kostuðu mest í ár?\" --confirm"
		}
		root.AddCommand(sub)
	}
	return root
}

func printWeeklyReply(cmd *cobra.Command, style, op string, data json.RawMessage, args []string) error {
	bad := errors.New("invalid weekly answer receipt, check ut ask weekly list before retrying")
	var rows []askWeeklyRow
	switch op {
	case "stop":
		var receipt struct {
			ScheduleGuid string
			Stopped      bool
		}
		if json.Unmarshal(data, &receipt) != nil || !receipt.Stopped || !strings.EqualFold(receipt.ScheduleGuid, args[0]) {
			return bad
		}
		if style == "table" {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), "Preview · Weekly email stopped", receipt.ScheduleGuid)
			return err
		}
	case "save":
		var row askWeeklyRow
		if json.Unmarshal(data, &row) != nil || !row.IsActive {
			return bad
		}
		if (strings.EqualFold(args[0], "stock.spend") || strings.EqualFold(args[0], "stock.late")) && !strings.EqualFold(args[0], row.Metric) {
			return bad
		}
		rows = []askWeeklyRow{row}
	case "list":
		if json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) > 3 {
			return bad
		}
	}
	seen := map[string]bool{}
	for _, r := range rows {
		id := strings.ToLower(r.ScheduleGuid)
		if !r.valid() || seen[id] {
			return bad
		}
		seen[id] = true
	}
	if style != "table" {
		return output.Print(output.ParseFormat(style), data)
	}
	if len(rows) == 0 {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), "No weekly questions.")
		return err
	}
	w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 2, 2, ' ', 0)
	fmt.Fprintln(w, "Preview · Personal CSV · Mondays 08:00 · confirmed email only")
	fmt.Fprintln(w, "Metric\tPeriod\tZone\tNext delivery (UTC)\tSchedule")
	for _, row := range rows {
		next := row.NextRunAtUtc
		if row.Unsubscribed {
			next = "Unsubscribed"
		} else if !row.IsActive {
			next = "Paused"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", row.Metric, row.Period, askPlain(row.TimeZone), next, row.ScheduleGuid)
	}
	return w.Flush()
}
