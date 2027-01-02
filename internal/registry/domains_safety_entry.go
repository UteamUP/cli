package registry

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/uteamup/cli/internal/security"
)

const (
	safetyEntryWatchTool   = "UteamupEntryStatus"
	safetyEntryWatchesTool = "UteamupEntrySpaces"
	// REST only. No MCP tool saves the limits.
	safetyEntryLimitsTool = "UteamupEntryLimitsSet"

	entryInAppOnly = "Counting in or out, adding or removing a name and taking over the watch are done by the person at the opening, in the app."
	entryUnknown   = "Whether anybody is inside is unknown. Check on site."

	entryMinutesMax = 1440
	entryPageMax    = 100000
)

func safetyEntryWatch() Action {
	return Action{
		Name: "entry-watch", ToolName: safetyEntryWatchTool, HTTPMethod: "GET", RESTBasePath: "/api/workpermit", RESTPath: "by-guid/{workPermitGuid}/entry",
		Description: "Preview · Show the entry watch of one permit: the last recorded number inside, last contact, air reading, what is missing and the two limits with their revision. Never a permission to go in. " + entryInAppOnly + " Requires WorkPermit.Read or WorkPermit.Attend",
		Flags:       []FlagDef{workPermitFlag()}, RejectExtraArgs: true, DisableResponseExport: true,
	}
}

func safetyEntryWatches() Action {
	return Action{
		Name: "entry-watches", ToolName: safetyEntryWatchesTool, HTTPMethod: "GET", RESTBasePath: "/api/workpermit", RESTPath: "entry/spaces",
		Description: "Preview · List open entry watches, 50 on each page. Every number is from its last event, not from now. An empty list does not say that the spaces are empty: check on site. " + entryInAppOnly + " Requires WorkPermit.Read or WorkPermit.Attend",
		Flags: []FlagDef{
			{Name: "page", QueryName: "page", Type: "int", Default: 1, Description: "Page number, starting at 1"},
		},
		RejectExtraArgs: true, DisableResponseExport: true,
	}
}

func safetyEntryLimitsSet() Action {
	return Action{
		Name: "entry-limits-set", ToolName: safetyEntryLimitsTool, HTTPMethod: "PUT", RESTBasePath: "/api/workpermit", RESTPath: "by-guid/{workPermitGuid}/entry/limits",
		Description: "Preview · Save the two limits that the next entry watch on a permit starts with. Take both from the site's own procedure: there is no default. A watch that is open keeps its own. " + entryInAppOnly + " Requires WorkPermit.Update",
		Flags: []FlagDef{
			workPermitFlag(),
			{Name: "check-minutes", BodyName: "checkIntervalMinutes", Type: "int", Required: true, Description: "Longest time between contacts with those inside, 1-1440 minutes"},
			{Name: "air-minutes", BodyName: "airMaxAgeMinutes", Type: "int", Required: true, Description: "Greatest age of an air reading, 1-1440 minutes"},
			{Name: "revision", Type: "non-empty-uuid", Description: "Revision shown by safety entry-watch. Leave it out only when the permit has no limits"},
		},
		RejectExtraArgs: true, DisableResponseExport: true,
	}
}

func validateSafetyNumbers(action Action, args, query map[string]any) error {
	check := func(flag string, value any, most int) error {
		if number, ok := value.(int); !ok || number < 1 || number > most {
			return fmt.Errorf("invalid --%s: must be between 1 and %d", flag, most)
		}
		return nil
	}
	switch action.ToolName {
	case safetyEntryWatchesTool:
		return check("page", query["page"], entryPageMax)
	case safetyEntryLimitsTool:
		if err := check("check-minutes", args["checkIntervalMinutes"], entryMinutesMax); err != nil {
			return err
		}
		return check("air-minutes", args["airMaxAgeMinutes"], entryMinutesMax)
	}
	return nil
}

func entryUnavailable(cause error) error {
	return fmt.Errorf("the entry watch could not be read, so it is unknown whether anybody is inside. Check on site: %w", cause)
}

func limitsNotConfirmed(permit string) func(error) error {
	return func(cause error) error {
		look := fmt.Sprintf("Read the limits and their revision with \"safety entry-watch --permit %s\"", permit)
		if nothingSaved(cause) {
			return fmt.Errorf("the limits were not saved. %s: %w", look, cause)
		}
		return fmt.Errorf("it is not known whether the limits were saved. %s: %w", look, cause)
	}
}

