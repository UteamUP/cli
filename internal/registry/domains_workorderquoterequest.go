package registry

// The workorder-quote-request domain mirrors the GUID-keyed RFQ MCP tools
// (UTE-4318) and the GUID routes on WorkorderQuoteRequestController
// (api/workorder-quote-requests/*).
//
// Create and send use the shared MCP inputs for both sources. The send tool
// previews the email until the caller explicitly confirms delivery.
func init() {
	Register(&Domain{
		Name:        "workorder-quote-request",
		Aliases:     []string{"rfq", "quote-request", "workorder-quote-requests"},
		Description: "Supplier quote requests and customer offers for work orders and projects",
		APIPath:     "/api/workorder-quote-requests",
		Actions: []Action{
			{
				Name:        "list",
				Description: "List work order quotes, offers and replies with saved document GUIDs, " +
					"priced offer lines and quoted versus estimated versus actual variance",
				ToolName:    "UteamupWorkorderQuoteRequestList",
				RESTPath:    "workorder/by-guid/{workorderGuid}",
				Args:        []ArgDef{{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "get",
				Description: "Get a work order quote with recipient statuses, replies, " +
					"priced offer lines and quoted versus estimated versus actual variance. " +
					"To fetch a saved file use document-upload download-link with its " +
					"documentGuid and Document.View",
				ToolName:    "UteamupWorkorderQuoteRequestGet",
				RESTPath:    "by-guid/{quoteRequestGuid}",
				Args:        []ArgDef{{Name: "quoteRequestGuid", Description: "Quote request GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "project-list",
				Description: "List project quotes and replies with saved document GUIDs, " +
					"priced offer lines and quoted versus estimated versus actual variance, " +
					"including permitted linked work orders",
				ToolName:    "UteamupWorkorderQuoteRequestList",
				RESTPath:    "project/{projectGuid}",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "project-get",
				Description: "Get a project quote and replies, including priced offer lines " +
					"and quoted versus estimated versus actual variance. To fetch a saved file " +
					"use document-upload download-link with its documentGuid and Document.View",
				ToolName:    "UteamupWorkorderQuoteRequestGet",
				RESTPath:    "project/{projectGuid}/{quoteRequestGuid}",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "uuid"},
					{Name: "quoteRequestGuid", Description: "Quote GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "orders",
				Description: "List work order purchases in time order with their quote and supplier GUIDs",
				ToolName:    "UteamupWorkorderQuoteRequestOrders",
				RESTPath:    "workorder/by-guid/{workorderGuid}/purchase-orders",
				Args:        []ArgDef{{Name: "workorderGuid", Description: "Work order GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "project-orders",
				Description: "List project purchases and permitted linked work order purchases",
				ToolName:    "UteamupWorkorderQuoteRequestOrders",
				RESTPath:    "project/{projectGuid}/purchase-orders",
				Args:        []ArgDef{{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "mail-routes",
				Description: "Check company mail routing, automatic reply capture and attachment saving before sending a quote",
				ToolName:    "UteamupWorkorderQuoteRequestMailRoutes",
				MCPOnly:     true,
			},
			{
				Name:        "create",
				Description: "Save a supplier request or customer offer as a draft",
				ToolName:    "UteamupWorkorderQuoteRequestCreate",
				MCPOnly:     true,
				Flags: []FlagDef{
					{Name: "workorder-guid", BodyName: "workorderGuid", Description: "Work order GUID, or provide --project-guid", Type: "non-empty-uuid"},
					{Name: "project-guid", BodyName: "projectGuid", Description: "Project GUID, or provide --workorder-guid", Type: "non-empty-uuid"},
					{Name: "subject", Description: "Email subject line", Type: "string", Required: true},
					{Name: "body", Description: "Email body text", Type: "string", Required: true},
					{Name: "vendor-guids", BodyName: "vendorGuids", Description: "Vendor GUIDs to include as suppliers (comma-separated or repeated)", Type: "stringSlice"},
					{Name: "supplier-emails", BodyName: "supplierEmails", Description: "Supplier email addresses (comma-separated or repeated)", Type: "stringSlice"},
					{Name: "specifications", Description: "Technical specifications", Type: "string"},
					{Name: "document-guids", BodyName: "documentGuids", Description: "GUIDs of documents attached to the source record", Type: "stringSlice"},
					{Name: "attachment-urls", BodyName: "attachmentUrls", Description: "Attachment URLs", Type: "stringSlice"},
					{Name: "sender-mode", BodyName: "senderMode", Description: "Platform reply mode. Company mail uses the connected mailbox or automatic reply capture", Type: "string"},
					{Name: "sender-email", BodyName: "senderEmail", Description: "Platform reply email for UserEmail mode", Type: "string"},
					{Name: "customer-offer-file", BodyName: "customerOffer",
						Description: "JSON file with email, currency and either a typed total " +
							"or priced lines for a customer offer",
						Type: "string", JSONFile: true},
				},
			},
			{
				Name:        "send",
				Description: "Preview a draft. Use --confirmed --reviewed-revision with Quote.Send and, for company mail, TenantMail.Send",
				ToolName:    "UteamupWorkorderQuoteRequestSend",
				MCPOnly:     true,
				Args:        []ArgDef{{Name: "quoteRequestGuid", Description: "Quote request GUID", Required: true, Type: "uuid"}},
				Flags: []FlagDef{
					{Name: "confirmed", Description: "Send the email (default false returns a preview only)", Type: "bool", Default: false},
					{Name: "reviewed-revision", BodyName: "reviewedRevision", Description: "Revision GUID from the approved preview, required for delivery", Type: "non-empty-uuid"},
					{Name: "project-guid", BodyName: "projectGuid", Description: "Project GUID for a quote created on a project", Type: "non-empty-uuid"},
				},
			},
			{
				Name:        "project-accept",
				Description: "Accept a supplier quote on a project and create a purchase order",
				ToolName:    "UteamupWorkorderQuoteRequestAccept",
				HTTPMethod:  "POST",
				RESTPath:    "project/{projectGuid}/{quoteRequestGuid}/suppliers/by-guid/{supplierGuid}/accept",
				Args: []ArgDef{
					{Name: "projectGuid", Description: "Project GUID", Required: true, Type: "uuid"},
					{Name: "quoteRequestGuid", Description: "Quote GUID", Required: true, Type: "uuid"},
					{Name: "supplierGuid", Description: "Supplier recipient GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "accepted-amount", BodyName: "acceptedAmount", Description: "Accepted quote amount", Type: "decimal"},
					{Name: "currency", Description: "Currency code, e.g. ISK, EUR, USD", Type: "string"},
					{Name: "notes", Description: "Acceptance notes", Type: "string"},
				},
			},
			{
				Name:        "record-customer-reply",
				Description: "Record a received reply to a sent customer offer without changing the price",
				ToolName:    "UteamupWorkorderQuoteRequestRecordCustomerReply",
				MCPOnly:     true,
				Args:        []ArgDef{{Name: "quoteRequestGuid", Description: "Offer GUID", Required: true, Type: "uuid"}},
				Flags: []FlagDef{
					{Name: "reply-file", BodyName: "model", Description: "JSON file with bodyText and optional subject", Type: "string", JSONFile: true, Required: true},
					{Name: "project-guid", BodyName: "projectGuid", Description: "Project GUID for a project offer", Type: "non-empty-uuid"},
				},
			},
			{
				Name:        "record-reply",
				Description: "Record a reply already received from a supplier",
				ToolName:    "UteamupWorkorderQuoteRequestRecordReply",
				MCPOnly:     true,
				Args: []ArgDef{
					{Name: "quoteRequestGuid", Description: "Quote GUID", Required: true, Type: "uuid"},
					{Name: "supplierGuid", Description: "Supplier recipient GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "reply-file", BodyName: "model", Description: "JSON file with bodyText and optional quotedAmount and currency", Type: "string", JSONFile: true, Required: true},
					{Name: "project-guid", BodyName: "projectGuid", Description: "Project GUID for a quote created on a project", Type: "non-empty-uuid"},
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
