package registry

// The signed-in person's own profile. Connection profiles are managed with "ut config".
func init() {
	Register(&Domain{
		Name:        "profile",
		Aliases:     []string{"my-profile"},
		Description: "Change your own user profile (connection profiles are under config)",
		APIPath:     "/api/profile",
		Actions: []Action{
			{
				Name:            "language",
				Description:     "Set your own language for the app, emails and AI answers, for example is or en",
				ToolName:        "UteamupProfileLanguageSet",
				HTTPMethod:      "PUT",
				RESTPath:        "language",
				RejectExtraArgs: true,
				Args: []ArgDef{{
					Name: "language", Description: "Language code", Required: true, Type: "string",
					AllowedValues: []string{"en", "is", "pl", "de", "es", "fr", "da", "sv", "fo", "nb", "pt", "hi", "zh"},
				}},
			},
		},
	})
}