type entryWatch struct {
	WorkPermitGUID            string         `json:"workPermitGuid"`
	PermitStatus              *string        `json:"permitStatus"`
	ExpiresAt                 *string        `json:"expiresAt"`
	SessionGUID               told[string]   `json:"sessionGuid"`
	AttendantName             *string        `json:"attendantName"`
	AttendantSince            *string        `json:"attendantSince"`
	Ended                     *bool          `json:"ended"`
	LastEventAt               *string        `json:"lastEventAt"`
	LastEventTimeAdjusted     bool           `json:"lastEventTimeAdjusted"`
	Inside                    *int           `json:"inside"`
	CountKnown                *bool          `json:"countKnown"`
	People                    *[]entryPerson `json:"people"`
	Unnamed                   int            `json:"unnamed"`
	NamesHidden               bool           `json:"namesHidden"`
	TakeOver                  *entryTakeOver `json:"takeOver"`
	OutsideRescuer            *string        `json:"outsideRescuer"`
	CheckIntervalMinutes      *int           `json:"checkIntervalMinutes"`
	AirMaxAgeMinutes          *int           `json:"airMaxAgeMinutes"`
	LimitsRevision            *string        `json:"limitsRevision"`
	NextCheckAt               *string        `json:"nextCheckAt"`
	CheckDue                  bool           `json:"checkDue"`
	LastContactAt             *string        `json:"lastContactAt"`
	Air                       *entryAir      `json:"air"`
	AirState                  string         `json:"airState"`
	AllOutAt                  *string        `json:"allOutAt"`
	HelpAt                    *string        `json:"helpAt"`
	InsideWithoutActivePermit bool           `json:"insideWithoutActivePermit"`
	Missing                   *[]string      `json:"missing"`
}

type entryPerson struct {
	Name     *string `json:"name"`
	Since    *string `json:"since"`
	MaybeOut bool    `json:"maybeOut"`
}

type entryTakeOver struct {
	At             *string `json:"at"`
	PreviousInside *int    `json:"previousInside"`
	DeclaredInside *int    `json:"declaredInside"`
}

type entryAir struct {
	MeterName  *string `json:"meterName"`
	Height     *string `json:"height"`
	Reading    *string `json:"reading"`
	MeasuredAt *string `json:"measuredAt"`
	AgeMinutes *int    `json:"ageMinutes"`
}

func (w entryWatch) isOpen() bool { return w.SessionGUID.value != nil && !*w.Ended }

// check refuses an answer that leaves out, or contradicts, whether somebody can be inside.
func (w entryWatch) check(permit string) error {
	if !strings.EqualFold(w.WorkPermitGUID, permit) {
		return fmt.Errorf("the response is not for the requested permit")
	}
	if !w.SessionGUID.present || w.Ended == nil || w.Inside == nil || *w.Inside < 0 || w.CountKnown == nil || w.Missing == nil {
		return fmt.Errorf("the response does not say whether a watch is open or how many are inside")
	}
	if *w.CountKnown && (!w.isOpen() || slices.Contains(*w.Missing, "count")) {
		return fmt.Errorf("the number inside does not match the rest of the response")
	}
	if w.SessionGUID.value == nil {
		return nil
	}
	if _, timed := parseSafetyTime(trimmedText(w.LastEventAt)); !timed || !realGUID(*w.SessionGUID.value) {
		return fmt.Errorf("the watch has no GUID or time")
	}
	return nil
}

func entryWatchLines(permit string, data json.RawMessage) ([]string, error) {
	var watch entryWatch
	if err := json.Unmarshal(data, &watch); err != nil {
		return nil, fmt.Errorf("invalid entry watch response: %w", err)
	}
	if err := watch.check(permit); err != nil {
		return nil, err
	}
	lines := []string{fmt.Sprintf("Permit: %s, status %s, ends: %s", watch.WorkPermitGUID,
		safetyText(watch.PermitStatus, "not known"), safetyTimeText(watch.ExpiresAt))}
	switch {
	case watch.SessionGUID.value == nil:
		lines = append(lines, "No watch is recorded on this permit. "+entryUnknown)
	case !watch.isOpen():
		lines = append(lines, "The last watch ended, last event "+safetyTimeText(watch.LastEventAt)+". "+entryUnknown)
	default:
		lines = append(lines, watch.openLines()...)
	}
	lines = append(lines, watch.airLine(), watch.limitsLine())
	if len(*watch.Missing) > 0 {
		lines = append(lines, "Missing or needs attention:")
		for _, code := range *watch.Missing {
			lines = append(lines, "- "+entryMissing(code))
		}
	}
	return append(lines, "This is never a permission to go in.", entryInAppOnly), nil
}

