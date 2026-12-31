package registry

// machineChangeNotice belongs on every action here: none of these answers is a legal opinion.
const machineChangeNotice = ". Preview. Read only. A qualified expert decides whether a machine is legal or safe"

func init() {
	assetFilter := FlagDef{Name: "asset-guid", QueryName: "assetGuid", BodyName: "assetGuid", Type: "non-empty-uuid", Description: "Only this machine"}

	Register(&Domain{
		Name: "asset-change", Aliases: []string{"asset-changes"}, APIPath: "/api/asset-changes",
		Description: "Preview. Read signs of machine changes and the change register",
		Actions: []Action{
			{
				Name: "check", Description: "Show signs that a work order changed a machine" + machineChangeNotice,
				ToolName: "UteamupAssetChangeCheck", HTTPMethod: "GET", RESTPath: "check/{workorderGuid}", RejectExtraArgs: true,
				Args: []ArgDef{{Name: "workorderGuid", Type: "non-empty-uuid", Required: true, Description: "Work order public GUID"}},
			},
			{
				Name: "list", Description: "List machine changes, why they were made and who approved them" + machineChangeNotice,
				ToolName: "UteamupAssetChangeList", HTTPMethod: "GET", UseDomainBasePath: true, RejectExtraArgs: true,
				Flags: append([]FlagDef{
					assetFilter,
					{Name: "status", QueryName: "status", Type: "string", Description: "Question, Same, AwaitingApproval, Approved, Rejected or Restored",
						AllowedValues: []string{"Question", "Same", "AwaitingApproval", "Approved", "Rejected", "Restored"}},
					{Name: "restore-overdue", QueryName: "restoreOverdue", BodyName: "restoreOverdue", Type: "bool", Description: "Only temporary changes past their date"},
				}, skipTakeFlags(25)...),
			},
		},
	})

	Register(&Domain{
		Name: "inspection", Aliases: []string{"inspections"}, APIPath: "/api/official-inspections",
		Description: "Preview. Read official inspections and inspector remarks",
		Actions: []Action{
			{
				Name: "upcoming", Description: "List official inspections that are due, overdue first, and what is not ready" + machineChangeNotice,
				ToolName: "UteamupOfficialInspectionUpcoming", HTTPMethod: "GET", RESTPath: "upcoming", RejectExtraArgs: true,
				Flags: append([]FlagDef{
					{Name: "days", QueryName: "days", Type: "int", Default: 60, Description: "Days ahead, 1 to 730"},
				}, skipTakeFlags(50)...),
			},
			{
				Name: "list", Description: "List inspection reports with remarks, deadlines, answers and proof" + machineChangeNotice,
				ToolName: "UteamupOfficialInspectionList", HTTPMethod: "GET", UseDomainBasePath: true, RejectExtraArgs: true,
				Flags: append([]FlagDef{
					assetFilter,
					{Name: "open-remarks", QueryName: "openRemarks", BodyName: "openRemarks", Type: "bool", Description: "Only reports with an unanswered remark"},
				}, skipTakeFlags(25)...),
			},
		},
	})
}

func skipTakeFlags(take int) []FlagDef {
	return []FlagDef{
		{Name: "skip", QueryName: "skip", Type: "int", Default: 0, Description: "Rows to skip"},
		{Name: "take", QueryName: "take", Type: "int", Default: take, Description: "Rows to return, 1 to 100"},
	}
}

// assetSettings must come before assetSettingsDiff, which nests under it.
func assetSettings() Action {
	return Action{
		Name: "settings", Description: "Show the newest saved settings of each controller or drive. A record, not a live reading" + machineChangeNotice,
		ToolName: "UteamupAssetSettingsGet", HTTPMethod: "GET", RESTPath: "{assetGuid}/settings", RejectExtraArgs: true,
		Args: []ArgDef{{Name: "assetGuid", Type: "non-empty-uuid", Required: true, Description: "Machine public GUID"}},
	}
}

func assetSettingsDiff() Action {
	return Action{
		Group: "settings", Name: "diff", Description: "Compare two saved versions. Without versions, compares the newest with the one before it" + machineChangeNotice,
		ToolName: "UteamupAssetSettingsDiff", HTTPMethod: "GET", RESTPath: "{assetGuid}/settings/diff", RejectExtraArgs: true,
		Args: []ArgDef{{Name: "assetGuid", Type: "non-empty-uuid", Required: true, Description: "Machine public GUID"}},
		Flags: []FlagDef{
			{Name: "component", QueryName: "component", Type: "string", Required: true, Description: "Controller or drive name as shown by asset settings"},
			{Name: "from-version", QueryName: "from", BodyName: "fromVersion", Type: "int", Description: "Earlier version number"},
			{Name: "to-version", QueryName: "to", BodyName: "toVersion", Type: "int", Description: "Later version number"},
		},
	}
}
