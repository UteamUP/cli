package registry

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/output"
	"github.com/uteamup/cli/internal/security"
)

const (
	safetyPeopleOnTool = "UteamupSafetyPeopleOn"
	safetyBlockersTool = "UteamupSafetyBlockers"
)

// Both reads return the same asset roster. The server decides tenant and Asset.View on every call.
func safetyRosterAction(name, tool, description string) Action {
	return Action{
		Name: name, Description: description, ToolName: tool, HTTPMethod: "GET",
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

func isSafetyRoster(action Action) bool {
	return action.ToolName == safetyPeopleOnTool || action.ToolName == safetyBlockersTool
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
			if rosterText(person.Name) == "" || !timed {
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

func rosterText(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}

func (p machinePerson) joinedAt() (time.Time, bool) {
	at, err := time.Parse(time.RFC3339Nano, p.JoinedAtUTC)
	if err != nil {
		// The field is UTC by contract even when the offset is missing.
		at, err = time.Parse("2006-01-02T15:04:05.999999999", p.JoinedAtUTC)
	}
	return at, err == nil && at.Year() > 1
}

func (p machinePerson) describe() string {
	name := security.SafeText(rosterText(p.Name))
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
		const layout = "2006-01-02 15:04"
		since = fmt.Sprintf("registered %s local time (%s UTC)", at.Local().Format(layout), at.UTC().Format(layout))
	} else {
		gaps = append(gaps, "time missing")
	}
	line := name + ", " + since
	if p.State != "unknown" {
		return line
	}
	if reviewer := security.SafeText(rosterText(p.ReviewRequestedBy)); reviewer != "" {
		gaps = append(gaps, "removal review requested by "+reviewer)
	}
	if len(gaps) == 0 {
		gaps = append(gaps, "record incomplete")
	}
	return line + ". Unknown: " + strings.Join(gaps, ", ")
}

// printMachineRoster lists every entry in full. The shared table shortens nested lists, which
// would hide names.
func printMachineRoster(action Action, assetGUID string, format output.Format, data json.RawMessage) error {
	roster, err := parseMachineRoster(assetGUID, data)
	if err != nil {
		return rosterUnavailable(err)
	}
	if format != output.FormatTable {
		return output.Print(format, data)
	}

	name := security.SafeText(strings.TrimSpace(roster.AssetName))
	if name == "" {
		name = "Name not recorded"
	}
	fmt.Printf("Machine: %s (%s)\n", name, security.SafeText(roster.AssetGUID))
	if len(*roster.People) == 0 {
		fmt.Println("No one has registered. Check on site.")
		return nil
	}
	heading := "Open entries"
	if action.ToolName == safetyBlockersTool {
		heading = "Open entries to resolve before start or close"
	}
	fmt.Printf("%s: %d\n", heading, len(*roster.People))
	for _, person := range *roster.People {
		fmt.Printf("- %s\n  Entry: %s\n", person.describe(), security.SafeText(person.EntryGUID))
	}
	if roster.State == "unknown" {
		fmt.Println("Some entries are uncertain. Check on site.")
	}
	fmt.Println("This list shows who registered. It does not show who is there now.")
	return nil
}
