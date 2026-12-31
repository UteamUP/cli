package registry

func knowledgeITLinkActions() []Action {
	const endpoint = "/api/itmanagement/knowledge"
	const path = "articles/{articleGuid}/links"
	article := ArgDef{Name: "article-guid", BodyName: "articleGuid", Type: "non-empty-uuid", Required: true, Description: "Editable published article GUID"}
	scopes := []string{"resource", "group", "service", "named-service", "alert-rule", "account"}
	selection := []ArgDef{
		article,
		{Name: "scope", Type: "string", AllowedValues: scopes, Required: true, Description: "resource, group, service, named-service, alert-rule or account"},
		{Name: "target-guid", BodyName: "targetGuid", Type: "non-empty-uuid", Required: true, Description: "Resource GUID, alert GUID for alert-rule, or billing account GUID for account"},
	}
	flags := []FlagDef{
		{Name: "review-version", BodyName: "reviewVersion", Type: "non-empty-uuid", Required: true, Description: "reviewVersion from it-link-preview or removalVersion from it-links"},
		{Name: "confirm", BodyName: "confirmed", Type: "bool", Required: true, MustBeTrue: true, Description: "Confirm exactly the reviewed selection"},
	}
	return []Action{
		{Name: "it-links", Description: "Preview. List user-managed IT links on one article you can edit",
			ToolName: "UteamupKnowledgeArticleItLinks", HTTPMethod: "GET", RESTBasePath: endpoint, RESTPath: path,
			Args: []ArgDef{article}, RejectExtraArgs: true, DisableResponseExport: true},
		{Name: "it-link-preview", Description: "Preview an IT article link. Review the exact selection and whether it covers future resources",
			ToolName: "UteamupKnowledgeArticleItLinkPreview", HTTPMethod: "GET", RESTBasePath: endpoint,
			RESTPath: path + "/preview/{scope}/{targetGuid}", Args: selection, RejectExtraArgs: true, DisableResponseExport: true},
		{Name: "it-link", Description: "Preview. Attach an article to the exact scope returned by it-link-preview",
			ToolName: "UteamupKnowledgeArticleItLink", HTTPMethod: "POST", RESTBasePath: endpoint, RESTPath: path + "/{scope}/{targetGuid}",
			Args: selection, Flags: flags, JSONBody: true, SensitiveBodyFields: []string{"reviewVersion"}, RejectExtraArgs: true, DisableResponseExport: true},
		{Name: "it-unlink", Description: "Preview. Remove the exact IT link selected from it-links. The article and target remain intact",
			ToolName: "UteamupKnowledgeArticleItUnlink", HTTPMethod: "POST", RESTBasePath: endpoint, RESTPath: path + "/remove/{linkGuid}",
			Args:  []ArgDef{article, {Name: "link-guid", BodyName: "linkGuid", Type: "non-empty-uuid", Required: true, Description: "Selected link GUID from it-links"}},
			Flags: flags, JSONBody: true, SensitiveBodyFields: []string{"reviewVersion"}, RejectExtraArgs: true, DisableResponseExport: true},
	}
}
