package registry

// Document-import CLI surface — mirrors the MCP tools in
// UteamUP_API/MCP/Tools/DocumentImportTools.cs and the SharePoint folder import in
// DocumentIntakeTools.cs, plus the email intake inbox and take-in. Multipart upload
// (including .eml upload) and batch commit remain outside the CLI.

func init() {
	Register(&Domain{
		Name:        "document-import",
		Aliases:     []string{"docimp", "import"},
		Description: "Inspect bulk image/document import batches produced by the web/mobile uploader",
		APIPath:     "/api/documentimport",
		Actions: []Action{
			{
				Name:        "get",
				Description: "Get a document-import batch with its items + AI suggestions",
				ToolName:    "UteamupDocumentImportGetBatch",
				HTTPMethod:  "GET",
				RESTPath:    "batch/{batchGuid}",
				Args: []ArgDef{
					{Name: "batchGuid", Description: "Tenant-scoped import batch GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "sharepoint-preview",
				Description: "List a folder of the company's SharePoint library with title, kind, category, revision, author, location and code suggestions parsed from each file name",
				ToolName:    "UteamupDocumentimportSharepointPreview",
				HTTPMethod:  "GET",
				RESTPath:    "sharepoint/preview",
				Flags: []FlagDef{
					{Name: "folder", Description: "Library-relative folder path, for example Projects/Krokur (omit for the library root)", Type: "string"},
				},
			},
			{
				Name:        "sharepoint-commit",
				Description: "Import chosen files of a SharePoint folder as linked documents (files are not copied); already imported files are skipped",
				ToolName:    "UteamupDocumentimportSharepointCommit",
				HTTPMethod:  "POST",
				RESTPath:    "sharepoint/commit",
				Flags: []FlagDef{
					{Name: "folder", BodyName: "folderPath", Description: "The folder the items come from, as used for the preview", Type: "string"},
					{Name: "items-file", BodyName: "items", Description: "JSON file with up to 200 items: [{\"itemId\": \"...\", \"title\": \"...\", \"kind\": \"drawing\", \"categoryGuid\": null, \"revision\": \"2.0\", \"author\": null, \"locationGuid\": null, \"codeGuids\": []}]", Required: true, Type: "string", JSONFile: true},
				},
			},
			{
				Name:        "email-inbox",
				Description: "List uploaded .eml emails with sender, attachments and the industry codes detected in subject and body",
				ToolName:    "UteamupDocumentimportEmailInbox",
				HTTPMethod:  "GET",
				RESTPath:    "email/inbox",
				Flags: []FlagDef{
					{Name: "status", QueryName: "status", Description: "pending (not yet taken in, default) or all", Default: "pending", Type: "string", AllowedValues: []string{"pending", "all"}},
				},
			},
			{
				Name:        "email-by-code",
				Description: "List the emails taken in onto an industry code and every code below it, newest first (at most 50)",
				ToolName:    "UteamupDocumentimportEmailListByCode",
				HTTPMethod:  "GET",
				RESTPath:    "email/by-code/{codeGuid}",
				Args:        []ArgDef{{Name: "codeGuid", Description: "Industry code GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "email-take-in",
				Description: "Attach an uploaded email and all of its attachments to industry codes and mark it taken in",
				ToolName:    "UteamupDocumentimportEmailTakeIn",
				HTTPMethod:  "POST",
				RESTPath:    "email/{documentGuid}/take-in",
				Args:        []ArgDef{{Name: "documentGuid", Description: "Email intake document GUID", Required: true, Type: "uuid"}},
				Flags: []FlagDef{
					{Name: "codes", BodyName: "codeGuids", Description: "Industry code GUIDs — repeatable or comma-separated", Required: true, Type: "stringSlice"},
				},
			},
		},
	})
}
