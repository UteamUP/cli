package registry

func partMergePreview() Action {
	return Action{
		Name: "merge-preview", Description: "Preview. Compare two catalog cards and review blockers. Only a signed-in reviewer receives a 15-minute receipt. Never moves stock",
		ToolName: "UteamupPartMergePreview", HTTPMethod: "POST", RESTPath: "merge/preview",
		JSONBody: true, RejectExtraArgs: true, DisableResponseExport: true, SensitiveBodyFields: []string{"keepGuid", "duplicateGuid"},
		Flags: []FlagDef{
			{Name: "keep-guid", BodyName: "keepGuid", Type: "non-empty-uuid", Required: true, Description: "Public GUID of the card to keep"},
			{Name: "duplicate-guid", BodyName: "duplicateGuid", Type: "non-empty-uuid", Required: true, Description: "Public GUID of the possible duplicate"},
		},
	}
}

func partMergeConfirmation(verb, tool, summary string) Action {
	return Action{
		Name: "merge-" + verb, Description: "Preview. " + summary + ". A signed-in person must confirm the receipt",
		ToolName: tool, HTTPMethod: "POST", RESTPath: "merge/" + verb, JSONBody: true, RejectExtraArgs: true, DisableResponseExport: true,
		SensitiveBodyFields: []string{"receiptGuid"},
		Flags: []FlagDef{
			{Name: "receipt-guid", BodyName: "receiptGuid", Type: "non-empty-uuid", Required: true, Description: "Receipt GUID from the preceding step. Reuse this value to retry"},
			{Name: "confirm", BodyName: "confirmed", Type: "bool", Required: true, MustBeTrue: true, Description: "Confirm the reviewed operation"},
		},
	}
}
