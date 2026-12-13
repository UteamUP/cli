package registry

// Partner code links: a company shares chosen interface codes (never assets, work orders or
// drawings) with a partner company, and either side plans outages, work, switching and tests
// on them and answers the other side's plans. Needs the "Partner Code Links" and "Industrial
// Coding" features; a company that is not a side of a link gets 404.
// The reseller "partner" domain is a different thing.

var (
	partnerGrantDirections = []string{"mutual", "outbound", "inbound"}
	partnerPlanKinds       = []string{"outage", "work", "switching", "test"}
)

func partnerLinkArg() []ArgDef {
	return []ArgDef{{Name: "linkGuid", Description: "Partner link GUID", Required: true, Type: "uuid"}}
}

func partnerGrantArg() []ArgDef {
	return []ArgDef{{Name: "grantGuid", Description: "Grant (shared interface code) GUID", Required: true, Type: "uuid"}}
}

func partnerPlanArg() []ArgDef {
	return []ArgDef{{Name: "planGuid", Description: "Change plan GUID", Required: true, Type: "uuid"}}
}

func partnerGrantFlags() []FlagDef {
	return []FlagDef{
		{Name: "code-guid", BodyName: "codeGuid", Description: "Your own industry code GUID to share", Required: true, Type: "uuid"},
		{Name: "interface-label", BodyName: "interfaceLabel", Description: "Interface label shown to both sides, up to 150 characters", Required: true, Type: "string"},
		{Name: "direction", BodyName: "direction", Description: "Who may plan: mutual, outbound (you) or inbound (the partner)", Required: true, Type: "string", AllowedValues: partnerGrantDirections},
		{Name: "levels", BodyName: "levels", Description: "Comma-separated levels: notifyChange, planAndComment, impactAssessment (viewCode is always added)", Type: "stringSlice"},
	}
}

func partnerPlanFlags() []FlagDef {
	return []FlagDef{
		{Name: "title", BodyName: "title", Description: "Plan title, up to 200 characters", Required: true, Type: "string"},
		{Name: "starts-at", BodyName: "startsAt", Description: "Start (ISO 8601, UTC)", Required: true, Type: "string"},
		{Name: "ends-at", BodyName: "endsAt", Description: "End (ISO 8601, UTC), after the start and at most 60 days later", Required: true, Type: "string"},
		{Name: "kind", BodyName: "kind", Description: "outage, work, switching or test", Required: true, Type: "string", AllowedValues: partnerPlanKinds},
		{Name: "impact-summary", BodyName: "impactSummary", Description: "What the partner should expect, up to 1000 characters", Type: "string"},
		{Name: "workorder-guid", BodyName: "workorderGuid", Description: "One of your own work order GUIDs (never shown to the partner)", Type: "uuid"},
	}
}

