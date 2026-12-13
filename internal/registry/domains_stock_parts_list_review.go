package registry

// Stock parts-list review (api/stock/partslist/review): read a supplier .xlsx parts list for stock
// without an asset, review the proposed part and industry code per row, then apply the accepted rows.
// Reading is free and writes no parts; apply needs an explicit acknowledgement.
func stockPartsListReviewActions() []Action {
	session := []ArgDef{{Name: "sessionGuid", Description: "Parts-list review session GUID", Required: true, Type: "non-empty-uuid"}}
	return []Action{
		{Name: "parts-list-review-create", Description: "Read an .xlsx parts list (--file or a stored --document-guid, exactly one) into a review; writes no parts. Requires StockItem.Create",
			ToolName: "uteamup_stock_parts_list_review_create", HTTPMethod: "POST", RESTPath: "partslist/review", FormBody: true, RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "file", Short: "f", BodyName: "file", Description: "Path to the .xlsx parts list (max 25 MB, 5,000 rows); header row: Item/Pos, Part number, Description, Qty, Manufacturer, KKS/Code", Type: "string", UploadFile: true},
				{Name: "document-guid", BodyName: "documentGuid", Description: "Existing tenant .xlsx document GUID instead of --file (needs Document.View)", Type: "non-empty-uuid"},
				{Name: "code-guid", BodyName: "codeGuid", Description: "Industry code the rows are proposed for (needs Industrial Coding and Coding.Read)", Type: "non-empty-uuid"},
			}},
		{Name: "parts-list-review-get", Description: "Read a parts-list review: rows, proposed part and code, flags and the current revision",
			ToolName: "uteamup_stock_parts_list_review_get", HTTPMethod: "GET", RESTPath: "partslist/review/{sessionGuid}", RejectExtraArgs: true, Args: session},
		{Name: "parts-list-review-apply", Description: "Apply the accepted rows; rows not listed are excluded. New parts need Part.Create, code links Coding.Read",
			ToolName: "uteamup_stock_parts_list_review_apply", HTTPMethod: "POST", RESTPath: "partslist/review/{sessionGuid}/apply", RejectExtraArgs: true, Args: session,
			Flags: []FlagDef{
				{Name: "revision", Description: "Revision read from parts-list-review-get; a stale revision answers 409", Required: true, Type: "int"},
				{Name: "acknowledged", Description: "Confirm you reviewed the rows to apply", Required: true, Type: "bool", MustBeTrue: true},
				{Name: "rows-file", BodyName: "rows", Description: "JSON file with the accepted rows (at most 5,000): [{\"candidateGuid\": \"...\", \"matchedPartGuid\": \"...\" or \"createNewPart\": true, \"codeGuid\": \"...\", \"description\": null, \"partNumber\": null, \"uncertaintyAcknowledged\": false}]", Required: true, Type: "string", JSONFile: true},
			}},
		{Name: "parts-list-review-archive", Description: "Archive the review's staging; applied parts and code links stay",
			ToolName: "uteamup_stock_parts_list_review_archive", HTTPMethod: "POST", RESTPath: "partslist/review/{sessionGuid}/archive", RejectExtraArgs: true, Args: session},
	}
}
