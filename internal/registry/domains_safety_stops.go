package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/client"
	"github.com/uteamup/cli/internal/security"
)

const (
	safetyStopsTool      = "UteamupSafetyStops"
	safetyStopShowTool   = "UteamupSafetyStopGet"
	safetyStopHereTool   = "UteamupSafetyStop"
	safetySupervisorTool = "UteamupSafetySiteSupervisor"

	safetyStopsPath      = "/api/safety/stops"
	safetyIdempotencyKey = "Idempotency-Key"

	// There is no command for any of this on purpose. It needs the person in front of the place or the answer.
	stopInAppOnly = "Lifting a stop, sending it again and answering it are done in the app or on the web."
)

// A stop that a person has confirmed never waits longer than this for the name of the place.
var stopPlaceWait = 5 * time.Second

var errAnotherPlace = errors.New("the answer is about another place")

func safetyPlaceFlag() FlagDef {
	return FlagDef{Name: "location", BodyName: "locationGuid", Type: "non-empty-uuid", Required: true, Description: "Location GUID"}
}

func safetyStops() Action {
	return Action{
		Name: "stops", ToolName: safetyStopsTool, HTTPMethod: "GET", RESTBasePath: safetyStopsPath,
		Description: "Preview · List open stops. An empty list is never a clearance: check on site. " + stopInAppOnly + " Requires SafetyStop.View",
		Flags: []FlagDef{
			{Name: "location", QueryName: "locationGuid", Type: "non-empty-uuid", Description: "Only the stop at this location GUID"},
		},
		RejectExtraArgs: true, DisableResponseExport: true,
	}
}

func safetyStopShow() Action {
	return Action{
		Name: "stop-show", ToolName: safetyStopShowTool, HTTPMethod: "GET", RESTBasePath: safetyStopsPath, RESTPath: "{stopGuid}",
		Description: "Preview · Show one stop, also for 24 hours after it was lifted: since when, who may allow work again, or who lifted it and what was fixed. " + stopInAppOnly + " Requires SafetyStop.View",
		Flags: []FlagDef{
			{Name: "stop", BodyName: "stopGuid", Type: "non-empty-uuid", Required: true, Description: "Stop GUID from safety stops"},
		},
		RejectExtraArgs: true, DisableResponseExport: true,
	}
}

func safetyStopHere() Action {
	return Action{
		Name: "stop-here", ToolName: safetyStopHereTool, HTTPMethod: "POST", RESTBasePath: safetyStopsPath,
		Description: "Preview · Raise a stop at one place and tell the people known there. Shows the place first and records nothing without --confirm. It does not stop machines and does not call for help: in an emergency call 112. Only the supervisor of the place or the company owner can lift it, in the app or on the web. Requires SafetyStop.Create. Location.View is only needed to show the name of the place, and a confirmed stop does not wait for it",
		Flags: []FlagDef{
			safetyPlaceFlag(),
			{Name: "confirm", Type: "bool", LocalOnly: true, Description: "Raise the stop. Without it the place is shown and nothing is recorded or sent. With it the stop is raised although the name of the place cannot be read"},
			{Name: "idempotency-key", HeaderName: safetyIdempotencyKey, Type: "non-empty-uuid", Description: "GUID of this request, made and shown when left out. A repeat with the same GUID gives the stop that this request raised, also after it was lifted. If another stop was already open, this request raised none, and a repeat after that one is lifted can raise a stop. A new stop needs a new GUID"},
		},
		RejectExtraArgs: true, DisableResponseExport: true,
	}
}

func safetySupervisor() Action {
	return Action{
		Name: "supervisor", ToolName: safetySupervisorTool, HTTPMethod: "GET", RESTBasePath: "/api/location", RESTPath: "{locationGuid}/safety-supervisor",
		Description: "Preview · Show the supervisor of one place, who may allow work again there after a stop. Only the company owner chooses the supervisor, in the app or on the web. Requires Location.View",
		Flags:       []FlagDef{safetyPlaceFlag()}, RejectExtraArgs: true, DisableResponseExport: true,
	}
}

