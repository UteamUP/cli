package registry

func init() {
	Register(&Domain{
		Name:        "billing",
		Aliases:     []string{"commerce", "tenant-billing"},
		Description: "Read tenant billing records or review time omitted from a service billing draft",
		APIPath:     "/api/billing",
		Actions: []Action{
			{
				Name:         "missing",
				Description:  "Preview: check a draft service billing run for unapproved or non-billable time and completed jobs without time. Read only. Check warranty and existing charges before acting.",
				ToolName:     "UteamupServiceBillingMissing",
				HTTPMethod:   "GET",
				RESTBasePath: "/api/service-billing-runs",
				RESTPath:     "{runGuid}/missing",
				Args: []ArgDef{
					{Name: "runGuid", Description: "Draft run GUID from service-billing list", Required: true, Type: "non-empty-uuid"},
				},
				RejectExtraArgs: true,
			},
			{
				Name:         "missing-notes",
				Description:  "Preview, paid: AI reads the work order comments behind a draft run and keeps sentences about work that may be missing. Run without --accepted-credits to see the price. Then read the sentences with 'billing missing'. Never adds a line or sets an amount.",
				ToolName:     "UteamupServiceBillingMissingNotes",
				HTTPMethod:   "POST",
				RESTBasePath: "/api/service-billing-runs",
				RESTPath:     "{runGuid}/missing/notes",
				Args: []ArgDef{
					{Name: "runGuid", Description: "Draft run GUID from service-billing list", Required: true, Type: "non-empty-uuid"},
				},
				Flags: []FlagDef{
					{Name: "accepted-credits", BodyName: "acceptedCredits", Description: "The exact price you accept. Leave out to see the price without reading anything", Type: "int"},
				},
				RejectExtraArgs: true,
			},
			{
				Name:        "context",
				Description: "Get billing availability, currency, payment methods, and allowed actions",
				ToolName:    "UteamupBillingContextGet",
				HTTPMethod:  "GET",
				RESTPath:    "context",
			},
			{
				Name:        "profile",
				Description: "Get the default legal billing profile with a masked tax identifier",
				ToolName:    "UteamupBillingProfileGet",
				HTTPMethod:  "GET",
				RESTPath:    "profile",
			},
			{
				Name:        "catalog",
				Description: "List eligible and explicitly blocked billing catalog items",
				ToolName:    "UteamupBillingCatalogList",
				HTTPMethod:  "GET",
				RESTPath:    "catalog",
			},
			{
				Name:        "order",
				Description: "Get one durable billing order by public GUID",
				ToolName:    "UteamupBillingOrderGet",
				HTTPMethod:  "GET",
				RESTPath:    "orders/{orderGuid}",
				Args: []ArgDef{
					{Name: "orderGuid", Description: "Billing order public GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "agreements",
				Description: "List recurring billing agreements and scheduled lifecycle state",
				ToolName:    "UteamupBillingAgreementsList",
				HTTPMethod:  "GET",
				RESTPath:    "agreements",
			},
			{
				Name:        "invoices",
				Description: "List immutable legal invoices and credit notes",
				ToolName:    "UteamupBillingInvoicesList",
				HTTPMethod:  "GET",
				RESTPath:    "invoices",
			},
			{
				Name:        "invoice",
				Description: "Get one immutable invoice or credit note by public GUID",
				ToolName:    "UteamupBillingInvoiceGet",
				HTTPMethod:  "GET",
				RESTPath:    "invoices/{invoiceGuid}",
				Args: []ArgDef{
					{Name: "invoiceGuid", Description: "Invoice or credit-note public GUID", Required: true, Type: "uuid"},
				},
			},
		},
	})
}
