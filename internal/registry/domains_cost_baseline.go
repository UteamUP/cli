package registry

// Cost baseline: observed unit prices (from quotes, invoices or emails) linked to parts,
// vendors and industry codes. Observations are archived, never deleted.

func costBaselineObservationFlags() []FlagDef {
	return []FlagDef{
		{Name: "description", BodyName: "description", Description: "What was priced, up to 300 characters", Required: true, Type: "string"},
		{Name: "unit-price", BodyName: "unitPrice", Description: "Price per unit, zero or more", Required: true, Type: "decimal"},
		{Name: "currency", BodyName: "currency", Description: "ISO 4217 currency code, for example EUR or ISK", Required: true, Type: "string"},
		{Name: "unit", BodyName: "unit", Description: "Unit the price is for, for example pcs or m", Required: true, Type: "string"},
		{Name: "observed-at", BodyName: "observedAt", Description: "When the price was seen (ISO 8601); omit for now", Type: "string"},
		{Name: "part-guid", BodyName: "partGuid", Description: "Part GUID the price belongs to", Type: "uuid"},
		{Name: "vendor-guid", BodyName: "vendorGuid", Description: "Vendor GUID that quoted the price", Type: "uuid"},
		{Name: "vendor-name", BodyName: "vendorName", Description: "Vendor name when there is no vendor record, up to 200 characters", Type: "string"},
		{Name: "code-guid", BodyName: "codeGuid", Description: "Industry code GUID the price applies to", Type: "uuid"},
		{Name: "source-document-guid", BodyName: "sourceDocumentGuid", Description: "Document GUID the price was taken from", Type: "uuid"},
	}
}

func costBaselineObservationArg() []ArgDef {
	return []ArgDef{{Name: "observationGuid", Description: "Cost observation GUID", Required: true, Type: "uuid"}}
}

func init() {
	Register(&Domain{
		Name:        "cost-baseline",
		Aliases:     []string{"costbaseline"},
		Description: "Manage the cost baseline: observed unit prices per part, vendor and industry code",
		APIPath:     "/api/costbaseline",
		Actions: []Action{
			{
				Name:              "list",
				Description:       "List cost observations; archived ones are hidden unless you pass --include-archived",
				ToolName:          "UteamupCostbaselineList",
				HTTPMethod:        "GET",
				UseDomainBasePath: true,
				Flags: []FlagDef{
					{Name: "code-guid", QueryName: "codeGuid", Description: "Only prices for this industry code", Type: "uuid"},
					{Name: "include-child-codes", QueryName: "includeChildCodes", Description: "Include prices on codes below --code-guid", Default: true, Type: "bool"},
					{Name: "q", QueryName: "q", Description: "Text match over description, part and vendor", Type: "string"},
					{Name: "include-archived", QueryName: "includeArchived", Description: "Include archived observations", Type: "bool"},
					{Name: "page", Short: "p", QueryName: "page", Description: "Page number, from 1", Default: 1, Type: "int"},
					{Name: "page-size", Short: "s", QueryName: "pageSize", Description: "Observations per page", Default: 50, Type: "int"},
				},
			},
			{
				Name:        "get",
				Description: "Get one cost observation by GUID",
				ToolName:    "UteamupCostbaselineGet",
				HTTPMethod:  "GET",
				RESTPath:    "{observationGuid}",
				Args:        costBaselineObservationArg(),
			},
			{
				Name:              "create",
				Description:       "Record an observed unit price",
				ToolName:          "UteamupCostbaselineCreate",
				HTTPMethod:        "POST",
				UseDomainBasePath: true,
				Flags:             costBaselineObservationFlags(),
			},
			{
				Name:        "update",
				Description: "Replace a cost observation; send every field you want to keep",
				ToolName:    "UteamupCostbaselineUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "{observationGuid}",
				Args:        costBaselineObservationArg(),
				Flags:       costBaselineObservationFlags(),
			},
			{
				Name:        "archive",
				Description: "Archive a cost observation (hidden from the list, restorable)",
				ToolName:    "UteamupCostbaselineArchive",
				HTTPMethod:  "POST",
				RESTPath:    "{observationGuid}/archive",
				Args:        costBaselineObservationArg(),
			},
			{
				Name:        "restore",
				Description: "Restore an archived cost observation",
				ToolName:    "UteamupCostbaselineRestore",
				HTTPMethod:  "POST",
				RESTPath:    "{observationGuid}/restore",
				Args:        costBaselineObservationArg(),
			},
		},
	})
}
