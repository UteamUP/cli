package registry

func init() {
	Register(&Domain{
		Name:        "codingglossary",
		Aliases:     []string{"glossary"},
		Description: "Industry coding glossary: abbreviations and plant terms shown beside the code tree",
		APIPath:     "/api/codingglossary",
		Actions: []Action{
			{
				Name:        "list",
				Description: "List glossary terms in alphabetical order",
				ToolName:    "UteamupCodingglossaryList",
				Flags: []FlagDef{
					{Name: "query", Short: "q", Description: "Only terms whose term or definition contains this text (max 100 characters)", Type: "string"},
				},
			},
			{
				Name:        "create",
				Description: "Add a term to the glossary; a term that already exists is refused",
				ToolName:    "UteamupCodingglossaryCreate",
				Flags: []FlagDef{
					{Name: "term", Description: "The abbreviation or term, 1-100 characters", Type: "string", Required: true},
					{Name: "definition", Description: "What the term means, 1-1,000 characters", Type: "string", Required: true},
				},
			},
			{
				Name:        "update",
				Description: "Change a glossary term and its definition (both are replaced)",
				ToolName:    "UteamupCodingglossaryUpdate",
				Args: []ArgDef{
					{Name: "externalGuid", Description: "Glossary term GUID", Required: true, Type: "non-empty-uuid"},
				},
				Flags: []FlagDef{
					{Name: "term", Description: "The abbreviation or term, 1-100 characters", Type: "string", Required: true},
					{Name: "definition", Description: "What the term means, 1-1,000 characters", Type: "string", Required: true},
				},
			},
			{
				Name:        "remove",
				Description: "Remove a line from the glossary; codes are not changed",
				ToolName:    "UteamupCodingglossaryRemove",
				HTTPMethod:  "DELETE",
				RESTPath:    "{externalGuid}",
				Args: []ArgDef{
					{Name: "externalGuid", Description: "Glossary term GUID", Required: true, Type: "non-empty-uuid"},
				},
			},
		},
	})
}
