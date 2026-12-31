package registry

func init() {
	// `invoice check <file>` is hand-built in cmd/invoice_check.go because it asks for the
	// price and waits for the reading. Accepting or disputing has no command: only a
	// signed-in person does that in the app.
	Register(&Domain{
		Name:    "invoice",
		Aliases: []string{"invoices", "contractor-invoice", "contractor-invoices"},
		Description: "Check contractor invoices against the arrival record and the agreed amount. Nothing is paid here. " +
			"For invoices on purchase orders use supplier-invoice",
		APIPath: "/api/contractor-invoices",
		Actions: []Action{
			{
				Name:            "list",
				Description:     "List contractor invoices, newest first. Needs StockPurchaseOrder.View and WorkOrder.View",
				ToolName:        "UteamupStockListContractorInvoices",
				RejectExtraArgs: true,
				Flags: []FlagDef{
					{Name: "page", Short: "p", QueryName: "page", Description: "One-based page number", Default: 1, Type: "int"},
					{Name: "page-size", Short: "s", QueryName: "pageSize", Description: "Results per page, maximum 200", Default: 50, Type: "int"},
					{Name: "status", QueryName: "status", Description: "Only invoices with this status", Type: "string", AllowedValues: []string{"PendingReview", "Accepted", "Disputed"}},
					{Name: "workorder", QueryName: "workorderGuid", Description: "Only invoices for this work order GUID", Type: "non-empty-uuid"},
					{Name: "vendor", QueryName: "vendorGuid", Description: "Only invoices from this contractor (vendor) GUID", Type: "non-empty-uuid"},
				},
			},
			{
				Name:            "get",
				Description:     "Show one contractor invoice, how it compares with the record, and earlier decisions. Needs StockPurchaseOrder.View and WorkOrder.View",
				ToolName:        "UteamupStockGetContractorInvoice",
				RESTPath:        "{invoiceGuid}",
				RejectExtraArgs: true,
				Args:            []ArgDef{{Name: "invoiceGuid", Description: "Contractor invoice GUID", Required: true, Type: "non-empty-uuid"}},
			},
		},
	})
}
