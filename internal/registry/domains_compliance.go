package registry

func init() {
	Register(&Domain{
		Name:        "compliance-code",
		Description: "Manage compliance codes",
		Actions: append(append(crudActions("ComplianceCode"), locationComplianceActions()...), Action{
			Name:         "list-for-entity",
			Description:  "List compliance codes assigned to an inventory entity public GUID",
			ToolName:     "UteamupComplianceCodeListForEntity",
			RESTBasePath: "/api/compliance",
			RESTPath:     "entity/{entityType}/by-guid/{entityGuid}/codes",
			HTTPMethod:   "GET",
			Args: []ArgDef{
				{Name: "entityType", Description: "asset, tool, part, chemical, or location", Required: true, Type: "string", AllowedValues: []string{"asset", "tool", "part", "chemical", "location"}},
				{Name: "entityGuid", Description: "Inventory entity public GUID", Required: true, Type: "uuid"},
			},
		}),
	})
	Register(&Domain{Name: "compliance-standard", Description: "Manage compliance standards", Actions: crudActions("ComplianceStandard")})
	Register(&Domain{Name: "certificate", Aliases: []string{"certificates", "cert"}, Description: "Manage certificates", Actions: append(
		withReferenceArchive(qualificationCatalogueActions("Certificate"), "certificate", "certificates", "Certificate.Delete"), personalCertificateActions()...)})
	Register(&Domain{Name: "failure-code", Description: "Manage failure codes",
		Actions: withRecordArchive(failureCodeActions(), "failure code", "failure codes", "Coding.Update")})
}

// failureCodeActions keeps the standard action names, but every failure code route is addressed by GUID and there is
// no delete route: delete posts to archive, which is what its description says.
func failureCodeActions() []Action {
	guidArg := []ArgDef{{Name: "failureCodeGuid", Description: "Failure code GUID", Required: true, Type: "non-empty-uuid"}}
	return []Action{
		{Name: "list", Description: "List records", ToolName: "UteamupFailureCodeList", Flags: paginationFlags()},
		{Name: "get", Description: "Get a failure code by GUID", ToolName: "UteamupFailureCodeGet",
			RESTPath: "by-guid/{failureCodeGuid}", Args: guidArg, RejectExtraArgs: true},
		{Name: "create", Description: "Create a failure code with --code and --name. Requires Coding.Create", ToolName: "UteamupFailureCodeCreate",
			Flags: []FlagDef{
				{Name: "code", Description: "Failure code, e.g. HVAC-001 (unique in the company)", Type: "string", Required: true},
				{Name: "name", Description: "Name of the failure", Type: "string", Required: true},
				{Name: "description", Description: "Description of the failure", Type: "string"},
				{Name: "common-symptoms", Description: "Common symptoms", Type: "string"},
				{Name: "possible-causes", Description: "Possible causes", Type: "string"},
				{Name: "diagnostic-steps", Description: "Steps to diagnose the failure", Type: "string"},
				{Name: "known-fixes", Description: "Known fixes", Type: "string"},
				{Name: "preventive-measures", Description: "Preventive measures", Type: "string"},
				{Name: "from-json", Description: "JSON file with fields that have no flag, e.g. categoryGuid or documentGuids", Type: "string", RootJSONObjectFile: true},
			}},
		{Name: "update", Description: "Replace the whole failure code: a field the JSON leaves out is cleared, so start from get. get does not show documents, and every document link that documentGuids leaves out is removed. Needs Coding.Update",
			ToolName: "UteamupFailureCodeUpdate", RESTPath: "by-guid/{failureCodeGuid}", Args: guidArg, RejectExtraArgs: true,
			Flags: []FlagDef{{Name: "from-json", Description: "JSON file with the whole failure code, code and name included", Type: "string", Required: true, RootJSONObjectFile: true}}},
		{Name: "delete", ToolName: "UteamupFailureCodeDelete", HTTPMethod: "POST",
			RESTPath: "by-guid/{failureCodeGuid}/archive", Args: guidArg, RejectExtraArgs: true},
	}
}
