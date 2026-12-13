package registry

// Stakeholder alerting: a notice about a change window on an industry code goes to chosen
// people, roles and partner companies by in-app, email, SMS, Teams and Outlook invite, with a
// per-channel receipt. Notification rules send the same alerts automatically. Notices need
// the "Stakeholder Alerting" feature; rules need no feature.

var notificationRuleCriticalities = []string{"A", "B", "C", "D", "Critical", "High", "Medium", "Low"}

const noticeChannelsHelp = "Channel flags added together: InApp 1, Email 2, Sms 16, Teams 32, CalendarInvite 64"

func stakeholderAudienceQueryFlags() []FlagDef {
	return []FlagDef{
		{Name: "code-guid", QueryName: "codeGuid", Description: "Industry code GUID", Required: true, Type: "non-empty-uuid"},
		{Name: "starts-at", QueryName: "startsAt", Description: "Window start (ISO 8601, UTC)", Required: true, Type: "string"},
		{Name: "ends-at", QueryName: "endsAt", Description: "Window end (ISO 8601, UTC)", Required: true, Type: "string"},
		{Name: "channels", QueryName: "channels", Description: noticeChannelsHelp, Default: 1, Type: "int"},
		{Name: "recipient-user-guids", QueryName: "recipientUserGuids", Description: "Comma-separated recipient user GUIDs", Type: "stringSlice"},
		{Name: "recipient-role-guids", QueryName: "recipientRoleGuids", Description: "Comma-separated recipient role GUIDs", Type: "stringSlice"},
		{Name: "include-partner-tenants", QueryName: "includePartnerTenants", Description: "Also notify partner companies on the code's grants", Type: "bool"},
		{Name: "teams-team-id", QueryName: "teamsTeamId", Description: "Microsoft Teams team id for the channel post", Type: "string"},
		{Name: "teams-channel-id", QueryName: "teamsChannelId", Description: "Microsoft Teams channel id for the channel post", Type: "string"},
	}
}

func stakeholderNoticeSendFlags() []FlagDef {
	return []FlagDef{
		{Name: "code-guid", BodyName: "codeGuid", Description: "Industry code GUID", Required: true, Type: "non-empty-uuid"},
		{Name: "starts-at", BodyName: "startsAt", Description: "Window start (ISO 8601, UTC)", Required: true, Type: "string"},
		{Name: "ends-at", BodyName: "endsAt", Description: "Window end (ISO 8601, UTC)", Required: true, Type: "string"},
		{Name: "title", BodyName: "title", Description: "Title, up to 200 characters", Required: true, Type: "string"},
		{Name: "message", BodyName: "message", Description: "Message, up to 2000 characters", Type: "string"},
		{Name: "channels", BodyName: "channels", Description: noticeChannelsHelp, Default: 1, Type: "int"},
		{Name: "recipient-user-guids", BodyName: "recipientUserGuids", Description: "Comma-separated recipient user GUIDs", Type: "stringSlice"},
		{Name: "recipient-role-guids", BodyName: "recipientRoleGuids", Description: "Comma-separated recipient role GUIDs", Type: "stringSlice"},
		{Name: "include-partner-tenants", BodyName: "includePartnerTenants", Description: "Also notify partner companies on the code's grants", Type: "bool"},
		{Name: "teams-team-id", BodyName: "teamsTeamId", Description: "Microsoft Teams team id for the channel post", Type: "string"},
		{Name: "teams-channel-id", BodyName: "teamsChannelId", Description: "Microsoft Teams channel id for the channel post", Type: "string"},
		{Name: "plan-guid", BodyName: "planGuid", Description: "Partner change plan the notice is about", Type: "uuid"},
		{Name: "confirm", BodyName: "confirm", Description: "Confirm you reviewed the impact (SMS may cost money)", Required: true, Type: "bool", MustBeTrue: true},
	}
}

