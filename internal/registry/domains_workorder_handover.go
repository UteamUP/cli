package registry

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// Fail before opening a file or creating a client. The server checks the paying
// tenant, the credit limit and the actor's current permissions again.
func validateWorkorderHandover(cmd *cobra.Command, action Action) error {
	flags := cmd.Flags()
	switch action.ToolName {
	case "UteamupWorkorderCloseoutDraft":
		photo, _ := flags.GetString("photo")
		note, _ := flags.GetString("note")
		speech, _ := flags.GetString("transcript")
		if flags.Changed("photo") {
			maximum, _ := flags.GetInt("maximum-credits")
			if strings.TrimSpace(photo) == "" || !flags.Changed("credit-tenant-guid") || maximum <= 0 {
				return fmt.Errorf("--photo needs a file, --credit-tenant-guid and a positive --maximum-credits")
			}
		} else {
			if flags.Changed("credit-tenant-guid") || flags.Changed("maximum-credits") {
				return fmt.Errorf("credit flags apply only to --photo")
			}
			if strings.TrimSpace(note) == "" && strings.TrimSpace(speech) == "" {
				return fmt.Errorf("provide --note, --transcript or --photo")
			}
		}
	case "UteamupWorkorderHandovers":
		if page, _ := flags.GetInt("page"); flags.Changed("page") && (page < 1 || page > 100000) {
			return fmt.Errorf("--page must be between 1 and 100000")
		}
	case "UteamupWorkorderHandoverSend":
		if minutes, _ := flags.GetInt("minutes"); minutes < 0 || minutes > 10080 {
			return fmt.Errorf("--minutes must be between 0 and 10080")
		}
		photos, _ := flags.GetStringSlice("photo-guid")
		seen := make(map[string]bool)
		for _, raw := range photos {
			id := strings.ToLower(strings.TrimSpace(raw))
			if !uuidValuePattern.MatchString(id) || id == emptyUUIDValue || seen[id] {
				return fmt.Errorf("--photo-guid values must be distinct non-empty GUIDs")
			}
			seen[id] = true
		}
	}
	return nil
}

// Close-out drafts and handovers act as the signed-in person. Nothing here completes a work order,
// answers a safety question, signs, or takes a lock off a machine.
func workorderHandoverActions() []Action {
	workorder := ArgDef{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "non-empty-uuid"}
	const quoting = `Repeat the flag, or quote a line with a comma: '"Fill oil, check level"'`
	return []Action{
		{
			Name: "closeout-draft", Description: "Preview. Read time, meter value, cause and spare parts from a note, a transcript or one photo. Saves nothing",
			ToolName: "UteamupWorkorderCloseoutDraft", HTTPMethod: "POST", RESTPath: "by-guid/{workorderGuid}/closeout-prepare",
			FormBody: true, RejectExtraArgs: true, DisableResponseExport: true, Args: []ArgDef{workorder},
			Flags: []FlagDef{
				{Name: "note", Type: "string", Description: "What you did, up to 4000 characters. Costs no credits"},
				{Name: "transcript", Type: "string", Description: "Spoken text that is already written down, up to 4000 characters. Costs no credits"},
				{Name: "photo", Type: "string", UploadFile: true, Description: "Photo to read for whatever the text leaves out. Costs AI credits, so send both credit flags"},
				{Name: "credit-tenant-guid", BodyName: "creditTenantGuid", Type: "non-empty-uuid", Description: "Company that pays for the photo. Must be your current company"},
				{Name: "maximum-credits", BodyName: "maximumCredits", Type: "int", Description: "The most credits the photo may cost"},
				{Name: "language", Type: "string", Description: "Language code, for example is"},
			},
		},
		{
			Name: "handovers", Description: "Preview. Handovers of a work order, newest first, 25 on a page",
			ToolName: "UteamupWorkorderHandovers", HTTPMethod: "GET", RESTPath: "by-guid/{workorderGuid}/handovers",
			RejectExtraArgs: true, DisableResponseExport: true, Args: []ArgDef{workorder},
			Flags: []FlagDef{{Name: "page", QueryName: "page", Type: "int", Description: "Page number, starting at 1"}},
		},
		{
			Name: "handover-send", Description: "Preview. Offer your work order to a named colleague. You stay responsible until they accept",
			ToolName: "UteamupWorkorderHandoverSend", HTTPMethod: "POST", RESTPath: "by-guid/{workorderGuid}/handovers",
			RejectExtraArgs: true, DisableResponseExport: true, Args: []ArgDef{workorder},
			Flags: []FlagDef{
				{Name: "operation-guid", BodyName: "operationGuid", Type: "non-empty-uuid", Required: true, Description: "GUID you make for this offer. Use it again only to retry the same offer"},
				{Name: "recipient-guid", BodyName: "recipientGuid", Type: "non-empty-uuid", Required: true, Description: "User GUID of the colleague who takes over"},
				{Name: "machine-state", BodyName: "machineState", Type: "string", Required: true, Description: "How you leave the machine, up to 500 characters"},
				{Name: "minutes", Type: "int", Required: true, Description: "Minutes you have spent, 0 to 10080"},
				{Name: "open-step", BodyName: "openSteps", Type: "stringSlice", Default: []string{}, MaxItems: 40, Description: "What is left to do. " + quoting},
				{Name: "lock", BodyName: "locks", Type: "stringSlice", Default: []string{}, MaxItems: 40, Description: "A lock that stays on, as information only. No lock is moved or removed. " + quoting},
				{Name: "photo-guid", BodyName: "photoGuids", Type: "stringSlice", Default: []string{}, MaxItems: 12, Description: "Document GUID of a photo already on the work order, repeatable"},
			},
		},
		{
			Name: "handover-accept", Description: "Preview. Accept a handover offered to you and become responsible for the work order",
			ToolName: "UteamupWorkorderHandoverAccept", HTTPMethod: "POST", RESTPath: "by-guid/{workorderGuid}/handovers/{handoverGuid}/accept",
			RejectExtraArgs: true, DisableResponseExport: true,
			Args: []ArgDef{workorder, {Name: "handoverGuid", Description: "Handover GUID from the list", Required: true, Type: "non-empty-uuid"}},
			Flags: []FlagDef{{Name: "confirm", Type: "bool", Required: true, MustBeTrue: true,
				Description: "Confirm that you have read the open steps, the machine state and the locks"}},
		},
	}
}
