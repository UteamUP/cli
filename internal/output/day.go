package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/uteamup/cli/internal/security"
)

type dayAnswer struct {
	Answer            string `json:"answer"`
	Note              string `json:"note"`
	WaitingForPlanner bool   `json:"waitingForPlanner"`
	Reply             string `json:"reply"`
}

type day struct {
	Date          string `json:"date"`
	TimeZoneID    string `json:"timeZoneId"`
	PreparedAtUTC string `json:"preparedAtUtc"`
	Items         []struct {
		WorkorderGUID  string     `json:"workorderGuid"`
		Code           string     `json:"code"`
		Name           string     `json:"name"`
		State          string     `json:"state"`
		WaitingFor     []string   `json:"waitingFor"`
		Emergency      bool       `json:"emergency"`
		Overdue        bool       `json:"overdue"`
		Added          bool       `json:"added"`
		PreferredStart string     `json:"preferredStart"`
		LocationName   string     `json:"locationName"`
		Answer         *dayAnswer `json:"answer"`
	} `json:"items"`
	TotalCount int `json:"totalCount"`
	Deliveries []struct {
		OrderNumber          string `json:"orderNumber"`
		VendorName           string `json:"vendorName"`
		DeliveryLocationName string `json:"deliveryLocationName"`
		Status               string `json:"status"`
	} `json:"deliveries"`
	Weather []struct {
		LocationName       string  `json:"locationName"`
		TemperatureCelsius float64 `json:"temperatureCelsius"`
		WindSpeedKmh       float64 `json:"windSpeedKmh"`
		Severe             bool    `json:"severe"`
		ObservedAtUTC      string  `json:"observedAtUtc"`
	} `json:"weather"`
	Answer *dayAnswer `json:"answer"`
}

type dayDecisions struct {
	Items []struct {
		Kind          string `json:"kind"`
		Date          string `json:"date"`
		WorkerName    string `json:"workerName"`
		WorkorderGUID string `json:"workorderGuid"`
		WorkorderCode string `json:"workorderCode"`
		WorkorderName string `json:"workorderName"`
		DueAtUTC      string `json:"dueAtUtc"`
		Note          string `json:"note"`
	} `json:"items"`
	HasMore bool `json:"hasMore"`
}

// PrintDay prints a worker's day with its deliveries, weather and answers.
// The generic table would show the jobs only.
func PrintDay(w io.Writer, data json.RawMessage) error {
	var d day
	if json.Unmarshal(data, &d) != nil || d.Date == "" {
		return printTable(data)
	}

	fmt.Fprintf(w, "%s (%s)\n", security.SafeText(d.Date), security.SafeText(d.TimeZoneID))
	if d.Answer != nil {
		fmt.Fprintf(w, "Your answer for the day: %s\n", security.SafeText(answerText(d.Answer)))
	}

	fmt.Fprintln(w)
	if len(d.Items) == 0 {
		fmt.Fprintln(w, "No jobs today.")
	} else {
		rows := make([][]string, 0, len(d.Items))
		hasClear := false
		for _, item := range d.Items {
			state := item.State
			hasClear = hasClear || state == "clear"
			if len(item.WaitingFor) > 0 {
				state += ": " + strings.Join(item.WaitingFor, ", ")
			}
			var marks []string
			if item.Emergency {
				marks = append(marks, "emergency")
			}
			if item.Overdue {
				marks = append(marks, "overdue")
			}
			if item.Added {
				marks = append(marks, "added")
			}
			rows = append(rows, []string{
				item.PreferredStart, item.Code, item.Name, state, strings.Join(marks, ", "),
				item.LocationName, answerText(item.Answer), item.WorkorderGUID,
			})
		}
		if err := printRows(w, []string{"START", "CODE", "JOB", "STATE", "MARKS", "LOCATION", "ANSWER", "GUID"}, rows); err != nil {
			return err
		}
		if d.TotalCount > len(d.Items) {
			fmt.Fprintf(w, "\nShowing %d jobs; %d are open today.\n", len(d.Items), d.TotalCount)
		}
		if hasClear {
			fmt.Fprintln(w, "\nclear: no hold, predecessor or permit stops the job. Parts in stock are not checked.")
		}
	}

	if d.PreparedAtUTC == "" {
		fmt.Fprintln(w, "\nWeather and deliveries have not been prepared for today.")
		return nil
	}
	if len(d.Deliveries) > 0 {
		rows := make([][]string, 0, len(d.Deliveries))
		for _, delivery := range d.Deliveries {
			rows = append(rows, []string{delivery.OrderNumber, delivery.VendorName, delivery.DeliveryLocationName, delivery.Status})
		}
		fmt.Fprintln(w, "\nDeliveries:")
		if err := printRows(w, []string{"ORDER", "VENDOR", "DELIVER TO", "STATUS"}, rows); err != nil {
			return err
		}
	}
	if len(d.Weather) > 0 {
		rows := make([][]string, 0, len(d.Weather))
		for _, weather := range d.Weather {
			severe := ""
			if weather.Severe {
				severe = "severe"
			}
			rows = append(rows, []string{
				weather.LocationName, fmt.Sprintf("%.0f °C", weather.TemperatureCelsius),
				fmt.Sprintf("%.0f km/h", weather.WindSpeedKmh), severe, weather.ObservedAtUTC,
			})
		}
		fmt.Fprintln(w, "\nWeather:")
		if err := printRows(w, []string{"LOCATION", "TEMPERATURE", "WIND", "WARNING", "OBSERVED (UTC)"}, rows); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "\nWeather and deliveries prepared %s (UTC).\n", security.SafeText(d.PreparedAtUTC))
	return nil
}

// PrintDayDecisions prints a planner's open decisions with fixed columns, so a
// note is shown even when the first row has none, and says when the list is cut.
func PrintDayDecisions(w io.Writer, data json.RawMessage) error {
	var d dayDecisions
	if json.Unmarshal(data, &d) != nil || d.Items == nil {
		return printTable(data)
	}
	if len(d.Items) == 0 {
		fmt.Fprintln(w, "Nothing needs a decision.")
		return nil
	}
	rows := make([][]string, 0, len(d.Items))
	for _, item := range d.Items {
		rows = append(rows, []string{
			item.Kind, item.Date, item.WorkerName, item.WorkorderCode, item.WorkorderName, item.DueAtUTC, item.Note, item.WorkorderGUID,
		})
	}
	if err := printRows(w, []string{"KIND", "DATE", "WORKER", "CODE", "JOB", "DUE (UTC)", "NOTE", "GUID"}, rows); err != nil {
		return err
	}
	if d.HasMore {
		fmt.Fprintln(w, "\nMore decisions are waiting than are shown here.")
	}
	return nil
}

func answerText(answer *dayAnswer) string {
	if answer == nil {
		return ""
	}
	text := answer.Answer
	if answer.Note != "" {
		text += " (" + answer.Note + ")"
	}
	if answer.Reply != "" {
		text += "; planner: " + answer.Reply
	} else if answer.WaitingForPlanner {
		text += "; waiting for planner"
	}
	return text
}

// printRows prints cells written by people, so control characters are escaped
// before they can reach the terminal or break the columns.
func printRows(out io.Writer, headers []string, rows [][]string) error {
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, strings.Join(headers, "\t"))
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = security.SafeText(cell)
		}
		fmt.Fprintln(w, strings.Join(cells, "\t"))
	}
	return w.Flush()
}
