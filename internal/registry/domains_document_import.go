package registry

// Document-import CLI surface — mirrors the MCP tools in
// UteamUP_API/MCP/Tools/DocumentImportTools.cs and the SharePoint folder import in
// DocumentIntakeTools.cs. Multipart upload and batch commit remain outside the CLI.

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
		},
	})
}
