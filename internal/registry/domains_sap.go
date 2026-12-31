package registry

func init() {
	kinds := []string{"asset", "location", "workorder", "stockItem"}
	kindFlag := FlagDef{Name: "kind", QueryName: "kind", Type: "string", AllowedValues: kinds,
		Description: "Record kind: asset, location, workorder or stockItem"}
	requiredKind := kindFlag
	requiredKind.Required = true

	// Read only. Linking, creating, ignoring, unlinking and syncing stay in the web app. Do not add them here.
	Register(&Domain{
		Name:        "sap",
		Description: "Read the SAP connection, saved links and staged SAP records; changes stay in the web app",
		APIPath:     "/api/sap",
		Actions: []Action{
			{Name: "status", Description: "Show the connection, the last sync run and record counts by kind and state", ToolName: "uteamup_sap_status_get",
				RESTPath: "status", HTTPMethod: "GET", RejectExtraArgs: true},
			{Group: "link", Name: "show", Description: "Show the saved SAP link for one UteamUP record", ToolName: "uteamup_sap_link_show",
				RESTPath: "links/{kind}/{recordGuid}", HTTPMethod: "GET", RejectExtraArgs: true, EmptyResultAsNull: true,
				Args: []ArgDef{
					{Name: "kind", Description: kindFlag.Description, Required: true, Type: "string", AllowedValues: kinds},
					{Name: "recordGuid", Description: "UteamUP record GUID", Required: true, Type: "non-empty-uuid"},
				}},
			{Group: "link", Name: "find", Description: "Find the link for an exact SAP number", ToolName: "uteamup_sap_link_find",
				RESTPath: "links", HTTPMethod: "GET", RejectExtraArgs: true, EmptyResultAsNull: true,
				Flags: []FlagDef{requiredKind,
					{Name: "number", QueryName: "sapNumber", Description: "Exact SAP number, with or without leading zeros", Type: "string", Required: true}}},
			{Name: "records", Description: "List staged SAP records, 50 per page, limited to the kinds you may view", ToolName: "uteamup_sap_records_list",
				RESTPath: "records", HTTPMethod: "GET", RejectExtraArgs: true,
				Flags: []FlagDef{kindFlag,
					{Name: "state", QueryName: "state", Type: "string",
						Description:   "Record state: proposed, unmatched, ambiguous, linked, conflict, ignored or missingInSap",
						AllowedValues: []string{"proposed", "unmatched", "ambiguous", "linked", "conflict", "ignored", "missingInSap"}},
					{Name: "page", QueryName: "page", Description: "Page number", Type: "int"}}},
		},
	})
}
