package registry

func init() {
	Register(&Domain{
		Name:        "tenant",
		Aliases:     []string{"tenants"},
		Description: "Manage tenants (organizations)",
		Actions: append(listGetActions("Tenant"), []Action{
			{
				Name: "saml-domain-list", Description: "List exact SAML discovery domains and DNS ownership challenges (Tenant.ManageSaml)",
				ToolName: "uteamup_tenant_saml_domain_list", HTTPMethod: "GET", RESTPath: "saml/domains",
				Args:            []ArgDef{{Name: "tenantGuid", Description: "Tenant GUID", Required: true, Type: "non-empty-uuid", QueryName: "tenantGuid"}},
				RejectExtraArgs: true,
			},
			{
				Name: "saml-domain-register", Description: "Register a domain disabled until DNS TXT verification; requires a saved SAML connection",
				ToolName: "uteamup_tenant_saml_domain_register", HTTPMethod: "POST", RESTPath: "saml/domains",
				Args:            []ArgDef{{Name: "tenantGuid", Description: "Tenant GUID", Required: true, Type: "non-empty-uuid", QueryName: "tenantGuid"}},
				Flags:           []FlagDef{{Name: "domain", Description: "Exact email domain, for example iteggs.com", Required: true, Type: "string"}},
				RejectExtraArgs: true,
			},
			{
				Name: "saml-domain-verify", Description: "Verify the current DNS TXT record and enable optional company SSO discovery",
				ToolName: "uteamup_tenant_saml_domain_verify", HTTPMethod: "POST", RESTPath: "saml/domains/{domainGuid}/verify",
				Args: []ArgDef{
					{Name: "tenantGuid", Description: "Tenant GUID", Required: true, Type: "non-empty-uuid", QueryName: "tenantGuid"},
					{Name: "domainGuid", Description: "Registered domain GUID", Required: true, Type: "non-empty-uuid"},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "saml-domain-disable", Description: "Disable SSO discovery and rotate its DNS challenge; retain the domain and business data",
				ToolName: "uteamup_tenant_saml_domain_disable", HTTPMethod: "DELETE", RESTPath: "saml/domains/{domainGuid}",
				Args: []ArgDef{
					{Name: "tenantGuid", Description: "Tenant GUID", Required: true, Type: "non-empty-uuid", QueryName: "tenantGuid"},
					{Name: "domainGuid", Description: "Registered domain GUID", Required: true, Type: "non-empty-uuid"},
				},
				RejectExtraArgs: true,
			},
			{
				Name: "get-saml", Description: "Read tenant SAML setup and certificate expiry (Tenant.ManageSaml)",
				ToolName: "uteamup_tenant_saml_get", HTTPMethod: "GET", RESTPath: "saml",
				Args:            []ArgDef{{Name: "tenantGuid", Description: "Tenant GUID", Required: true, Type: "non-empty-uuid", QueryName: "tenantGuid"}},
				RejectExtraArgs: true,
			},
			{
				Name: "update-saml", Description: "Save or activate SAML using a configuration JSON file; requires owner authorization and successful setup test",
				ToolName: "uteamup_tenant_saml_update", HTTPMethod: "PUT", RESTPath: "saml",
				Args:            []ArgDef{{Name: "tenantGuid", Description: "Tenant GUID", Required: true, Type: "non-empty-uuid", QueryName: "tenantGuid"}},
				Flags:           []FlagDef{{Name: "configuration-file", Short: "f", Description: "SamlSaveModel JSON: companyCode, metadataUrl or metadataXml, claim mappings, enabled (false for draft)", Required: true, Type: "string", RootJSONObjectFile: true}},
				RejectExtraArgs: true,
			},
			{
				Name: "test-saml", Description: "Validate a saved SAML draft using the system browser; retain current owner session",
				ToolName: "uteamup_tenant_saml_test", HTTPMethod: "POST", RESTPath: "saml/test",
				Args:                  []ArgDef{{Name: "tenantGuid", Description: "Tenant GUID", Required: true, Type: "non-empty-uuid", QueryName: "tenantGuid"}},
				Flags:                 []FlagDef{{Name: "request-file", Description: "Protected-loopback start request with clientId, state, redirectUri, codeChallenge and codeChallengeMethod", Required: true, Type: "string", RootJSONObjectFile: true}},
				DisableResponseExport: true, RejectExtraArgs: true,
			},
			{
				Name:        "industry-profiles-get",
				Description: "Get the active tenant's primary and additional industry profiles",
				ToolName:    "UteamupTenantIndustryProfilesGet",
				MCPOnly:     true,
			},
			{
				Name:        "additional-industries-set",
				Description: "Replace the active tenant's additional industry profiles without changing its primary coding profile",
				ToolName:    "UteamupTenantAdditionalIndustryProfilesSet",
				MCPOnly:     true,
				Flags: []FlagDef{
					{Name: "industry-profile-guid", BodyName: "additionalIndustryProfileGuids", Description: "Complete additional industry-profile GUID set; repeatable, omit all values to clear", Type: "stringSlice", Default: []string{}},
				},
			},
			{
				Name:        "modules-get",
				Description: "List active-tenant module families, plan availability, and effective state",
				ToolName:    "UteamupTenantModulesGet",
				MCPOnly:     true,
			},
			{
				Name:        "module-set",
				Description: "Enable or disable one active-tenant module family within the plan entitlement ceiling",
				ToolName:    "UteamupTenantModuleSet",
				MCPOnly:     true,
				Args: []ArgDef{
					{Name: "familyKey", Description: "Lower-case module family key, for example fleet", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "enabled", BodyName: "isEnabled", Description: "Enable or disable the family", Required: true, Type: "bool"},
				},
			},
			{
				Name:        "feature-maturity-get",
				Description: "Show the active tenant's effective web and mobile app feature levels (0 General, 1 Preview, 2 Beta, 3 Internal)",
				ToolName:    "UteamupTenantFeatureMaturityGet",
				MCPOnly:     true,
			},
			{
				Name:        "feature-maturity-set",
				Description: "Set the active tenant's web feature level and, optionally, a lower mobile app limit (the app follows the web level by default). Each mobile user still opts in from their Profile in the app",
				ToolName:    "UteamupTenantFeatureMaturitySet",
				MCPOnly:     true,
				Flags: []FlagDef{
					{Name: "max", BodyName: "maxFeatureMaturity", Description: "Web feature level 0-3 (3 Internal is for configured global admins only)", Required: true, Type: "int"},
					{Name: "mobile", BodyName: "mobileMaxFeatureMaturity", Description: "Mobile app limit 0-3, at most --max; omit to keep the current value", Type: "int"},
					{Name: "mobile-same-as-web", BodyName: "mobileSameAsWeb", Description: "Remove the mobile app limit so the app follows the web level (not with --mobile)", Type: "bool"},
				},
			},
			{
				Name:        "invite-defaults-get",
				Description: "Get the per-tenant invite-defaults configuration (auto-assign license, Radio seat + role)",
				ToolName:    "UteamupTenantInviteDefaultsGet",
				HTTPMethod:  "GET",
				RESTPath:    "{tenantGuidToGet}/invite-defaults",
				Args: []ArgDef{
					{Name: "tenantGuidToGet", Description: "Tenant GUID", Required: true, Type: "string"},
				},
			},
			{
				Name:        "invite-defaults-set",
				Description: "Update the per-tenant invite-defaults configuration",
				ToolName:    "UteamupTenantInviteDefaultsSet",
				HTTPMethod:  "PATCH",
				RESTPath:    "{tenantGuidToUpdate}/invite-defaults",
				Args: []ArgDef{
					{Name: "tenantGuidToUpdate", Description: "Tenant GUID", Required: true, Type: "string"},
				},
				Flags: []FlagDef{
					{Name: "auto-license", BodyName: "autoAssignLicenseOnInvite", Description: "Enable auto-assign license on invite", Type: "bool"},
					{Name: "license-type", BodyName: "defaultLicenseType", Description: "License type to auto-assign: 0=Regular, 1=Helpdesk", Type: "int"},
					{Name: "auto-role", BodyName: "autoAssignRoleOnInvite", Description: "Enable auto-assign role on invite", Type: "bool"},
					{Name: "role-id", BodyName: "defaultInviteRoleId", Description: "GUID of the default tenant-scoped role to auto-assign", Type: "string"},
					{Name: "auto-radio", BodyName: "autoAssignRadioLicenseOnInvite", Description: "Enable auto-assign Radio seat on invite", Type: "bool"},
				},
			},
			{
				Name:        "extend-trial",
				Description: "Extend a tenant's trial period (revives expired trials; requires Tenant.ExtendTrial)",
				ToolName:    "UteamupTenantExtendTrial",
				HTTPMethod:  "POST",
				RESTPath:    "{tenantGuid}/extend-trial",
				Args:        []ArgDef{{Name: "tenantGuid", Description: "Tenant GUID", Required: true, Type: "string"}},
				Flags: []FlagDef{
					{Name: "extend-by-days", BodyName: "extendByDays", Description: "Days to add to the current trial end (1-365); exactly one of this or --new-trial-end", Type: "int"},
					{Name: "new-trial-end", BodyName: "newTrialEndDate", Description: "Absolute new trial end (ISO 8601 UTC); exactly one of this or --extend-by-days", Type: "string"},
					{Name: "note", Description: "Audit note stored with the extension", Type: "string"},
				},
			},
			{
				Name:        "transfer-ownership",
				Description: "Make another member the tenant owner (only the current owner); in a household the previous owner stays a member. Asks you to confirm it is you",
				ToolName:    "UteamupTenantTransferOwnership",
				HTTPMethod:  "POST",
				RESTPath:    "{tenantGuid}/change-owner",
				Args:        []ArgDef{{Name: "tenantGuid", Description: "Tenant GUID", Required: true, Type: "non-empty-uuid"}},
				Flags: []FlagDef{
					{Name: "new-owner-user-guid", BodyName: "userGuid", Description: "User GUID of the member who becomes the owner", Required: true, Type: "string"},
				},
			},
			{
				Name:        "member-access-set",
				Description: "End or reopen a current-tenant member's access, preserving roles and seats; refuses the owner and caller. Asks you to confirm it is you",
				ToolName:    "UteamupTenantMemberAccessSet",
				HTTPMethod:  "PUT",
				RESTPath:    "users/{userGuid}/access",
				Args:        []ArgDef{{Name: "userGuid", Description: "Public member user GUID", Required: true, Type: "non-empty-uuid"}},
				Flags: []FlagDef{
					{Name: "access-allowed", BodyName: "accessAllowed", Description: "Explicit true to reopen expired access, false to end access now", Required: true, Type: "bool"},
				},
			},
			{
				Name:        "home-membership-set",
				Description: "UteamUP Home: set when a member's access ends and a resident's apartment in the current tenant; an omitted flag clears that value",
				ToolName:    "UteamupTenantHomeMembershipSet",
				HTTPMethod:  "PUT",
				RESTPath:    "users/{userGuid}/home-membership",
				Args:        []ArgDef{{Name: "userGuid", Description: "User GUID of the member", Required: true, Type: "non-empty-uuid"}},
				Flags: []FlagDef{
					{Name: "access-ends-at", BodyName: "accessEndsAt", Description: "When the member's access ends (ISO 8601 UTC, in the future); for a Guest", Type: "string"},
					{Name: "residence-location-guid", BodyName: "residenceLocationGuid", Description: "Housing association only: the location GUID of the member's apartment", Type: "string"},
				},
			},
			{
				Name:        "home-children-list",
				Description: "UteamUP Home: list the household's children under 13, who have no login",
				ToolName:    "UteamupTenantHomeChildrenList",
				HTTPMethod:  "GET",
				RESTPath:    "home-children",
			},
			{
				Name:        "home-children-add",
				Description: "UteamUP Home: record a child under 13 in the household, without a login",
				ToolName:    "UteamupTenantHomeChildrenAdd",
				HTTPMethod:  "POST",
				RESTPath:    "home-children",
				Flags: []FlagDef{
					{Name: "name", BodyName: "name", Description: "The child's name (at most 100 characters)", Required: true, Type: "string"},
					{Name: "birth-year", BodyName: "birthYear", Description: "Birth year, for example 2019; not in the future", Type: "int"},
				},
			},
			{
				Name:        "home-children-remove",
				Description: "UteamUP Home: remove a child from the household",
				ToolName:    "UteamupTenantHomeChildrenRemove",
				HTTPMethod:  "DELETE",
				RESTPath:    "home-children/{childGuid}",
				Args:        []ArgDef{{Name: "childGuid", Description: "GUID of the child", Required: true, Type: "non-empty-uuid"}},
			},
		}...),
	})
}
