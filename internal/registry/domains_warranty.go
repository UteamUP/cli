package registry

import "strings"

const warrantyDeadlineHelp = "claimDeadline is the last filing day as YYYY-MM-DD"

// warrantyRecordActions are the record commands on WarrantiesController. It addresses warranties by public
// GUID, binds [FromForm] models and archives instead of deleting.
func warrantyRecordActions() []Action {
	guid := func(purpose string) []ArgDef {
		return []ArgDef{{Name: "warrantyGuid", Description: "Public GUID of the warranty to " + purpose, Required: true, Type: "non-empty-uuid"}}
	}
	return []Action{
		{Name: "list", Description: "List records", ToolName: "UteamupWarrantyList", Flags: paginationFlags()},
		{
			Name:        "get",
			Description: "Get a warranty by public GUID",
			ToolName:    "UteamupWarrantyGet",
			HTTPMethod:  "GET",
			RESTPath:    "by-guid/{warrantyGuid}",
			Args:        guid("read"),
		},
		{
			Name:        "create",
			Description: "Create a warranty; " + warrantyDeadlineHelp,
			ToolName:    "UteamupWarrantyCreate",
			FormBody:    true,
			PrepareArgs: clearableClaimDeadline,
			Flags:       []FlagDef{jsonFlag()},
		},
		{
			Name: "update",
			Description: "Update a warranty by public GUID. Send every field you want to keep: omitted details are cleared. " +
				warrantyDeadlineHelp + "; omit it to keep the recorded day, send null to clear it",
			ToolName:    "UteamupWarrantyUpdate",
			HTTPMethod:  "PUT",
			RESTPath:    "by-guid/{warrantyGuid}",
			FormBody:    true,
			PrepareArgs: clearableClaimDeadline,
			Args:        guid("update"),
			Flags:       []FlagDef{jsonFlag()},
		},
		{
			// withRecordArchive writes the description: delete is an alias of archive.
			Name:            "delete",
			ToolName:        "ArchiveRecord",
			HTTPMethod:      "POST",
			RESTPath:        "by-guid/{warrantyGuid}/archive",
			RejectExtraArgs: true,
			Args:            guid("archive"),
		},
	}
}

// clearableClaimDeadline turns a null claimDeadline into an empty form field. Form bodies leave nulls out, and
// the server keeps the recorded day when the field is missing, so a null would report success and clear nothing.
func clearableClaimDeadline(args map[string]any) (map[string]any, error) {
	for key, value := range args {
		if value == nil && strings.EqualFold(key, "claimDeadline") {
			args[key] = ""
		}
	}
	return args, nil
}
