package registry

// The workorder-quote-request domain mirrors the GUID-keyed RFQ MCP tools
// (UTE-4318) and the GUID routes on WorkorderQuoteRequestController
// (api/workorder-quote-requests/*).
//
// create and send go through MCP: the REST create body is keyed by integer
// work order id, and the REST send route sends immediately, whereas the MCP
// send tool previews first and only emails suppliers when confirmed=true.
func init() {
	Register(&Domain{
		Name:        "workorder-quote-request",
		Aliases:     []string{"rfq", "quote-request", "workorder-quote-requests"},
		Description: "Requests for quote (RFQ) sent to suppliers for a work order",
		APIPath:     "/api/workorder-quote-requests",
		Actions: []Action{
			{
				Name:        "list",
				Description: "List the RFQs of a work order, with supplier statuses and received replies",
				ToolName:    "UteamupWorkorderQuoteRequestList",
				RESTPath:    "workorder/by-guid/{workorderGuid}",
				Args:        []ArgDef{{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "get",
				Description: "Get an RFQ by GUID, with supplier statuses and received replies/quotes",
				ToolName:    "UteamupWorkorderQuoteRequestGet",
				RESTPath:    "by-guid/{quoteRequestGuid}",
				Args:        []ArgDef{{Name: "quoteRequestGuid", Description: "Quote request GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "create",
				Description: "Create a draft RFQ linked to a work order (never sends; use send)",
				ToolName:    "UteamupWorkorderQuoteRequestCreate",
				MCPOnly:     true,
				Flags: []FlagDef{
					{Name: "workorder-guid", BodyName: "workorderGuid", Description: "Work order GUID", Type: "non-empty-uuid", Required: true},
					{Name: "subject", Description: "Email subject line", Type: "string", Required: true},
					{Name: "body", Description: "Email body text", Type: "string", Required: true},
					{Name: "vendor-guids", BodyName: "vendorGuids", Description: "Vendor GUIDs to include as suppliers (comma-separated or repeated)", Type: "stringSlice"},
					{Name: "supplier-emails", BodyName: "supplierEmails", Description: "Supplier email addresses (comma-separated or repeated)", Type: "stringSlice"},
					{Name: "specifications", Description: "Technical specifications", Type: "string"},
					{Name: "document-guids", BodyName: "documentGuids", Description: "GUIDs of work order documents/photos to attach", Type: "stringSlice"},
					{Name: "attachment-urls", BodyName: "attachmentUrls", Description: "Attachment URLs", Type: "stringSlice"},
					{Name: "sender-mode", BodyName: "senderMode", Description: "Uteamup (default, replies route back to the work order) or UserEmail", Type: "string"},
					{Name: "sender-email", BodyName: "senderEmail", Description: "Sender email when sender-mode is UserEmail", Type: "string"},
				},
			},
			{
				Name:        "send",
				Description: "Preview a draft RFQ; add --confirmed to email it to its suppliers",
				ToolName:    "UteamupWorkorderQuoteRequestSend",
				MCPOnly:     true,
				Args:        []ArgDef{{Name: "quoteRequestGuid", Description: "Quote request GUID", Required: true, Type: "uuid"}},
				Flags: []FlagDef{
					{Name: "confirmed", Description: "Send the email (default false returns a preview only)", Type: "bool", Default: false},
				},
			},
			{
				Name:        "accept",
				Description: "Accept a supplier's quote on an RFQ",
				ToolName:    "UteamupWorkorderQuoteRequestAccept",
				HTTPMethod:  "POST",
				RESTPath:    "by-guid/{quoteRequestGuid}/suppliers/by-guid/{supplierGuid}/accept",
				Args: []ArgDef{
					{Name: "quoteRequestGuid", Description: "Quote request GUID", Required: true, Type: "uuid"},
					{Name: "supplierGuid", Description: "Supplier GUID (from get)", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "accepted-amount", BodyName: "acceptedAmount", Description: "Accepted quote amount", Type: "decimal"},
					{Name: "currency", Description: "Currency code, e.g. ISK, EUR, USD", Type: "string"},
					{Name: "notes", Description: "Acceptance notes", Type: "string"},
				},
			},
		},
	})
}
