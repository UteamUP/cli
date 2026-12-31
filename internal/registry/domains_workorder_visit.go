package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/uteamup/cli/internal/client"
	clierrors "github.com/uteamup/cli/internal/errors"
	"github.com/uteamup/cli/internal/output"
)

const (
	visitCreateTool = "UteamupWorkorderVisitCreate"
	visitReturnTool = "UteamupWorkorderVisitReturn"
)

var visitLanguagePattern = regexp.MustCompile(`^[A-Za-z]{2}$`)

// Contractor visits let an external worker finish one job from an emailed link. Responses hold
// contractor data or a one-time link, so none of these actions use the profile JSON export.
func workorderVisitCreate() Action {
	return Action{
		Group: "visit", Name: "create", Description: "Email a contractor a link to one work order. Shows the private visitUrl once. Requires WorkOrder.Update",
		ToolName: visitCreateTool, HTTPMethod: "POST", RESTPath: "visits",
		RejectExtraArgs: true, DisableResponseExport: true, SensitiveBodyFields: []string{"email"},
		Flags: []FlagDef{
			{Name: "workorder-guid", BodyName: "workorderGuid", Type: "non-empty-uuid", Required: true, Description: "Work order GUID"},
			{Name: "email", BodyName: "email", Type: "string", Required: true, Description: "Contractor email. Only this inbox receives the verification code"},
			{Name: "expires-in-days", BodyName: "expiresInDays", Type: "int", Default: 7, Description: "Days until the link expires (1-30)"},
			{Name: "language", BodyName: "language", Type: "string", Default: "en", Description: "Two-letter language code for the email"},
		},
	}
}

func workorderVisitList() Action {
	return Action{
		Group: "visit", Name: "list", Description: "List contractor visits and submitted evidence for a work order, newest first. Requires WorkOrder.Update",
		ToolName: "UteamupWorkorderVisitList", HTTPMethod: "GET", RESTPath: "visits/by-workorder/{workorderGuid}",
		RejectExtraArgs: true, DisableResponseExport: true,
		Args: []ArgDef{{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "non-empty-uuid"}},
	}
}

func workorderVisitAccept() Action {
	return Action{
		Group: "visit", Name: "accept", Description: "Accept the exact submitted revision as a signed-in person. API keys only get a review link. " +
			"Never completes the work order or signs a permit. Requires WorkOrder.Approve",
		ToolName: "UteamupWorkorderVisitAccept", HTTPMethod: "POST", RESTPath: "visits/{visitGuid}/accept",
		PersonDecision: true, RejectExtraArgs: true, DisableResponseExport: true,
		Args:  []ArgDef{visitGuidArg()},
		Flags: []FlagDef{visitRevisionFlag()},
	}
}

func workorderVisitReturn() Action {
	return Action{
		Group: "visit", Name: "return", Description: "Send the exact submitted revision back to the contractor with a reason. Requires WorkOrder.Approve",
		ToolName: visitReturnTool, HTTPMethod: "POST", RESTPath: "visits/{visitGuid}/return",
		RejectExtraArgs: true, DisableResponseExport: true, SensitiveBodyFields: []string{"note"},
		Args: []ArgDef{visitGuidArg()},
		Flags: []FlagDef{
			visitRevisionFlag(),
			{Name: "note", BodyName: "note", Type: "string", Required: true, Description: "What the contractor must correct (1-1000 characters)"},
		},
	}
}

func workorderVisitRevoke() Action {
	return Action{
		Group: "visit", Name: "revoke", Description: "Stop a contractor link and session immediately. Keeps submitted evidence. Requires WorkOrder.Update",
		ToolName: "UteamupWorkorderVisitRevoke", HTTPMethod: "POST", RESTPath: "visits/{visitGuid}/revoke",
		RejectExtraArgs: true, DisableResponseExport: true,
		Args: []ArgDef{visitGuidArg()},
	}
}

