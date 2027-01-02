package registry

import (
	"encoding/json"
	"fmt"
)

const (
	safetyMyAlertTool = "UteamupEmergencyHelpMine"

	alertInAppOnly = "Answering, checking in and ending an alert are done in the app or on the web. In an emergency call 112."
)

func safetyMyAlert() Action {
	return Action{
		Name: "my-alert", ToolName: safetyMyAlertTool, HTTPMethod: "GET", RESTBasePath: "/api/emergency-help", RESTPath: "mine",
		Description:     "Preview · Show your own open call for help or running check-in deadline, and who has answered. Read only. Calling for help, answering, ending an alert and confirming a phone number are done by the person in the app or on the web. In an emergency call 112",
		RejectExtraArgs: true, DisableResponseExport: true,
	}
}

func alertUnavailable(cause error) error {
	return fmt.Errorf("your alert could not be read, so it is unknown whether one is open and whether anybody has answered. In an emergency call 112: %w", cause)
}

type myAlert struct {
	IncidentGUID    told[string]     `json:"incidentGuid"`
	State           *string          `json:"state"`
	IsDrill         *bool            `json:"isDrill"`
	CheckInDueAtUTC *string          `json:"checkInDueAtUtc"`
	Deliveries      *[]alertDelivery `json:"deliveries"`
	ReachedNobody   *bool            `json:"reachedNobody"`
	PagingStopped   bool             `json:"pagingStopped"`
	SomeoneWithThem *bool            `json:"someoneWithThem"`
	CalledAtUTC     *string          `json:"calledAtUtc"`
	CalledByName    *string          `json:"calledByName"`
}

type alertDelivery struct {
	ResponderName *string `json:"responderName"`
	Push          string  `json:"push"`
	SMS           string  `json:"sms"`
	Answer        *string `json:"answer"`
	AnsweredAtUTC *string `json:"answeredAtUtc"`
}

var alertAnswerText = map[string]string{
	"seen": "has seen it", "called": "has called 112", "on_the_way": "is on the way", "with_them": "says that they are with you",
}

// The server knows what it handed on. It never knows that anything arrived.
var alertMessageText = map[string]string{
	"submitted": "handed on, not known whether it arrived", "failed": "failed", "unavailable": "no way to send it",
	"not_configured": "not set up", "sms_limit": "not sent, the limit is reached", "drill": "not sent in a drill",
}

func alertMessage(code string) string {
	if text, ok := alertMessageText[code]; ok {
		return text
	}
	return "not known"
}

func (d alertDelivery) describe() string {
	name := safetyText(d.ResponderName, "Name not shown")
	if answer := safetyText(d.Answer, ""); answer != "" {
		text, known := alertAnswerText[answer]
		if !known {
			text = "gave an answer that is not recognized (" + answer + ")"
		}
		return fmt.Sprintf("- %s %s, %s", name, text, safetyTimeText(d.AnsweredAtUTC))
	}
	return fmt.Sprintf("- %s: no answer recorded. App message: %s. SMS: %s", name, alertMessage(d.Push), alertMessage(d.SMS))
}

func myAlertLines(data json.RawMessage) ([]string, error) {
	var alert myAlert
	if err := json.Unmarshal(data, &alert); err != nil {
		return nil, fmt.Errorf("invalid alert response: %w", err)
	}
	if !alert.IncidentGUID.present {
		return nil, fmt.Errorf("the response does not say whether an alert is open")
	}
	if alert.IncidentGUID.value == nil {
		return []string{
			"No open alert of yours is recorded in this company. Whether anybody needs help is unknown. Check on site.", alertInAppOnly,
		}, nil
	}
	if !realGUID(*alert.IncidentGUID.value) {
		return nil, fmt.Errorf("the alert has no GUID")
	}
	kind := "not known whether it is a drill"
	if alert.IsDrill != nil && *alert.IsDrill {
		kind = "a drill"
	} else if alert.IsDrill != nil {
		kind = "a real alert, not a drill"
	}
	lines := []string{"Alert: " + *alert.IncidentGUID.value, "Kind: " + kind}
	state := safetyText(alert.State, "not known")
	if state == "waiting" {
		return append(lines,
			"State: waiting for your check-in. The alert goes out if you have not checked in by "+safetyTimeText(alert.CheckInDueAtUTC)+".",
			alertInAppOnly), nil
	}
	if state == "alerting" {
		state = "open"
	}
	lines = append(lines, "State: "+state)
	lines = append(lines, alert.peopleLines()...)
	return append(lines, alert.helpLines()...), nil
}

func (a myAlert) peopleLines() []string {
	if a.Deliveries == nil {
		return []string{"Who is on the list is unknown."}
	}
	answered := 0
	var people []string
	for _, person := range *a.Deliveries {
		if trimmedText(person.Answer) != "" {
			answered++
		}
		people = append(people, person.describe())
	}
	lines := append([]string{fmt.Sprintf("People on the list: %d. Answered: %d", len(*a.Deliveries), answered)}, people...)
	switch {
	case answered > 0:
	case a.ReachedNobody != nil && *a.ReachedNobody:
		lines = append(lines, "No message could be handed on and there is no answer. Call somebody yourself.")
	default:
		lines = append(lines, "There is no answer. It is unknown whether anybody has seen the alert.")
	}
	return lines
}

func (a myAlert) helpLines() []string {
	with := "It is not recorded that anybody is with you."
	if a.SomeoneWithThem != nil && *a.SomeoneWithThem {
		with = "Somebody says that they are with you."
	}
	called := "It is not recorded that anybody has called 112."
	if trimmedText(a.CalledAtUTC) != "" {
		called = safetyText(a.CalledByName, "Somebody") + " said that they had called 112, " + safetyTimeText(a.CalledAtUTC) + "."
	}
	lines := []string{with, called}
	if a.PagingStopped {
		lines = append(lines, "No more messages are being sent.")
	}
	return append(lines, alertInAppOnly)
}
