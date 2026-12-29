package registry

func init() {
	Register(&Domain{
		Name:        "approval-settings",
		Description: "Whether one person may ask and approve when nobody else in the company can",
		APIPath:     "/api/tenant-approval-settings",
		Actions: []Action{
			{
				Name:              "get",
				Description:       "Show the owner's answer, whether you may change it, and which approvals another person can give",
				ToolName:          "UteamupApprovalSettingsGet",
				HTTPMethod:        "GET",
				UseDomainBasePath: true,
				RejectExtraArgs:   true,
			},
			{
				Name:              "set",
				Description:       "Save the owner's answer; only the company owner may, signed in as themselves and never with an API key",
				ToolName:          "UteamupApprovalSettingsUpdate",
				HTTPMethod:        "PUT",
				UseDomainBasePath: true,
				RejectExtraArgs:   true,
				Flags: []FlagDef{
					{
						Name:          "owner-self-approval",
						BodyName:      "ownerSelfApproval",
						Description:   "allowed, refused, or unset to leave the question open",
						Type:          "string",
						Required:      true,
						AllowedValues: []string{"unset", "allowed", "refused"},
					},
					{
						Name:        "reason",
						BodyName:    "reason",
						Description: "Why, at most 500 characters; leaving it out clears the old reason",
						Type:        "string",
					},
				},
			},
		},
	})
}