func stopsUnavailable(cause error) error {
	return fmt.Errorf("the open stops could not be read, so it is unknown where work is stopped. Check on site: %w", cause)
}

func stopUnavailable(cause error) error {
	return fmt.Errorf("the stop could not be read, so it is unknown whether it is open. It can be read for 24 hours after it was lifted. Check on site: %w", cause)
}

func supervisorUnavailable(cause error) error {
	return fmt.Errorf("the supervisor could not be read, so it is unknown who may allow work again at this place. Check on site: %w", cause)
}

func stopNotConfirmed(location string) func(error) error {
	return func(cause error) error {
		if lifted := (*stopLiftedError)(nil); errors.As(cause, &lifted) {
			return lifted
		}
		if nothingSaved(cause) {
			return fmt.Errorf("this command did not raise a stop. Tell the people there yourself: %w", cause)
		}
		return fmt.Errorf("it is not known whether the stop was recorded. Tell the people there yourself, then look with \"safety stops --location %s\": %w", location, cause)
	}
}

// stopLiftedError is the answer to a repeat of a request whose stop was lifted in the meantime. It is an error, because
// this command must not end as if work were stopped at the place now.
type stopLiftedError struct{ stop safetyStop }

func (e *stopLiftedError) Error() string {
	return fmt.Sprintf("this request raised a stop, and that stop was lifted: %s. Nothing new was recorded or sent, and this stop does not hold work back any more. To stop work there again, run the command with a new --idempotency-key or without one. See what was fixed with \"safety stop-show --stop %s\"",
		safetyTimeText(e.stop.ResolvedAtUTC.value), e.stop.StopGUID)
}

// confirmSafetyStop shows the place and lets the stop go out only with --confirm. A confirmed stop goes out although the
// name of the place cannot be read, because the server checks the place itself. It writes to stderr, so that the output
// of the command itself stays readable for a script.
func confirmSafetyStop(ctx context.Context, cmd *cobra.Command, action Action, args map[string]any, headers map[string]string, api *client.APIClient) error {
	if action.ToolName != safetyStopHereTool {
		return nil
	}
	location := safetyArg(args, "locationGuid")
	args["locationGuid"] = location
	confirmed, _ := cmd.Flags().GetBool("confirm")
	place, err := readStopPlace(ctx, location, api)
	switch {
	case err == nil:
		fmt.Fprintf(cmd.ErrOrStderr(), "Place: %s\n", place)
	case errors.Is(err, errAnotherPlace):
		return fmt.Errorf("no stop was raised. Raise it in the app and tell the people there yourself: %w", err)
	case !confirmed:
		return fmt.Errorf("the name of the place could not be read, so no stop was raised. If %s is the right place, run the same command with --confirm. Tell the people there yourself: %w", location, err)
	default:
		fmt.Fprintf(cmd.ErrOrStderr(), "Place: the name could not be read (%s). The server checks the place.\n", location)
	}
	if !confirmed {
		return fmt.Errorf("nothing was recorded or sent. If this is the right place, run the same command with --confirm")
	}
	if headers[safetyIdempotencyKey] == "" {
		key, keyErr := newRequestGUID()
		if keyErr != nil {
			return fmt.Errorf("no stop was raised. Generate --idempotency-key: %w", keyErr)
		}
		headers[safetyIdempotencyKey] = key
	}
	fmt.Fprintf(cmd.ErrOrStderr(), "Request: --idempotency-key %s\n", security.SafeText(headers[safetyIdempotencyKey]))
	return nil
}

func readStopPlace(ctx context.Context, location string, api *client.APIClient) (string, error) {
	wait, cancel := context.WithTimeout(ctx, stopPlaceWait)
	defer cancel()
	data, err := api.CallREST(wait, "GET", "/api/location/"+location, nil, nil, "get")
	if err != nil {
		return "", err
	}
	return stopPlace(location, data)
}

