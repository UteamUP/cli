package registry

// This check is independent of open-order duplicate detection and never applies a classification.
func workorderRepeatCheck() Action {
	return Action{
		Name: "repeat-check", Description: "Preview. Check one machine and failure code for up to four visible repairs from the last three months. A match needs human review",
		ToolName: "UteamupWorkorderRepeatCheck", HTTPMethod: "GET", RESTPath: "repeat-check",
		RejectExtraArgs: true, DisableResponseExport: true,
		Flags: []FlagDef{
			{Name: "asset-guid", BodyName: "assetGuid", QueryName: "assetGuid", Type: "non-empty-uuid", Required: true, Description: "Public asset GUID"},
			{Name: "failure-code-guid", BodyName: "failureCodeGuid", QueryName: "failureCodeGuid", Type: "non-empty-uuid", Required: true, Description: "Active failure code GUID"},
			{Name: "part-guid", BodyName: "partGuid", QueryName: "partGuid", Type: "non-empty-uuid", Description: "Only consider orders listing this part GUID"},
			{Name: "exclude-workorder-guid", BodyName: "excludeWorkorderGuid", QueryName: "excludeWorkorderGuid", Type: "non-empty-uuid", Description: "Current order GUID to exclude when closing"},
		},
	}
}
