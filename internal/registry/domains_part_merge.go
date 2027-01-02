package registry

func partMergeStockFlag() FlagDef {
	return FlagDef{Name: "include-stock", BodyName: "includeStock", Type: "bool",
		Description: "Also review catalog links on unchanged stock items in different stores. Requires StockItem.Update. Repeat on apply and undo. Balances stay at their stores"}
}

func partMergePreview() Action {
	return Action{
		Name: "merge-preview", Description: "Preview. Compare two catalog cards and review blockers. Only a signed-in reviewer receives a 15-minute receipt. Never moves stock",
		ToolName: "UteamupPartMergePreview", HTTPMethod: "POST", RESTPath: "merge/preview",
		JSONBody: true, RejectExtraArgs: true, DisableResponseExport: true, SensitiveBodyFields: []string{"keepGuid", "duplicateGuid"},
		Flags: []FlagDef{
			partMergeStockFlag(),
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
			partMergeStockFlag(),
			{Name: "receipt-guid", BodyName: "receiptGuid", Type: "non-empty-uuid", Required: true, Description: "Receipt GUID from the preceding step. Reuse this value to retry"},
			{Name: "confirm", BodyName: "confirmed", Type: "bool", Required: true, MustBeTrue: true, Description: "Confirm the reviewed operation"},
		},
	}
}
