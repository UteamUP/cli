package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	_ "time/tzdata" // Windows has no time zone database of its own.

	"github.com/uteamup/cli/internal/security"
)

const (
	itNoiseSummaryTool       = "UteamupITManagementNoiseSummary"
	itNoiseApproveTool       = "UteamupITManagementNoiseApprove"
	itNoiseUndoTool          = "UteamupITManagementNoiseRevert"
	itNoisePolicySaveTool    = "UteamupITManagementNoisePolicyUpdate"
	itNoisePolicyPreviewTool = "UteamupITManagementNoisePolicyEvaluate"
	itAlertMuteTool          = "UteamupITManagementAlertsMute"

	itMaxSuggestions = 15
	itMaxMuteDays    = 90
)

func itConfirmFlag(what string) FlagDef {
	return FlagDef{Name: "confirm", Description: "Confirm that " + what, Type: "bool", Required: true, MustBeTrue: true, LocalOnly: true}
}

func itPolicyFileFlag() FlagDef {
	return FlagDef{Name: "policy-file", Description: "JSON file with the whole policy, saved from it noise policy -o json and edited", Type: "string", Required: true, RootJSONObjectFile: true}
}

// itNoiseActions mirrors ITAlertNoiseController. "noise" itself shows the summary; the rest nest under it.
func itNoiseActions() []Action {
	return []Action{
		{
			Name:            "noise",
			Description:     "Show which IT alerts disturbed most, muted ones included, and what can be done about it",
			ToolName:        itNoiseSummaryTool,
			HTTPMethod:      "GET",
			RESTPath:        "noise/summary",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "days", Description: "Days to look back (1-365)", Type: "int", Default: 30},
				{Name: "top", Description: "How many alerts to list (1-50)", Type: "int", Default: 10},
			},
			renderTable: renderITNoiseSummary,
		},
		{
			Group:           "noise",
			Name:            "approve",
			Description:     "Apply suggestions from a saved summary in one batch; the answer holds the token that undoes it",
			ToolName:        itNoiseApproveTool,
			HTTPMethod:      "POST",
			RESTPath:        "noise/approve",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "summary-file", BodyName: "summary", Description: "JSON file saved from it noise -o json", Type: "string", Required: true, JSONFile: true},
				{Name: "suggestion-guid", BodyName: "suggestionGuids", Description: "Suggestion GUID to apply, repeatable", Type: "stringSlice", MaxItems: itMaxSuggestions},
				{Name: "all", Description: "Apply every suggestion in the file", Type: "bool"},
				itConfirmFlag("the chosen suggestions are applied"),
			},
			renderTable: renderITNoiseApproval,
		},
		{
			Group:               "noise",
			Name:                "undo",
			Description:         "Undo an approved batch; only the person who approved it can, and what was changed since is left alone",
			ToolName:            itNoiseUndoTool,
			HTTPMethod:          "POST",
			RESTPath:            "noise/revert",
			RejectExtraArgs:     true,
			SensitiveBodyFields: []string{"undoToken"},
			Flags: []FlagDef{
				{Name: "approval-file", BodyName: "approval", Description: "JSON file saved from it noise approve -o json", Type: "string", JSONFile: true},
				{Name: "undo-token", BodyName: "undoToken", Description: "The undo token itself, instead of --approval-file", Type: "string"},
				itConfirmFlag("the batch is undone"),
			},
		},
		{
			Group:           "noise",
			Name:            "policy",
			Description:     "Show when IT alerts may disturb people and who is told",
			ToolName:        "UteamupITManagementNoisePolicyGet",
			HTTPMethod:      "GET",
			RESTPath:        "noise/policy",
			RejectExtraArgs: true,
		},
		{
			Group:           "noise",
			Name:            "policy-save",
			Description:     "Replace the quiet-hours policy; at night only critical alerts may disturb",
			ToolName:        itNoisePolicySaveTool,
			HTTPMethod:      "PUT",
			RESTPath:        "noise/policy",
			RejectExtraArgs: true,
			Flags:           []FlagDef{itPolicyFileFlag(), itConfirmFlag("the saved policy is replaced")},
		},
		{
			Group:           "noise",
			Name:            "policy-preview",
			Description:     "Show whether an alert would disturb someone right now under a policy file; saves nothing",
			ToolName:        itNoisePolicyPreviewTool,
			HTTPMethod:      "POST",
			RESTPath:        "noise/evaluate-quiet-hours",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				itPolicyFileFlag(),
				{Name: "severity", QueryName: "severity", Description: "Alert severity to try", Type: "string", Default: "warning", AllowedValues: itAlertSeverities},
			},
		},
		{
			Name:            "oncall",
			Description:     "Show who gets IT alerts now, and the fallback when nobody is on call",
			ToolName:        "UteamupITManagementOnCall",
			HTTPMethod:      "GET",
			RESTPath:        "noise/oncall",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "schedule-guid", BodyName: "scheduleGuid", Description: "On-call schedule GUID", Type: "non-empty-uuid"},
				{Name: "fallback-user-guid", BodyName: "fallbackUserGuid", Description: "User GUID to use when nobody is on call", Type: "non-empty-uuid"},
			},
		},
		{
			Name:            "mute",
			Description:     "Mute one alert, or the open alerts of a rule or fingerprint, until a set time; they stay in history and in it noise",
			ToolName:        itAlertMuteTool,
			HTTPMethod:      "POST",
			RESTPath:        "noise/mute",
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "alert-guid", BodyName: "alertGuid", Description: "Mute this alert", Type: "non-empty-uuid"},
				{Name: "rule-guid", BodyName: "ruleGuid", Description: "Mute the open alerts of this rule", Type: "non-empty-uuid"},
				{Name: "fingerprint", Description: "Mute the open alerts with this fingerprint", Type: "string"},
				{Name: "until", BodyName: "mutedUntilUtc", Description: "When the mute ends, with a timezone, at most 90 days ahead (for example 2027-02-01T08:00:00Z)", Type: "string", Required: true},
				itConfirmFlag("the alerts are muted"),
			},
		},
	}
}

