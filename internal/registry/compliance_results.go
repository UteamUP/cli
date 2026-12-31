package registry

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// complianceResultActions returns the result actions shared by calibrations and
// inspections. The statutory interval has no command on purpose: only a
// signed-in person records it, in the app or on the web.
func complianceResultActions(noun, guidArg, toolPrefix string) []Action {
	schedule := ArgDef{Name: guidArg, Description: "Public " + noun + " GUID", Required: true, Type: "non-empty-uuid"}
	certificateNumber := FlagDef{Name: "certificate-number", Description: "Certificate number", Type: "string"}
	return []Action{
		{
			Name:            "results",
			Description:     "Show status, next due date and the latest 100 results (awaitingResult: work finished, result not recorded)",
			ToolName:        toolPrefix + "Results",
			HTTPMethod:      "GET",
			RESTPath:        "by-guid/{" + guidArg + "}/results",
			RejectExtraArgs: true,
			Args:            []ArgDef{schedule},
		},
		{
			Name:            "record",
			Description:     "Record a result: Pass moves the due date, Fail and Conditional make it due again at once",
			ToolName:        toolPrefix + "RecordResult",
			HTTPMethod:      "POST",
			RESTPath:        "by-guid/{" + guidArg + "}/results",
			RejectExtraArgs: true,
			Args:            []ArgDef{schedule},
			Flags: []FlagDef{
				{Name: "outcome", Description: "Pass, Fail or Conditional", Type: "string", Required: true, AllowedValues: []string{"Pass", "Fail", "Conditional"}},
				{Name: "performed-at", Description: "When it was done: YYYY-MM-DD or ISO 8601 with a time zone (default now)", Type: "string"},
				{Name: "measured-value", Description: "Measured value with unit", Type: "string"},
				{Name: "notes", Description: "Notes", Type: "string"},
				{Name: "equipment-used", Description: "Reference equipment used", Type: "string"},
				certificateNumber,
				{Name: "certificate-document-guid", Description: "Public GUID of a certificate already uploaded as a document", Type: "non-empty-uuid"},
				{Name: "workorder-guid", Description: "Public GUID of the linked work order (default: the current one)", Type: "non-empty-uuid"},
			},
		},
		{
			Name:            "attach-certificate",
			Description:     "Attach an uploaded certificate document to a recorded result",
			ToolName:        toolPrefix + "AttachCertificate",
			HTTPMethod:      "PUT",
			RESTPath:        "by-guid/{" + guidArg + "}/results/{resultGuid}/certificate",
			RejectExtraArgs: true,
			Args: []ArgDef{
				schedule,
				{Name: "resultGuid", Description: "Public result GUID", Required: true, Type: "non-empty-uuid"},
			},
			Flags: []FlagDef{
				{Name: "certificate-document-guid", Description: "Public GUID of a certificate already uploaded as a document", Type: "non-empty-uuid", Required: true},
				certificateNumber,
			},
		},
	}
}

func isComplianceRecord(action Action) bool {
	return action.ToolName == "UteamupAssetcalibrationRecordResult" ||
		action.ToolName == "UteamupAssetcertificationRecordResult"
}

// validateComplianceResult rejects a date the server could read as another day.
func validateComplianceResult(action Action, args map[string]any) error {
	if !isComplianceRecord(action) {
		return nil
	}
	value, given := args["performedAt"].(string)
	if !given {
		return nil
	}
	value = strings.TrimSpace(value)
	if _, err := time.Parse(time.DateOnly, value); err != nil {
		if _, err := time.Parse(time.RFC3339, value); err != nil {
			return fmt.Errorf("invalid --performed-at: use YYYY-MM-DD or ISO 8601 with a time zone, such as 2026-12-31T14:30:00Z")
		}
	}
	args["performedAt"] = value
	return nil
}

// noteAlreadyRecorded explains a repeated result. It is a success, not an error,
// and goes to stderr so JSON and YAML output stay parseable.
func noteAlreadyRecorded(w io.Writer, action Action, result json.RawMessage) {
	if !isComplianceRecord(action) {
		return
	}
	var recorded struct {
		AlreadyRecorded bool `json:"alreadyRecorded"`
	}
	if json.Unmarshal(result, &recorded) == nil && recorded.AlreadyRecorded {
		fmt.Fprintln(w, "Already recorded: the same outcome is stored for that day. Nothing was added.")
	}
}
