package registry

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/security"
)

const (
	safetyPeopleOnTool = "UteamupSafetyPeopleOn"
	safetyBlockersTool = "UteamupSafetyBlockers"
)

// Both reads return the same asset roster. The server decides tenant and Asset.View on every call.
func safetyRosterAction(name, tool, description string) Action {
	return Action{
		Name: name, Description: "Preview · " + description, ToolName: tool, HTTPMethod: "GET",
		RESTBasePath: "/api/safety/" + name, RESTPath: "{assetGuid}", RejectExtraArgs: true,
		// Names must not outlive the current sign-in and tenant in an export file.
		DisableResponseExport: true,
		Flags: []FlagDef{
			{Name: "asset", BodyName: "assetGuid", Type: "non-empty-uuid", Required: true, Description: "Asset GUID"},
		},
	}
}

func safetyPeopleOn() Action {
	return safetyRosterAction("people-on", safetyPeopleOnTool,
		"Show who has registered on one machine, since when, and what is unknown. An empty list means no one has registered: check on site. Requires Asset.View")
}

func safetyBlockers() Action {
	return safetyRosterAction("blockers", safetyBlockersTool,
		"Show the open roster entries and gaps to resolve before one machine is started or its work is closed. Read only, never a clearance. Requires Asset.View")
}

type machineRoster struct {
	AssetGUID string           `json:"assetGuid"`
	AssetName string           `json:"assetName"`
	State     string           `json:"state"`
	People    *[]machinePerson `json:"people"`
}

type machinePerson struct {
	EntryGUID         string  `json:"entryGuid"`
	Name              *string `json:"name"`
	JoinedAtUTC       string  `json:"joinedAtUtc"`
	Mine              bool    `json:"mine"`
	State             string  `json:"state"`
	ReviewRequestedBy *string `json:"reviewRequestedBy"`
}

func rosterUnavailable(cause error) error {
	return fmt.Errorf("the machine roster could not be read, so it is unknown who is on the machine. Check on site: %w", cause)
}

// parseMachineRoster refuses any answer that could be mistaken for an empty roster.
func parseMachineRoster(assetGUID string, data json.RawMessage) (*machineRoster, error) {
	var roster machineRoster
	if err := json.Unmarshal(data, &roster); err != nil {
		return nil, fmt.Errorf("invalid roster response: %w", err)
	}
	if !strings.EqualFold(roster.AssetGUID, strings.TrimSpace(assetGUID)) {
		return nil, fmt.Errorf("the response is not for the requested asset")
	}
	if roster.People == nil {
		return nil, fmt.Errorf("the response has no list of people")
	}
	state := "empty"
	for _, person := range *roster.People {
		switch person.State {
		case "registered":
			_, timed := person.joinedAt()
			if trimmedText(person.Name) == "" || !timed {
				return nil, fmt.Errorf("a registered entry has no name or time")
			}
			if state == "empty" {
				state = "registered"
			}
		case "unknown":
			state = "unknown"
		default:
			return nil, fmt.Errorf("an entry has an unrecognized state")
		}
	}
	if roster.State != state {
		return nil, fmt.Errorf("the roster state does not match its entries")
	}
	return &roster, nil
}

func (p machinePerson) joinedAt() (time.Time, bool) { return parseSafetyTime(p.JoinedAtUTC) }

func (p machinePerson) describe() string {
	name := safetyText(p.Name, "")
	var gaps []string
	if name == "" {
		name = "Name not recorded"
		gaps = append(gaps, "name missing")
	}
	if p.Mine {
		name += " (you)"
	}
	since := "time not recorded"
	if at, ok := p.joinedAt(); ok {
		since = "registered " + describeSafetyTime(at)
	} else {
		gaps = append(gaps, "time missing")
	}
	line := name + ", " + since
	if p.State != "unknown" {
		return line
	}
	if reviewer := safetyText(p.ReviewRequestedBy, ""); reviewer != "" {
		gaps = append(gaps, "removal review requested by "+reviewer)
	}
	if len(gaps) == 0 {
		gaps = append(gaps, "record incomplete")
	}
	return line + ". Unknown: " + strings.Join(gaps, ", ")
}

// machineRosterLines lists every entry in full.
func machineRosterLines(action Action, assetGUID string, data json.RawMessage) ([]string, error) {
	roster, err := parseMachineRoster(assetGUID, data)
	if err != nil {
		return nil, err
	}
	name := safetyText(&roster.AssetName, "Name not recorded")
	lines := []string{fmt.Sprintf("Machine: %s (%s)", name, security.SafeText(roster.AssetGUID))}
	if len(*roster.People) == 0 {
		return append(lines, "No one has registered. Check on site."), nil
	}
	heading := "Open entries"
	if action.ToolName == safetyBlockersTool {
		heading = "Open entries to resolve before start or close"
	}
	lines = append(lines, fmt.Sprintf("%s: %d", heading, len(*roster.People)))
	for _, person := range *roster.People {
		lines = append(lines, "- "+person.describe(), "  Entry: "+security.SafeText(person.EntryGUID))
	}
	if roster.State == "unknown" {
		lines = append(lines, "Some entries are uncertain. Check on site.")
	}
	return append(lines, "This list shows who registered. It does not show who is there now."), nil
}