// prepareITNoise checks the request and shapes its body before anything is sent.
func prepareITNoise(action Action, args map[string]any) error {
	switch action.ToolName {
	case itNoiseSummaryTool:
		if days := args["days"].(int); days < 1 || days > 365 {
			return fmt.Errorf("invalid --days: must be between 1 and 365")
		}
		if top := args["top"].(int); top < 1 || top > 50 {
			return fmt.Errorf("invalid --top: must be between 1 and 50")
		}
	case itNoiseApproveTool:
		return prepareITNoiseApproval(args)
	case itNoiseUndoTool:
		return prepareITNoiseUndo(args)
	case itAlertMuteTool:
		return prepareITMute(args, time.Now())
	case itNoisePolicySaveTool, itNoisePolicyPreviewTool:
		return validateITQuietPolicy(args)
	}
	return nil
}

// prepareITNoiseApproval sends the chosen suggestions as they were shown, with the period they came from.
// The server works them out again and skips any that no longer match.
func prepareITNoiseApproval(args map[string]any) error {
	summary, _ := args["summary"].(map[string]any)
	suggestions, _ := summary["suggestions"].([]any)
	days, hasDays := wholeNumber(summary["days"])
	if !hasDays || days < 1 || days > 365 || summary["suggestions"] == nil {
		return fmt.Errorf("--summary-file is not a noise summary; save one with: it noise -o json")
	}
	chosen, _ := args["suggestionGuids"].([]string)
	all, _ := args["all"].(bool)
	if all == (len(chosen) > 0) {
		return fmt.Errorf("choose either --suggestion-guid or --all")
	}

	selected := suggestions
	if !all {
		byGUID := map[string]any{}
		for _, suggestion := range suggestions {
			if fields, ok := suggestion.(map[string]any); ok {
				byGUID[strings.ToLower(fmt.Sprint(fields["suggestionGuid"]))] = suggestion
			}
		}
		selected = nil
		for _, guid := range chosen {
			key := strings.ToLower(strings.TrimSpace(guid))
			suggestion, found := byGUID[key]
			if !found {
				return fmt.Errorf("suggestion %s is not in the summary file, or was given twice", security.SafeText(guid))
			}
			delete(byGUID, key)
			selected = append(selected, suggestion)
		}
	}
	if len(selected) == 0 {
		return fmt.Errorf("the summary file has no suggestions to apply")
	}
	if len(selected) > itMaxSuggestions {
		return fmt.Errorf("at most %d suggestions can be applied at once", itMaxSuggestions)
	}
	clear(args)
	args["days"], args["suggestions"] = days, selected
	return nil
}

func prepareITNoiseUndo(args map[string]any) error {
	approval, fromFile := args["approval"]
	token, fromFlag := args["undoToken"].(string)
	if fromFile == fromFlag {
		return fmt.Errorf("choose either --approval-file or --undo-token")
	}
	if fromFile {
		fields, _ := approval.(map[string]any)
		token, _ = fields["undoToken"].(string)
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return fmt.Errorf("no undo token found; save the approval with: it noise approve -o json")
	}
	clear(args)
	args["undoToken"] = token
	return nil
}

