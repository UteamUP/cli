package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/uteamup/cli/internal/security"
)

const itUpcomingTool = "UteamupITManagementUpcoming"

// prepareITUpcoming sends the period as UTC instants. A value without a timezone would be left for the
// server to guess, and a reversed period would come back empty and read as good news.
func prepareITUpcoming(action Action, args map[string]any) error {
	if action.ToolName != itUpcomingTool {
		return nil
	}
	bounds := map[string]time.Time{}
	for _, flag := range []struct{ name, field string }{{"from", "fromUtc"}, {"to", "toUtc"}} {
		value, given := args[flag.field]
		if !given {
			continue
		}
		text := strings.TrimSpace(fmt.Sprint(value))
		at, err := time.Parse(time.DateOnly, text)
		if err != nil {
			at, err = time.Parse(time.RFC3339, text)
		}
		if err != nil {
			return fmt.Errorf("invalid --%s: use a UTC date such as 2027-02-01, or a time with a timezone such as 2027-02-01T08:00:00Z", flag.name)
		}
		bounds[flag.name] = at
		args[flag.field] = at.UTC().Format(time.RFC3339)
	}
	from, hasFrom := bounds["from"]
	to, hasTo := bounds["to"]
	if hasFrom && hasTo && !from.Before(to) {
		return fmt.Errorf("--to must be later than --from; --to itself is not included")
	}
	return nil
}

// itUpcomingResponse holds the parts of ITUpcomingResponseModel that the table shows.
type itUpcomingResponse struct {
	Items        []itUpcomingItem `json:"items"`
	UnclearDisks []struct {
		Name       string `json:"name"`
		SystemName string `json:"systemName"`
		Reason     string `json:"reason"`
	} `json:"unclearDisks"`
	Sources []struct {
		Name  string `json:"name"`
		State string `json:"state"`
	} `json:"sources"`
	Truncated bool `json:"truncated"`
}

type itUpcomingItem struct {
	Kind               string     `json:"kind"`
	State              string     `json:"state"`
	Name               string     `json:"name"`
	SystemName         string     `json:"systemName"`
	DueAtUTC           time.Time  `json:"dueAtUtc"`
	DueIsEstimated     bool       `json:"dueIsEstimated"`
	DaysLeft           int        `json:"daysLeft"`
	Consequence        string     `json:"consequence"`
	Action             string     `json:"action"`
	LastSucceededAtUTC *time.Time `json:"lastSucceededAtUtc"`
	FailureCode        string     `json:"failureCode"`
	WorkorderGUID      string     `json:"workorderGuid"`
	Disk               *struct {
		SuggestedFreeBytes  *int64 `json:"suggestedFreeBytes"`
		SuggestedDaysGained *int   `json:"suggestedDaysGained"`
	} `json:"disk"`
}

// renderITUpcoming writes the list by date, then everything that could not be judged. The gaps are printed
// for an empty list too, so silence never looks like an all-clear.
func renderITUpcoming(w io.Writer, data json.RawMessage) error {
	var response itUpcomingResponse
	if err := json.Unmarshal(data, &response); err != nil {
		return fmt.Errorf("reading the upcoming list: %w", err)
	}

	if len(response.Items) == 0 {
		fmt.Fprintln(w, "Nothing found in the data that could be read.")
	} else {
		sort.SliceStable(response.Items, func(i, j int) bool {
			return response.Items[i].DueAtUTC.Before(response.Items[j].DueAtUTC)
		})
		table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(table, "DUE (UTC)\tDAYS\tKIND\tNAME\tSYSTEM\tWHAT HAPPENS\tNEXT STEP")
		estimated := false
		for _, item := range response.Items {
			due, days := item.DueAtUTC.UTC().Format(time.DateOnly), fmt.Sprint(item.DaysLeft)
			if item.DueIsEstimated {
				due, estimated = "~"+due, true
			}
			if item.State == "now" {
				days = "now"
			}
			fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", due, days, security.SafeText(item.Kind),
				security.SafeText(item.Name), security.SafeText(item.SystemName), item.consequenceText(), item.nextStepText())
		}
		if err := table.Flush(); err != nil {
			return err
		}
		if estimated {
			fmt.Fprintln(w, "\n~ marks an estimated date.")
		}
	}
	if response.Truncated {
		fmt.Fprintln(w, "\nThe list was cut short. Narrow it with --group, --from or --to.")
	}

	if len(response.UnclearDisks) > 0 {
		fmt.Fprintln(w, "\nDisks without a date:")
		for _, disk := range response.UnclearDisks {
			name := disk.Name
			if disk.SystemName != "" {
				name = disk.SystemName + " " + name
			}
			fmt.Fprintf(w, "  %s - %s\n", security.SafeText(name), knownText(itUnclearReasons, disk.Reason))
		}
	}

	if len(response.Sources) == 0 {
		fmt.Fprintln(w, "\nThe server did not say which sources it read, so the list may be incomplete.")
		return nil
	}
	heading := "\nNot fully read, so problems may be missing:\n"
	for _, source := range response.Sources {
		if source.State == "ready" {
			continue
		}
		fmt.Fprintf(w, "%s  %s: %s\n", heading, security.SafeText(source.Name), knownText(itSourceStates, source.State))
		heading = ""
	}
	return nil
}