func (w entryWatch) openLines() []string {
	recorded := safetyTimeText(w.LastEventAt)
	if w.LastEventTimeAdjusted {
		recorded += ", a corrected time because the clock of the phone was wrong"
	}
	lines := []string{fmt.Sprintf("How many are inside is unknown. Last recorded number: %d, %s. Check on site.", *w.Inside, recorded)}
	if *w.CountKnown {
		lines[0] = fmt.Sprintf("Last recorded number inside: %d, %s. That is not a count from now. Check on site.", *w.Inside, recorded)
	}
	lines = append(lines, "On duty: "+safetyText(w.AttendantName, "name not shown")+", since "+safetyTimeText(w.AttendantSince),
		"Rescuer outside: "+safetyText(w.OutsideRescuer, "not shown"))
	if w.People == nil || w.NamesHidden {
		lines = append(lines, "The names of those inside are not shown.")
	} else {
		for _, person := range *w.People {
			line := "- " + safetyText(person.Name, "Name not recorded") + ", counted in " + safetyTimeText(person.Since)
			if person.MaybeOut {
				line += ". May have come out: somebody left without a name"
			}
			lines = append(lines, line)
		}
		if w.Unnamed > 0 {
			lines = append(lines, fmt.Sprintf("- At least %d without a name", w.Unnamed))
		}
	}
	if w.TakeOver != nil {
		lines = append(lines, fmt.Sprintf("Watch taken over %s. Number before: %s. Number from the new person: %s",
			safetyTimeText(w.TakeOver.At), safetyCount(w.TakeOver.PreviousInside), safetyCount(w.TakeOver.DeclaredInside)))
	}
	lines = append(lines, "Last contact: "+safetyTimeText(w.LastContactAt)+". "+nextContact(w.NextCheckAt, w.CheckDue))
	if w.InsideWithoutActivePermit {
		lines = append(lines, "The permit is not in force and somebody may be inside.")
	}
	if trimmedText(w.AllOutAt) != "" {
		// "allOut" is missing evidence only while it was a call to leave and not something that was seen.
		all := "The person on duty recorded that everybody came out, "
		if slices.Contains(*w.Missing, "allOut") {
			all = "Everybody was told to come out. That does not say that they are out, "
		}
		lines = append(lines, all+safetyTimeText(w.AllOutAt))
	}
	if trimmedText(w.HelpAt) != "" {
		lines = append(lines, "Help was marked "+safetyTimeText(w.HelpAt)+". The mark alerted nobody. In an emergency call 112.")
	}
	return lines
}

func nextContact(at *string, due bool) string {
	text := "Next contact: none set"
	if trimmedText(at) != "" {
		text = "Next contact: " + safetyTimeText(at)
	}
	if due {
		text += ". Contact is overdue"
	}
	return text
}

// airLine gives the measurement and its age. It never judges the air.
func (w entryWatch) airLine() string {
	if w.Air == nil {
		return "Air: unknown. No reading is recorded."
	}
	age := safetyCount(w.Air.AgeMinutes)
	reading := fmt.Sprintf("%s at %s, meter %s, measured %s, %s minutes old", safetyText(w.Air.Reading, "value not recorded"),
		safetyText(w.Air.Height, "a height that is not recorded"), safetyText(w.Air.MeterName, "not recorded"),
		safetyTimeText(w.Air.MeasuredAt), age)
	if w.AirState == "recorded" {
		return "Air: " + reading + ". This is a measurement, not a judgement of the air."
	}
	return "Air: unknown now. The last reading is too old or from a watch that has ended: " + reading + "."
}

func (w entryWatch) limitsLine() string {
	if w.CheckIntervalMinutes == nil || w.AirMaxAgeMinutes == nil {
		return "Limits: not set. A watch cannot start before both are saved with safety entry-limits-set."
	}
	owner := "Limits for the next watch"
	if w.isOpen() {
		owner = "Limits of this watch"
	}
	return fmt.Sprintf("%s: contact every %d minutes, air reading at most %d minutes old. Revision on the permit: %s", owner,
		*w.CheckIntervalMinutes, *w.AirMaxAgeMinutes, safetyText(w.LimitsRevision, "none"))
}