func notificationRuleFlags() []FlagDef {
	return []FlagDef{
		{Name: "trigger-type", BodyName: "triggerType", Description: "Trigger, for example PartnerChangePlanned, OverlapOrProhibited, WeatherAlertOnCode or PlanNotice", Required: true, Type: "string"},
		{Name: "severity", BodyName: "severity", Description: "Severity (default Warning)", Type: "string"},
		{Name: "category", BodyName: "category", Description: "Category (default System)", Type: "string"},
		{Name: "channels", BodyName: "channels", Description: "Channel flags added together: InApp 1, Email 2, MobilePush 4, MCP 8, Sms 16, Teams 32, CalendarInvite 64", Type: "int"},
		{Name: "advance-warning-days", BodyName: "advanceWarningDays", Description: "Days of advance warning, 0-3650", Type: "int"},
		{Name: "active", BodyName: "isActive", Description: "Whether the rule is active (default true)", Type: "bool"},
		{Name: "filter-json", BodyName: "filterJson", Description: "Filter as a JSON string, up to 4000 characters", Type: "string"},
		{Name: "code-guid", BodyName: "codeGuid", Description: "Your industry code GUID; the rule applies to it and its subtree", Type: "uuid"},
		{Name: "minimum-criticality", BodyName: "minimumCriticality", Description: "Only codes at or above this criticality", Type: "string", AllowedValues: notificationRuleCriticalities},
		{Name: "recipient-group-file", BodyName: "recipientGroup", Description: "JSON file with { userGuids, roleGuids, partnerTenants, teams: { teamId, channelId } }", Type: "string", JSONFile: true},
	}
}

func init() {
	Register(&Domain{
		Name:        "stakeholder-notice",
		Aliases:     []string{"stakeholder-notices", "stakeholdernotice"},
		Description: "Preview, send and track stakeholder notices about change windows on industry codes",
		APIPath:     "/api/stakeholdernotices",
		Actions: []Action{
			{
				Name:        "channels",
				Description: "Which notice channels are configured (in-app, email, calendar invite, SMS, Teams)",
				ToolName:    "UteamupStakeholderNoticeChannels",
				HTTPMethod:  "GET",
				RESTPath:    "channels",
			},
			{
				Name:        "impact",
				Description: "Preview who and what a notice would reach: affected codes, partners and messages per channel",
				ToolName:    "UteamupStakeholderNoticeImpact",
				HTTPMethod:  "GET",
				RESTPath:    "impact",
				Flags:       stakeholderAudienceQueryFlags(),
			},
			{
				Name:              "send",
				Description:       "Send a notice; read the impact first and pass --confirm",
				ToolName:          "UteamupStakeholderNoticeSend",
				HTTPMethod:        "POST",
				UseDomainBasePath: true,
				Flags:             stakeholderNoticeSendFlags(),
			},
			{
				Name:              "list",
				Description:       "List sent notices, newest first, with receipt summaries",
				ToolName:          "UteamupStakeholderNoticeList",
				HTTPMethod:        "GET",
				UseDomainBasePath: true,
			},
			{
				Name:        "get",
				Description: "Get a notice with its deliveries and receipts",
				ToolName:    "UteamupStakeholderNoticeGet",
				HTTPMethod:  "GET",
				RESTPath:    "{noticeGuid}",
				Args:        []ArgDef{{Name: "noticeGuid", Description: "Notice GUID", Required: true, Type: "uuid"}},
			},
		},
	})

	Register(&Domain{
		Name:        "notification-rule",
		Aliases:     []string{"notification-rules", "notificationrule"},
		Description: "Manage notification rules, including stakeholder alerting rules on code subtrees",
		APIPath:     "/api/notificationrules",
		Actions: []Action{
			{
				Name:              "list",
				Description:       "List your company's notification rules",
				ToolName:          "UteamupNotificationRuleList",
				HTTPMethod:        "GET",
				UseDomainBasePath: true,
			},
			{
				Name:        "get",
				Description: "Get a notification rule by GUID",
				ToolName:    "UteamupNotificationRuleGet",
				HTTPMethod:  "GET",
				RESTPath:    "by-guid/{ruleGuid}",
				Args:        notificationRuleArg(),
			},
			{
				Name:              "create",
				Description:       "Create a notification rule",
				ToolName:          "UteamupNotificationRuleCreate",
				HTTPMethod:        "POST",
				UseDomainBasePath: true,
				Flags:             notificationRuleFlags(),
			},
			{
				Name:        "update",
				Description: "Replace a notification rule; send every field you want to keep",
				ToolName:    "UteamupNotificationRuleUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "by-guid/{ruleGuid}",
				Args:        notificationRuleArg(),
				Flags:       notificationRuleFlags(),
			},
		},
	})
}

func notificationRuleArg() []ArgDef {
	return []ArgDef{{Name: "ruleGuid", Description: "Notification rule GUID", Required: true, Type: "uuid"}}
}