func prepareITMute(args map[string]any, now time.Time) error {
	targets := 0
	for _, name := range []string{"alertGuid", "ruleGuid", "fingerprint"} {
		if value, given := args[name]; given {
			args[name] = strings.TrimSpace(fmt.Sprint(value))
			if args[name] == "" {
				return fmt.Errorf("--fingerprint cannot be empty")
			}
			targets++
		}
	}
	if targets != 1 {
		return fmt.Errorf("choose exactly one of --alert-guid, --rule-guid or --fingerprint")
	}
	until, err := time.Parse(time.RFC3339, strings.TrimSpace(fmt.Sprint(args["mutedUntilUtc"])))
	if err != nil {
		return fmt.Errorf("invalid --until: use a time with a timezone, such as 2027-02-01T08:00:00Z")
	}
	if !until.After(now) {
		return fmt.Errorf("invalid --until: must be in the future")
	}
	// The server would quietly shorten a longer mute.
	if until.After(now.UTC().AddDate(0, 0, itMaxMuteDays)) {
		return fmt.Errorf("invalid --until: must be at most %d days ahead", itMaxMuteDays)
	}
	args["mutedUntilUtc"] = until.UTC().Format(time.RFC3339)
	return nil
}

var itPolicyTime = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d:[0-5]\d(\.\d{1,7})?$`)

// itPolicyFields lists every policy field. The save is a full replace, so a missing field would silently
// go back to its default; only the GUIDs may be left out, because the API omits them when they are empty.
var itPolicyFields = map[string]func(any) string{
	"enabled":                     policyBool,
	"morningDigestEnabled":        policyBool,
	"workStartLocal":              policyTime,
	"workEndLocal":                policyTime,
	"morningDigestTimeLocal":      policyTime,
	"weekendMinimumSeverity":      policySeverity,
	"workingHoursMinimumSeverity": policySeverity,
	"scheduleGuid":                policyGUID,
	"fallbackUserGuid":            policyGUID,
	"escalationUserGuid":          policyGUID,
	"nightMinimumSeverity": func(value any) string {
		if text, _ := value.(string); !strings.EqualFold(text, "critical") {
			return "must be critical; only critical alerts may disturb at night"
		}
		return ""
	},
	"escalationMinutes": func(value any) string {
		if minutes, ok := wholeNumber(value); !ok || minutes < 1 || minutes > 1440 {
			return "must be a whole number between 1 and 1440"
		}
		return ""
	},
	"timeZoneId": func(value any) string {
		text, _ := value.(string)
		if _, err := time.LoadLocation(text); err != nil || text == "" || text == "Local" {
			return "must be an IANA time zone such as Atlantic/Reykjavik"
		}
		return ""
	},
}

func policyBool(value any) string {
	if _, ok := value.(bool); !ok {
		return "must be true or false"
	}
	return ""
}

func policyTime(value any) string {
	if text, _ := value.(string); !itPolicyTime.MatchString(text) {
		return "must be a time such as 08:00:00"
	}
	return ""
}

func policySeverity(value any) string {
	if text, _ := value.(string); !containsExact(itAlertSeverities, strings.ToLower(text)) {
		return "must be one of " + strings.Join(itAlertSeverities, ", ")
	}
	return ""
}

func policyGUID(value any) string {
	if text, _ := value.(string); value != nil && (!uuidValuePattern.MatchString(text) || text == emptyUUIDValue) {
		return "must be a non-empty GUID or null"
	}
	return ""
}

func validateITQuietPolicy(args map[string]any) error {
	for _, name := range sortedKeys(args) {
		if itPolicyFields[name] == nil {
			return fmt.Errorf("unknown policy field %q", security.SafeText(name))
		}
	}
	for _, name := range sortedKeys(itPolicyFields) {
		value, given := args[name]
		if !given {
			if strings.HasSuffix(name, "Guid") {
				continue
			}
			return fmt.Errorf("the policy file has no %s; start from: it noise policy -o json", name)
		}
		if problem := itPolicyFields[name](value); problem != "" {
			return fmt.Errorf("invalid %s: %s", name, problem)
		}
	}
	return nil
}

func sortedKeys[V any](values map[string]V) []string {
	return slices.Sorted(maps.Keys(values))
}

func wholeNumber(value any) (int, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	parsed, err := strconv.Atoi(number.String())
	return parsed, err == nil
}

func renderITNoiseSummary(w io.Writer, data json.RawMessage) error {
	var summary struct {
		Days             int   `json:"days"`
		TotalAlerts      int   `json:"totalAlerts"`
		TotalOccurrences int64 `json:"totalOccurrences"`
		Snoozed          int   `json:"snoozedAlertsCount"`
		Storms           int   `json:"stormAlertsCount"`
		WithoutWorkorder int   `json:"alertsWithoutWorkorderCount"`
		TopNoisyAlerts   []struct {
			AlertGUID    string     `json:"alertGuid"`
			Title        string     `json:"title"`
			PeakSeverity string     `json:"peakSeverity"`
			Count        int64      `json:"occurrenceCount"`
			HasWorkorder bool       `json:"hasWorkorder"`
			Muted        bool       `json:"isCurrentlySnoozed"`
			MutedUntil   *time.Time `json:"snoozedUntilUtc"`
			LastSeen     time.Time  `json:"lastSeenAtUtc"`
		} `json:"topNoisyAlerts"`
		Suggestions []struct {
			GUID       string     `json:"suggestionGuid"`
			Kind       string     `json:"kind"`
			Target     string     `json:"targetTitle"`
			Reason     string     `json:"reason"`
			Breaches   *int       `json:"recommendedBreachCount"`
			Cooldown   *int       `json:"recommendedCooldownMinutes"`
			MutedUntil *time.Time `json:"recommendedMuteUntilUtc"`
		} `json:"suggestions"`
	}
	if err := json.Unmarshal(data, &summary); err != nil {
		return fmt.Errorf("reading the noise summary: %w", err)
	}
	const minute = "2006-01-02 15:04"

	fmt.Fprintf(w, "Last %d days: %d alerts seen %d times. %d muted now, %d alert storms, %d without a work order.\n",
		summary.Days, summary.TotalAlerts, summary.TotalOccurrences, summary.Snoozed, summary.Storms, summary.WithoutWorkorder)
	if len(summary.TopNoisyAlerts) > 0 {
		fmt.Fprintln(w)
		table := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		fmt.Fprintln(table, "TIMES\tPEAK\tALERT\tLAST SEEN (UTC)\tMUTED UNTIL (UTC)\tWORK ORDER\tALERT GUID")
		for _, alert := range summary.TopNoisyAlerts {
			muted, workorder := "-", "no"
			if alert.Muted {
				muted = "yes"
				if alert.MutedUntil != nil {
					muted = alert.MutedUntil.UTC().Format(minute)
				}
			}
			if alert.HasWorkorder {
				workorder = "yes"
			}
			fmt.Fprintf(table, "%d\t%s\t%s\t%s\t%s\t%s\t%s\n", alert.Count, security.SafeText(alert.PeakSeverity), security.SafeText(alert.Title),
				alert.LastSeen.UTC().Format(minute), muted, workorder, security.SafeText(alert.AlertGUID))
		}
		if err := table.Flush(); err != nil {
			return err
		}
	}

	if len(summary.Suggestions) == 0 {
		fmt.Fprintln(w, "\nNo suggestions.")
		return nil
	}
	fmt.Fprintln(w, "\nSuggestions:")
	for _, suggestion := range summary.Suggestions {
		var changes []string
		if suggestion.Breaches != nil {
			changes = append(changes, fmt.Sprintf("wait for %d breaches", *suggestion.Breaches))
		}
		if suggestion.Cooldown != nil {
			changes = append(changes, fmt.Sprintf("pause %d minutes between actions", *suggestion.Cooldown))
		}
		if suggestion.MutedUntil != nil {
			changes = append(changes, "mute until "+suggestion.MutedUntil.UTC().Format(minute)+" UTC")
		}
		if len(changes) == 0 {
			changes = append(changes, security.SafeText(suggestion.Kind))
		}
		fmt.Fprintf(w, "  %s  %s: %s. %s\n", security.SafeText(suggestion.GUID), security.SafeText(suggestion.Target),
			strings.Join(changes, ", "), security.SafeText(suggestion.Reason))
	}
	fmt.Fprintln(w, "\nTo apply some, save this summary with -o json and run: it noise approve --summary-file FILE")
	return nil
}

// renderITNoiseApproval prints the whole undo token; the generic table would cut it and make undo impossible.
func renderITNoiseApproval(w io.Writer, data json.RawMessage) error {
	var approval struct {
		BatchGUID string `json:"batchGuid"`
		Applied   int    `json:"appliedCount"`
		UndoToken string `json:"undoToken"`
	}
	if err := json.Unmarshal(data, &approval); err != nil {
		return fmt.Errorf("reading the approval: %w", err)
	}
	fmt.Fprintf(w, "Applied %d. Suggestions that no longer match the alerts are skipped.\nBatch: %s\n", approval.Applied, security.SafeText(approval.BatchGUID))
	if approval.Applied > 0 {
		fmt.Fprintf(w, "Undo with: it noise undo --confirm --undo-token %s\n", security.SafeText(approval.UndoToken))
	}
	return nil
}