func entryMissing(code string) string {
	text, known := map[string]string{
		"activePermit": "the permit is not in force", "permitExpiry": "the permit has no end time", "rescuePlan": "there is no rescue plan",
		"verifiedControls": "controls are missing or not verified", "attendant": "no watch is open", "outsideRescuer": "no rescuer outside is named",
		"airUnknown": "the air is unknown", "count": "the number inside is unknown", "attendantOutside": "the person on duty is counted inside",
		"noAnswer": "the last call got no answer", "contactDue": "contact is overdue", "allOut": "everybody was told to come out", "help": "help was marked",
	}[code]
	if known {
		return text
	}
	return security.SafeText(code)
}

type entrySpacePage struct {
	Items   *[]entrySpace `json:"items"`
	HasMore *bool         `json:"hasMore"`
}

type entrySpace struct {
	WorkPermitGUID string  `json:"workPermitGuid"`
	Title          *string `json:"title"`
	Location       *string `json:"location"`
	Inside         *int    `json:"inside"`
	CountKnown     *bool   `json:"countKnown"`
	LastEventAt    *string `json:"lastEventAt"`
	NextCheckAt    *string `json:"nextCheckAt"`
	CheckDue       bool    `json:"checkDue"`
	AttendantName  *string `json:"attendantName"`
}

func (s entrySpace) lines() ([]string, error) {
	if _, timed := parseSafetyTime(trimmedText(s.LastEventAt)); !timed || !realGUID(s.WorkPermitGUID) ||
		s.Inside == nil || *s.Inside < 0 || s.CountKnown == nil {
		return nil, fmt.Errorf("a watch has no GUID, number or time")
	}
	count := fmt.Sprintf("  How many are inside is unknown. Last recorded number: %d, %s", *s.Inside, safetyTimeText(s.LastEventAt))
	if *s.CountKnown {
		count = fmt.Sprintf("  Last recorded number inside: %d, %s", *s.Inside, safetyTimeText(s.LastEventAt))
	}
	return []string{
		fmt.Sprintf("- %s, %s", safetyText(s.Title, "Title not recorded"), safetyText(s.Location, "place not recorded")),
		"  Permit: " + s.WorkPermitGUID, count, "  On duty: " + safetyText(s.AttendantName, "name not shown"), "  " + nextContact(s.NextCheckAt, s.CheckDue),
	}, nil
}

func entryWatchPageLines(page string, data json.RawMessage) ([]string, error) {
	var watches entrySpacePage
	if err := json.Unmarshal(data, &watches); err != nil {
		return nil, fmt.Errorf("invalid entry watch response: %w", err)
	}
	if watches.Items == nil || watches.HasMore == nil {
		return nil, fmt.Errorf("the response has no complete list of watches")
	}
	if len(*watches.Items) == 0 {
		return []string{fmt.Sprintf("No open watch is recorded on page %s. %s", page, entryUnknown), entryInAppOnly}, nil
	}
	lines := []string{fmt.Sprintf("Open watches on page %s: %d", page, len(*watches.Items))}
	for _, watch := range *watches.Items {
		text, err := watch.lines()
		if err != nil {
			return nil, err
		}
		lines = append(lines, text...)
	}
	if *watches.HasMore {
		lines = append(lines, "There are more watches on the next page.")
	}
	return append(lines, "Every number is from its last event, not from now. Check on site.", entryInAppOnly), nil
}

func savedLimitLines(check, air int, data json.RawMessage) ([]string, error) {
	var saved struct {
		CheckIntervalMinutes int    `json:"checkIntervalMinutes"`
		AirMaxAgeMinutes     int    `json:"airMaxAgeMinutes"`
		Revision             string `json:"revision"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("invalid limits response: %w", err)
	}
	if saved.CheckIntervalMinutes != check || saved.AirMaxAgeMinutes != air || !realGUID(saved.Revision) {
		return nil, fmt.Errorf("the response does not show the limits that were sent")
	}
	return []string{
		fmt.Sprintf("Saved: contact every %d minutes, air reading at most %d minutes old.", check, air),
		"Revision: " + saved.Revision,
		"The next watch on this permit starts with these limits. A watch that is open keeps its own.",
	}, nil
}
