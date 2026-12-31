package registry

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func init() {
	kind := ArgDef{Name: "kind", Description: "Record kind: purchaseOrder, supplierInvoice or stockItem", Required: true, Type: "string",
		AllowedValues: []string{"purchaseOrder", "supplierInvoice", "stockItem"}}
	record := ArgDef{Name: "recordGuid", Description: "UteamUP record GUID", Required: true, Type: "non-empty-uuid"}

	// Requesting and approving a link need a signed-in person in the web app. Do not add them here.
	Register(&Domain{
		Name:        "accounting-link",
		Aliases:     []string{"accounting-links"},
		Description: "Read saved Business Central links and requeue failed ones; approval stays in the web app",
		APIPath:     "/api/accounting-links",
		Actions: []Action{
			{Name: "show", Description: "Show the saved link for one record", ToolName: "uteamup_accounting_link_show",
				RESTPath: "{kind}/{recordGuid}", HTTPMethod: "GET", Args: []ArgDef{kind, record}, RejectExtraArgs: true},
			{Name: "status", Description: "Read the sync status, error code and the revision that retry needs", ToolName: "uteamup_accounting_link_show",
				RESTPath: "{kind}/{recordGuid}", HTTPMethod: "GET", Args: []ArgDef{kind, record}, RejectExtraArgs: true},
			{Name: "find", Description: "Find up to 50 linked records by exact Business Central number", ToolName: "uteamup_accounting_link_find",
				RESTPath: "{kind}", HTTPMethod: "GET", RejectExtraArgs: true,
				Args: []ArgDef{kind, {Name: "externalNumber", QueryName: "externalNumber", Description: "Exact Business Central number", Required: true, Type: "string"}}},
			{Name: "retry", Description: "Requeue a failed link at the approved revision; other states are refused", ToolName: "uteamup_accounting_link_retry",
				RESTPath: "{kind}/{recordGuid}/retry", HTTPMethod: "POST", Args: []ArgDef{kind, record}, RejectExtraArgs: true,
				Flags: []FlagDef{
					{Name: "revision", Description: "Revision GUID from the failed status you just read", Type: "non-empty-uuid", Required: true},
					{Name: "confirm", Description: "Confirm this retry", Type: "bool", Required: true, MustBeTrue: true, LocalOnly: true},
				}},
		},
	})
}

// accountingLinkResult makes the two quiet outcomes explicit: 204 means no link is saved,
// and a retry can answer 200 without queueing when the source record has changed.
func accountingLinkResult(action Action, result json.RawMessage) (json.RawMessage, error) {
	if action.Name != "retry" {
		if len(bytes.TrimSpace(result)) == 0 {
			return json.RawMessage("null"), nil
		}
		return result, nil
	}
	var link struct {
		Status    string `json:"status"`
		ErrorCode string `json:"errorCode"`
	}
	if err := json.Unmarshal(result, &link); err != nil {
		return nil, fmt.Errorf("retry result is unknown, read the status before trying again: %w", err)
	}
	if link.Status != "queued" {
		return nil, fmt.Errorf("retry was not queued: status %q, error code %q; review the record in the web app", link.Status, link.ErrorCode)
	}
	return result, nil
}