func stopPlace(location string, data json.RawMessage) (string, error) {
	var place struct {
		GUID             string  `json:"guid"`
		Name             *string `json:"name"`
		FormattedAddress *string `json:"formattedAddress"`
		Street           *string `json:"street"`
		City             *string `json:"city"`
	}
	if err := json.Unmarshal(data, &place); err != nil {
		return "", fmt.Errorf("invalid location response: %w", err)
	}
	if place.GUID != "" && !strings.EqualFold(place.GUID, location) {
		return "", errAnotherPlace
	}
	name := safetyText(place.Name, "")
	if place.GUID == "" || name == "" {
		return "", fmt.Errorf("the response does not name the requested place")
	}
	parts := []string{name}
	if address := safetyText(place.FormattedAddress, ""); address != "" {
		parts = append(parts, address)
	} else {
		for _, part := range []*string{place.Street, place.City} {
			if text := safetyText(part, ""); text != "" {
				parts = append(parts, text)
			}
		}
	}
	return fmt.Sprintf("%s (%s)", strings.Join(parts, ", "), location), nil
}

type safetyStop struct {
	StopGUID       string       `json:"stopGuid"`
	LocationGUID   string       `json:"locationGuid"`
	LocationName   string       `json:"locationName"`
	StoppedAtUTC   string       `json:"stoppedAtUtc"`
	MyResponse     *string      `json:"myResponse"`
	PushFailed     *bool        `json:"pushFailed"`
	ResolverName   *string      `json:"resolverName"`
	RecipientCount *int         `json:"recipientCount"`
	ResolvedAtUTC  told[string] `json:"resolvedAtUtc"`
	ResolvedByName *string      `json:"resolvedByName"`
	Remedy         *string      `json:"remedy"`
}

func (s safetyStop) isOpen() bool { return s.ResolvedAtUTC.value == nil }

func (s safetyStop) check() error {
	if _, timed := parseSafetyTime(s.StoppedAtUTC); !timed || !realGUID(s.StopGUID) || !realGUID(s.LocationGUID) ||
		strings.TrimSpace(s.LocationName) == "" {
		return fmt.Errorf("a stop has no GUID, place or time")
	}
	if !s.ResolvedAtUTC.present {
		return fmt.Errorf("a stop does not say whether it is open")
	}
	if _, timed := parseSafetyTime(trimmedText(s.ResolvedAtUTC.value)); !s.isOpen() && !timed {
		return fmt.Errorf("a stop was lifted at an unreadable time")
	}
	return nil
}

func (s safetyStop) lines() []string {
	place := fmt.Sprintf("%s (%s)", security.SafeText(s.LocationName), s.LocationGUID)
	id := "  Stop: " + s.StopGUID
	since := "  Since: " + safetyTimeText(&s.StoppedAtUTC)
	if !s.isOpen() {
		return []string{
			"Lifted stop at: " + place, id, since,
			"  Lifted: " + safetyTimeText(s.ResolvedAtUTC.value) + ", by " + safetyText(s.ResolvedByName, "a name that is not shown"),
			"  What was fixed: " + safetyText(s.Remedy, "not shown"),
			"  Work was allowed again then. How the place is now is unknown. Check on site.",
		}
	}
	message := "not known whether it went out"
	switch {
	case s.RecipientCount != nil && *s.RecipientCount == 0:
		message = "there was nobody on the list to send it to. Tell the people there yourself"
	case s.PushFailed != nil && *s.PushFailed:
		message = "not handed over for everybody on the list. Somebody may not know about the stop"
	case s.PushFailed != nil:
		message = "handed over for everybody on the list. That does not say that anybody has read it"
	}
	answer := "none recorded"
	if given := safetyText(s.MyResponse, ""); given != "" {
		known, ok := map[string]string{
			"stopped": "you said that you have stopped", "cannotStop": "you said that you cannot stop", "notHere": "you said that you are not there",
		}[given]
		if answer = known; !ok {
			answer = "not recognized (" + given + ")"
		}
	}
	return []string{
		"Open stop at: " + place, id, since,
		"  May allow work again: " + safetyText(s.ResolverName, "not known"),
		"  People on the list: " + safetyCount(s.RecipientCount) + ". Others may be there",
		"  Message: " + message,
		"  Your answer: " + answer,
	}
}

