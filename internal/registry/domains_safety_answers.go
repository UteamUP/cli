package registry

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/security"
)

// safetyAnswer checks and shows the answer of one safety command. The shared table shortens names and prints
// "(no items)" for an empty list, so these commands never use it.
type safetyAnswer struct {
	// failed says what is unknown now that there is no usable answer.
	failed func(error) error
	// lines refuses any answer that could be mistaken for "nobody".
	lines func(json.RawMessage) ([]string, error)
}

// safetyAnswerFor returns nil for every other command. Call it before the route takes the GUIDs out of args.
func safetyAnswerFor(action Action, args, query map[string]any) *safetyAnswer {
	switch action.ToolName {
	case safetyPeopleOnTool, safetyBlockersTool:
		asset := safetyArg(args, "assetGuid")
		return &safetyAnswer{failed: rosterUnavailable, lines: func(data json.RawMessage) ([]string, error) {
			return machineRosterLines(action, asset, data)
		}}
	case safetyStopsTool:
		location := safetyArg(query, "locationGuid")
		return &safetyAnswer{failed: stopsUnavailable, lines: func(data json.RawMessage) ([]string, error) {
			return openStopLines(location, data)
		}}
	case safetyStopShowTool:
		stop := safetyArg(args, "stopGuid")
		return &safetyAnswer{failed: stopUnavailable, lines: func(data json.RawMessage) ([]string, error) {
			return oneStopLines(stop, data)
		}}
	case safetyStopHereTool:
		location := safetyArg(args, "locationGuid")
		return &safetyAnswer{failed: stopNotConfirmed(location), lines: func(data json.RawMessage) ([]string, error) {
			return raisedStopLines(location, data)
		}}
	case safetySupervisorTool:
		location := safetyArg(args, "locationGuid")
		return &safetyAnswer{failed: supervisorUnavailable, lines: func(data json.RawMessage) ([]string, error) {
			return supervisorLines(location, data)
		}}
	case safetyMyAlertTool:
		return &safetyAnswer{failed: alertUnavailable, lines: myAlertLines}
	case safetyEntryWatchTool:
		permit := safetyArg(args, "workPermitGuid")
		return &safetyAnswer{failed: entryUnavailable, lines: func(data json.RawMessage) ([]string, error) {
			return entryWatchLines(permit, data)
		}}
	case safetyEntryWatchesTool:
		page := safetyArg(query, "page")
		return &safetyAnswer{failed: entryUnavailable, lines: func(data json.RawMessage) ([]string, error) {
			return entryWatchPageLines(page, data)
		}}
	case safetyEntryLimitsTool:
		permit := safetyArg(args, "workPermitGuid")
		check, _ := args["checkIntervalMinutes"].(int)
		air, _ := args["airMaxAgeMinutes"].(int)
		return &safetyAnswer{failed: limitsNotConfirmed(permit), lines: func(data json.RawMessage) ([]string, error) {
			return savedLimitLines(check, air, data)
		}}
	}
	return nil
}

func safetyArg(values map[string]any, name string) string {
	if values[name] == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(values[name]))
}

func (a *safetyAnswer) print(format output.Format, data json.RawMessage) error {
	lines, err := a.lines(data)
	if err != nil {
		return a.failed(err)
	}
	if format != output.FormatTable {
		fmt.Fprintln(os.Stderr, "This is what was recorded. An empty list or field means unknown. Check on site.")
		return output.Print(format, data)
	}
	fmt.Println(strings.Join(lines, "\n"))
	return nil
}

// nothingSaved is true only when the server refused the request itself, or it was never sent. The error must be the
// direct one: a wrapped error can come from another request, such as looking up where to send this one.
func nothingSaved(err error) bool {
	switch refusal := err.(type) {
	case *clierrors.APIError:
		return refusal.StatusCode >= 400 && refusal.StatusCode < 500 && refusal.StatusCode != 408
	case *clierrors.NotAuthenticatedError, *clierrors.AuthError:
		return true
	}
	return false
}

// told keeps apart a field that the server left out and one that it says is empty. Only the second is an answer.
type told[T any] struct {
	present bool
	value   *T
}

// UnmarshalJSON also runs for null.
func (t *told[T]) UnmarshalJSON(data []byte) error {
	t.present = true
	return json.Unmarshal(data, &t.value)
}

func realGUID(value string) bool {
	return uuidValuePattern.MatchString(value) && value != emptyUUIDValue
}

func trimmedText(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

// safetyText is a value for the terminal, or the words for a value that was not given.
func safetyText(value *string, missing string) string {
	if text := security.SafeText(trimmedText(value)); text != "" {
		return text
	}
	return missing
}

func safetyCount(value *int) string {
	if value == nil {
		return "unknown"
	}
	return fmt.Sprint(*value)
}

func parseSafetyTime(value string) (time.Time, bool) {
	at, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		// The field is UTC by contract even when the offset is missing.
		at, err = time.Parse("2006-01-02T15:04:05.999999999", value)
	}
	return at, err == nil && at.Year() > 1
}

func describeSafetyTime(at time.Time) string {
	const layout = "2006-01-02 15:04"
	return fmt.Sprintf("%s local time (%s UTC)", at.Local().Format(layout), at.UTC().Format(layout))
}

func safetyTimeText(value *string) string {
	if at, ok := parseSafetyTime(trimmedText(value)); ok {
		return describeSafetyTime(at)
	}
	return "time not recorded"
}
