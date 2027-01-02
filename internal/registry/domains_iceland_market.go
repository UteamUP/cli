package registry

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/uteamup/cli/internal/output"
)

// The IcelandMarket Preview is off by default and the API decides who may use it.
const icelandMarketHint = "This Preview is off unless it was enabled for your company and your user, and it also needs the right permissions. The record may also belong to another company"

func init() {
	// Outages are entered with the existing asset-state commands; this only reviews them.
	Register(&Domain{
		Name:        "outage",
		Description: "Preview: review recorded outages for a monthly utility report; nothing is submitted",
		APIPath:     "/api/outage",
		Actions: []Action{{
			Name: "report",
			Description: "Preview: candidate outages of one UTC month as a draft, with missing figures marked. " +
				"Cannot be submitted. Record outages with asset-state set-operational",
			ToolName: "uteamup_outage_report", HTTPMethod: "GET", RESTPath: "report",
			Flags: []FlagDef{
				{Name: "year", QueryName: "year", Description: "Year, e.g. 2026", Required: true, Type: "int"},
				{Name: "month", QueryName: "month", Description: "Month, 1 to 12 (UTC)", Required: true, Type: "int"},
				{Name: "after-guid", QueryName: "afterGuid", Description: "Continue after this change GUID (nextAfterGuid of the previous page)", Type: "non-empty-uuid"},
			},
			RejectExtraArgs: true,
			Prepare:         checkOutageMonth,
			Table:           output.PrintOutageReport,
			DeniedHint:      icelandMarketHint,
		}},
	})

	Register(&Domain{
		Name:        "asset-import",
		Description: "Check an asset file exported from MaintainX or Fiix",
		APIPath:     "/api/import/assets",
		Actions: []Action{{
			Name: "check",
			Description: "Dry run of a MaintainX or Fiix asset CSV: what would be created, what exists and which rows have a problem. " +
				"Nothing is saved; import the reviewed file in the app (Asset.Create)",
			ToolName: "AssetCsvImportCheck", HTTPMethod: "POST", RESTPath: "check",
			Flags:           []FlagDef{{Name: "file", BodyName: "file", Description: "Path to the exported CSV file", Required: true, Type: "string", UploadFile: true}},
			RejectExtraArgs: true,
			// The token lets its holder apply the import, and no CLI command uses it.
			OmitResponseFields: []string{"reviewToken"},
			Table:              output.PrintAssetImportCheck,
		}},
	})
}

func checkOutageMonth(cmd *cobra.Command, _ map[string]any) error {
	year, _ := cmd.Flags().GetInt("year")
	month, _ := cmd.Flags().GetInt("month")
	if year < 1 || year > 9998 {
		return fmt.Errorf("invalid --year: must be between 1 and 9998")
	}
	if month < 1 || month > 12 {
		return fmt.Errorf("invalid --month: must be between 1 and 12")
	}
	return nil
}

// sendsField sends an optional field as null when it was not given. Without any field the client
// sends no body at all, which the API refuses.
func sendsField(name string) func(*cobra.Command, map[string]any) error {
	return func(_ *cobra.Command, body map[string]any) error {
		if _, given := body[name]; !given {
			body[name] = nil
		}
		return nil
	}
}

// associationLeakActions cover a leak alert from the caretaker's proposal to what residents may see.
func associationLeakActions() []Action {
	report := []ArgDef{{Name: "reportGuid", Description: "GUID of the leak proposal's fault report", Required: true, Type: "non-empty-uuid"}}
	return []Action{
		{
			Name: "leak-propose", Description: "Preview: turn a leak sensor alert into one proposal for the board; repeating it returns the same proposal (Tenant.Update)",
			ToolName: "uteamup_association_leak_proposal_create", HTTPMethod: "POST", RESTPath: "leak-alerts/{alertGuid}/proposal",
			Args: []ArgDef{{Name: "alertGuid", Description: "GUID of the sensor alert", Required: true, Type: "non-empty-uuid"}},
			Flags: []FlagDef{
				{Name: "title", BodyName: "title", Description: "Title (at most 200 characters)", Type: "string"},
				{Name: "place", BodyName: "place", Description: "Where in the building (at most 200 characters)", Type: "string"},
				{Name: "description", BodyName: "description", Description: "More for the caretaker and the board (at most 2000 characters)", Type: "string"},
			},
			RejectExtraArgs: true, SensitiveBodyFields: []string{"title", "place", "description"}, Prepare: sendsField("title"), DeniedHint: icelandMarketHint,
		},
		{
			Name: "leak-approve", Description: "Preview: approve a leak proposal as a board member who did not make it, and create one work order. " +
				"Only a signed-in person; never an API key or an AI (Tenant.Update, WorkOrder.Create)",
			ToolName: "AssociationLeakApprove", HTTPMethod: "POST", RESTPath: "reports/{reportGuid}/approve-leak-job",
			Args: report,
			Flags: []FlagDef{
				{Name: "board-note", BodyName: "boardNote", Description: "Board note, not shown to residents (at most 1000 characters)", Type: "string"},
				{Name: "workorder-title", BodyName: "workorderTitle", Description: "Work order title (at most 200 characters)", Type: "string"},
				{Name: "primary-assignee-guid", BodyName: "primaryAssigneeGuid", Description: "Public GUID of the chosen caretaker within the association", Required: true, Type: "non-empty-uuid"},
				{Name: "confirm", Description: "Confirm that you are a board member, reviewed the proposal and approve the work yourself", Required: true, Type: "bool", MustBeTrue: true, LocalOnly: true},
			},
			RejectExtraArgs: true, HumanOnly: true, SensitiveBodyFields: []string{"boardNote", "workorderTitle"}, Prepare: sendsField("boardNote"), DeniedHint: icelandMarketHint,
		},
		{
			Name: "leak-progress", Description: "Preview: what residents may see about a leak: awaiting_board_approval, approved_in_progress or completed (Tenant.View)",
			ToolName: "uteamup_association_leak_progress_get", HTTPMethod: "GET", RESTPath: "reports/{reportGuid}/leak-progress",
			Args: report, RejectExtraArgs: true, DeniedHint: icelandMarketHint,
		},
	}
}