const stopIsNoClearance = "A stop holds work back. It does not stop machines. Check on site."

func openStopLines(location string, data json.RawMessage) ([]string, error) {
	var stops []safetyStop
	if err := json.Unmarshal(data, &stops); err != nil {
		return nil, fmt.Errorf("invalid stop response: %w", err)
	}
	if stops == nil {
		return nil, fmt.Errorf("the response has no list of stops")
	}
	if len(stops) == 0 {
		return []string{"No open stop is recorded. Whether it is all right to work there is unknown. Check on site."}, nil
	}
	lines := []string{fmt.Sprintf("Open stops: %d", len(stops))}
	for _, stop := range stops {
		if err := stop.check(); err != nil {
			return nil, err
		}
		if !stop.isOpen() || location != "" && !strings.EqualFold(stop.LocationGUID, location) {
			return nil, fmt.Errorf("the response has a stop that was not asked for")
		}
		lines = append(lines, stop.lines()...)
	}
	return append(lines, stopIsNoClearance, stopInAppOnly), nil
}

func parseStop(data json.RawMessage) (*safetyStop, error) {
	var stop safetyStop
	if err := json.Unmarshal(data, &stop); err != nil {
		return nil, fmt.Errorf("invalid stop response: %w", err)
	}
	return &stop, stop.check()
}

func oneStopLines(guid string, data json.RawMessage) ([]string, error) {
	stop, err := parseStop(data)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(stop.StopGUID, guid) {
		return nil, fmt.Errorf("the response is not for the requested stop")
	}
	if !stop.isOpen() {
		return stop.lines(), nil
	}
	return append(stop.lines(), stopIsNoClearance, stopInAppOnly), nil
}

func raisedStopLines(location string, data json.RawMessage) ([]string, error) {
	stop, err := parseStop(data)
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(stop.LocationGUID, location) {
		return nil, fmt.Errorf("the response is not a stop at the requested place")
	}
	if !stop.isOpen() {
		return nil, &stopLiftedError{stop: *stop}
	}
	return append(append([]string{"The stop is recorded."}, stop.lines()...),
		"If a stop was already open there, this is that stop and nothing new was sent.",
		"It does not stop machines and does not call for help. In an emergency call 112.",
		stopInAppOnly), nil
}

type supervisorPerson struct {
	Name     *string `json:"name"`
	JobTitle *string `json:"jobTitle"`
}

type placeSupervisor struct {
	LocationGUID string                 `json:"locationGuid"`
	Supervisor   told[supervisorPerson] `json:"supervisor"`
	IsActive     *bool                  `json:"isActive"`
	ChangedAtUTC *string                `json:"changedAtUtc"`
}

func supervisorLines(location string, data json.RawMessage) ([]string, error) {
	var place placeSupervisor
	if err := json.Unmarshal(data, &place); err != nil {
		return nil, fmt.Errorf("invalid supervisor response: %w", err)
	}
	if !strings.EqualFold(place.LocationGUID, location) {
		return nil, fmt.Errorf("the response is not for the requested place")
	}
	person := place.Supervisor.value
	if !place.Supervisor.present || place.IsActive == nil || person == nil && *place.IsActive {
		return nil, fmt.Errorf("the response does not say whether a supervisor is chosen")
	}
	const choosing = "Only the company owner chooses the supervisor, in the app or on the web."
	if person == nil {
		return []string{
			"No supervisor is chosen for this place. The company owner may allow work again there after a stop.",
			"Who looks after the place today is unknown. Check on site.", choosing,
		}, nil
	}
	name := safetyText(person.Name, "Name not recorded")
	if title := safetyText(person.JobTitle, ""); title != "" {
		name += ", " + title
	}
	lines := []string{"Supervisor: " + name, "Chosen: " + safetyTimeText(place.ChangedAtUTC)}
	if *place.IsActive {
		lines = append(lines, "This person or the company owner may allow work again there after a stop.")
	} else {
		lines = append(lines, "This person can no longer act. The company owner may allow work again there after a stop.")
	}
	return append(lines, "Whether the supervisor is there now is unknown. Check on site.", choosing), nil
}