func visitGuidArg() ArgDef {
	return ArgDef{Name: "visitGuid", Description: "Visit GUID", Required: true, Type: "non-empty-uuid"}
}

func visitRevisionFlag() FlagDef {
	return FlagDef{Name: "revision", BodyName: "revision", Type: "non-empty-uuid", Required: true, Description: "Revision GUID of the submission you reviewed, from visit list"}
}

// Errors never repeat the value, because a private link may have been pasted by mistake.
func validateWorkorderVisitAction(action Action, args map[string]any) error {
	switch action.ToolName {
	case visitCreateTool:
		raw, _ := args["email"].(string)
		email := strings.TrimSpace(raw)
		address, err := mail.ParseAddress(email)
		if err != nil || address.Address != email || len(email) > 254 || strings.ContainsFunc(email, unicode.IsControl) {
			return fmt.Errorf("--email must be one plain email address")
		}
		args["email"] = email
		if days, ok := args["expiresInDays"].(int); !ok || days < 1 || days > 30 {
			return fmt.Errorf("--expires-in-days must be between 1 and 30")
		}
		if language, _ := args["language"].(string); !visitLanguagePattern.MatchString(language) {
			return fmt.Errorf("--language must be a two-letter code")
		}
	case visitReturnTool:
		// The API counts UTF-16 units.
		note, _ := args["note"].(string)
		if strings.TrimSpace(note) == "" || len(utf16.Encode([]rune(note))) > 1000 {
			return fmt.Errorf("--note must have 1-1000 characters")
		}
	}
	return nil
}

// needsPersonContinuation is true for an API key and false for a signed-in person. A session
// that proves neither is refused, so it can never be treated as a person's approval.
func needsPersonContinuation(apiClient *client.APIClient) (bool, error) {
	person, apiKey, err := apiClient.SessionPrincipal()
	if err != nil {
		return false, err
	}
	if !person && !apiKey {
		return false, clierrors.NewAuthError("this decision needs a signed-in person. Run \"ut login\" and retry", nil)
	}
	return apiKey, nil
}

// personContinuation keeps only the review link. Any other response is an error, so a key
// can never display a saved acceptance.
func personContinuation(result json.RawMessage, visitGuid any) (json.RawMessage, error) {
	var next struct {
		VisitGuid      string `json:"visitGuid"`
		ReviewURL      string `json:"reviewUrl"`
		RequiresPerson bool   `json:"requiresPerson"`
	}
	invalid := fmt.Errorf("the server did not return a review link. Nothing was confirmed; ask a signed-in person to check the visit")
	if json.Unmarshal(result, &next) != nil || !next.RequiresPerson || !strings.EqualFold(next.VisitGuid, fmt.Sprint(visitGuid)) {
		return nil, invalid
	}
	link, err := url.Parse(next.ReviewURL)
	if err != nil || link.Scheme != "https" || link.Host == "" || link.User != nil {
		return nil, invalid
	}
	return json.Marshal(next)
}

// presentVisitInvitation warns when the email failed and, for the table, lifts the nested visit
// up so its GUID is readable beside the link. JSON and YAML keep the API shape.
func presentVisitInvitation(stderr io.Writer, format output.Format, result json.RawMessage) json.RawMessage {
	var invitation struct {
		Visit     map[string]any `json:"visit"`
		VisitURL  string         `json:"visitUrl"`
		EmailSent bool           `json:"emailSent"`
	}
	if json.Unmarshal(result, &invitation) != nil || invitation.VisitURL == "" {
		return result
	}
	if !invitation.EmailSent {
		fmt.Fprintln(stderr, "Warning: the invitation email was not sent. Give visitUrl to the contractor privately. The verification code still goes only to the invited email.")
	}
	if format != output.FormatTable || invitation.Visit == nil {
		return result
	}
	invitation.Visit["visitUrl"] = invitation.VisitURL
	invitation.Visit["emailSent"] = invitation.EmailSent
	flat, err := json.Marshal(invitation.Visit)
	if err != nil {
		return result
	}
	return flat
}