func init() {
	Register(&Domain{
		Name:        "partner-coordination",
		Aliases:     []string{"partnercoordination", "partner-links"},
		Description: "Share interface codes with partner companies and coordinate change plans on them",
		APIPath:     "/api/partnercoordination",
		Actions: []Action{
			{
				Name:        "availability",
				Description: "Whether partner links, stakeholder alerting and weather on codes are available to your company",
				ToolName:    "UteamupPartnerCoordinationAvailability",
				HTTPMethod:  "GET",
				RESTPath:    "availability",
			},
			{
				Name:        "links",
				Description: "List partner links your company is a side of",
				ToolName:    "UteamupPartnerLinksList",
				HTTPMethod:  "GET",
				RESTPath:    "links",
				Flags: []FlagDef{
					{Name: "include-revoked", QueryName: "includeRevoked", Description: "Include revoked and declined links", Type: "bool"},
				},
			},
			{
				Name:        "link-invite",
				Description: "Invite another company to a partner link",
				ToolName:    "UteamupPartnerLinkInvite",
				HTTPMethod:  "POST",
				RESTPath:    "links",
				Flags: []FlagDef{
					{Name: "partner-tenant-guid", BodyName: "partnerTenantGuid", Description: "GUID of the company to invite", Required: true, Type: "non-empty-uuid"},
					{Name: "note", BodyName: "note", Description: "Note to the invited company", Type: "string"},
				},
			},
			{
				Name:        "link-accept",
				Description: "Accept an invitation sent to your company",
				ToolName:    "UteamupPartnerLinkAccept",
				HTTPMethod:  "POST",
				RESTPath:    "links/{linkGuid}/accept",
				Args:        partnerLinkArg(),
			},
			{
				Name:        "link-decline",
				Description: "Decline an invitation sent to your company",
				ToolName:    "UteamupPartnerLinkDecline",
				HTTPMethod:  "POST",
				RESTPath:    "links/{linkGuid}/decline",
				Args:        partnerLinkArg(),
			},
			{
				Name:        "link-revoke",
				Description: "Revoke a link (either side) or withdraw your invitation",
				ToolName:    "UteamupPartnerLinkRevoke",
				HTTPMethod:  "POST",
				RESTPath:    "links/{linkGuid}/revoke",
				Args:        partnerLinkArg(),
			},
			{
				Name:        "log",
				Description: "Read a link's coordination log, newest first",
				ToolName:    "UteamupPartnerLinkLog",
				HTTPMethod:  "GET",
				RESTPath:    "links/{linkGuid}/log",
				Args:        partnerLinkArg(),
				Flags: []FlagDef{
					{Name: "before", QueryName: "before", Description: "Only entries before this time (ISO 8601)", Type: "string"},
					{Name: "take", QueryName: "take", Description: "Entries to return (server caps at 200)", Default: 50, Type: "int"},
				},
			},
			{
				Name:        "grants",
				Description: "List the interface codes shared on an active link",
				ToolName:    "UteamupPartnerGrantsList",
				HTTPMethod:  "GET",
				RESTPath:    "links/{linkGuid}/grants",
				Args:        partnerLinkArg(),
				Flags: []FlagDef{
					{Name: "include-archived", QueryName: "includeArchived", Description: "Include archived grants (owner only)", Type: "bool"},
				},
			},
			{
				Name:        "grant-create",
				Description: "Share one of your codes on a link (owner only)",
				ToolName:    "UteamupPartnerGrantCreate",
				HTTPMethod:  "POST",
				RESTPath:    "links/{linkGuid}/grants",
				Args:        partnerLinkArg(),
				Flags:       partnerGrantFlags(),
			},
			{
				Name:        "grant-update",
				Description: "Replace a grant's code, label, direction and levels (owner only)",
				ToolName:    "UteamupPartnerGrantUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "grants/{grantGuid}",
				Args:        partnerGrantArg(),
				Flags:       partnerGrantFlags(),
			},
			{
				Name:        "grant-archive",
				Description: "Archive a grant so the partner no longer sees it (owner only, restorable)",
				ToolName:    "UteamupPartnerGrantArchive",
				HTTPMethod:  "POST",
				RESTPath:    "grants/{grantGuid}/archive",
				Args:        partnerGrantArg(),
			},
			{
				Name:        "grant-restore",
				Description: "Restore an archived grant (owner only)",
				ToolName:    "UteamupPartnerGrantRestore",
				HTTPMethod:  "POST",
				RESTPath:    "grants/{grantGuid}/restore",
				Args:        partnerGrantArg(),
			},
			{
				Name:        "grant-map",
				Description: "Map a grant to one of your own codes (partner side only)",
				ToolName:    "UteamupPartnerGrantMap",
				HTTPMethod:  "PUT",
				RESTPath:    "grants/{grantGuid}/mapping",
				Args:        partnerGrantArg(),
				Flags: []FlagDef{
					{Name: "partner-code-guid", BodyName: "partnerCodeGuid", Description: "Your own industry code GUID", Required: true, Type: "non-empty-uuid"},
				},
			},
			{
				Name:        "grant-unmap",
				Description: "Remove your code mapping from a grant (partner side only)",
				ToolName:    "UteamupPartnerGrantUnmap",
				HTTPMethod:  "PUT",
				RESTPath:    "grants/{grantGuid}/mapping",
				Args:        partnerGrantArg(),
				FixedBody:   map[string]any{"partnerCodeGuid": nil},
			},
			{
				Name:        "plans",
				Description: "List change plans on a shared code, newest first",
				ToolName:    "UteamupPartnerPlansList",
				HTTPMethod:  "GET",
				RESTPath:    "grants/{grantGuid}/plans",
				Args:        partnerGrantArg(),
			},
			{
				Name:        "plan-create",
				Description: "Plan an outage, work, switching or test on a shared code; the partner is notified",
				ToolName:    "UteamupPartnerPlanCreate",
				HTTPMethod:  "POST",
				RESTPath:    "grants/{grantGuid}/plans",
				Args:        partnerGrantArg(),
				Flags:       partnerPlanFlags(),
			},
			{
				Name:        "plan-get",
				Description: "Get a change plan with its responses",
				ToolName:    "UteamupPartnerPlanGet",
				HTTPMethod:  "GET",
				RESTPath:    "plans/{planGuid}",
				Args:        partnerPlanArg(),
			},
			{
				Name:        "plan-update",
				Description: "Replace your change plan; it goes back to planned",
				ToolName:    "UteamupPartnerPlanUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "plans/{planGuid}",
				Args:        partnerPlanArg(),
				Flags:       partnerPlanFlags(),
			},
			{
				Name:        "plan-cancel",
				Description: "Cancel your change plan",
				ToolName:    "UteamupPartnerPlanCancel",
				HTTPMethod:  "POST",
				RESTPath:    "plans/{planGuid}/cancel",
				Args:        partnerPlanArg(),
			},
			{
				Name:        "plan-done",
				Description: "Mark your change plan done",
				ToolName:    "UteamupPartnerPlanDone",
				HTTPMethod:  "POST",
				RESTPath:    "plans/{planGuid}/done",
				Args:        partnerPlanArg(),
			},
			{
				Name:        "plan-comment",
				Description: "Comment on a change plan",
				ToolName:    "UteamupPartnerPlanComment",
				HTTPMethod:  "POST",
				RESTPath:    "plans/{planGuid}/responses/comment",
				Args:        partnerPlanArg(),
				Flags: []FlagDef{
					{Name: "text", BodyName: "text", Description: "Comment, up to 1000 characters", Required: true, Type: "string"},
				},
			},
			{
				Name:        "plan-accept",
				Description: "Accept the other company's change plan",
				ToolName:    "UteamupPartnerPlanAccept",
				HTTPMethod:  "POST",
				RESTPath:    "plans/{planGuid}/responses/accept",
				Args:        partnerPlanArg(),
				Flags: []FlagDef{
					{Name: "text", BodyName: "text", Description: "Optional note, up to 1000 characters", Type: "string"},
				},
			},
			{
				Name:        "plan-request-shift",
				Description: "Ask the other company to move its change plan to a proposed window",
				ToolName:    "UteamupPartnerPlanRequestShift",
				HTTPMethod:  "POST",
				RESTPath:    "plans/{planGuid}/responses/request-shift",
				Args:        partnerPlanArg(),
				Flags: []FlagDef{
					{Name: "proposed-starts-at", BodyName: "proposedStartsAt", Description: "Proposed start (ISO 8601, UTC)", Required: true, Type: "string"},
					{Name: "proposed-ends-at", BodyName: "proposedEndsAt", Description: "Proposed end (ISO 8601, UTC)", Required: true, Type: "string"},
					{Name: "text", BodyName: "text", Description: "Reason, up to 1000 characters", Type: "string"},
				},
			},
			{
				Name:        "plan-log",
				Description: "Read a change plan's log",
				ToolName:    "UteamupPartnerPlanLog",
				HTTPMethod:  "GET",
				RESTPath:    "plans/{planGuid}/log",
				Args:        partnerPlanArg(),
			},
			{
				Name:        "inbox",
				Description: "Change plans waiting for your company's answer, soonest first",
				ToolName:    "UteamupPartnerInbox",
				HTTPMethod:  "GET",
				RESTPath:    "inbox",
			},
		},
	})
}