var itUnclearReasons = map[string]string{
	"tooShortHistory": "too little history to forecast",
	"noRecentData":    "no recent data",
}

var itSourceStates = map[string]string{
	"noConnection": "no Azure connection is active",
	"notCollected": "the data is not collected",
	"needsIoT":     "needs the IoT Integration feature",
	"unavailable":  "could not be read right now",
	"incomplete":   "only partly read",
}

// What happens if nobody acts, before and after the date has passed.
var itConsequences = map[string][2]string{
	"diskFull":             {"Disk fills up", "Disk is full"},
	"suddenGrowth":         {"Disk use jumped suddenly", "Disk use jumped suddenly"},
	"certificateExpires":   {"Certificate expires", "Certificate has expired"},
	"secretExpires":        {"Key expires", "Key has expired"},
	"renewsItself":         {"Renews by itself", "Renews by itself"},
	"renewalStarted":       {"Renewal has started", "Renewal has started"},
	"renewalFailed":        {"Did not renew by itself and expires", "Did not renew by itself and has expired"},
	"azureConnectionStops": {"UteamUP loses its Azure connection", "UteamUP's Azure sign-in key has expired"},
	"backupFailed":         {"Backup failed", "Backup failed"},
	"backupEmpty":          {"Backup saved no data", "Backup saved no data"},
	"noSecurityUpdates":    {"Security updates end", "Security updates have ended"},
}

var itNextSteps = map[string]string{
	"freeSpace":   "Free up space",
	"investigate": "Find out what is growing",
	"renew":       "Renew it",
	"view":        "Check the details",
	"viewError":   "Check the error",
	"plan":        "Plan an upgrade",
}

// knownText explains a code. A code this version does not know is shown as sent rather than hidden.
func knownText(texts map[string]string, code string) string {
	if text, known := texts[code]; known {
		return text
	}
	if code == "" {
		return "unknown"
	}
	return security.SafeText(code)
}

func (item itUpcomingItem) consequenceText() string {
	texts, known := itConsequences[item.Consequence]
	if !known {
		return knownText(nil, item.Consequence)
	}
	text := texts[0]
	// An estimated date that has passed does not prove that the thing has happened.
	if item.State == "now" && !item.DueIsEstimated {
		text = texts[1]
	}
	if item.FailureCode != "" {
		text += " (" + security.SafeText(item.FailureCode) + ")"
	}
	if item.Kind == "backup" {
		if item.LastSucceededAtUTC != nil {
			text += ", last good " + item.LastSucceededAtUTC.UTC().Format(time.DateOnly)
		} else {
			text += ", no recent good backup known"
		}
	}
	return text
}

func (item itUpcomingItem) nextStepText() string {
	text := knownText(itNextSteps, item.Action)
	if item.Action == "freeSpace" && item.Disk != nil && item.Disk.SuggestedFreeBytes != nil && item.Disk.SuggestedDaysGained != nil {
		text = fmt.Sprintf("Free up %.1f GB to gain %d days", float64(*item.Disk.SuggestedFreeBytes)/(1<<30), *item.Disk.SuggestedDaysGained)
	}
	if item.WorkorderGUID != "" {
		text += " (has a work order)"
	}
	return text
}
