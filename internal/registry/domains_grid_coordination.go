package registry

// Multi-organisation grid coordination: shared spaces where a transmission operator (TSO)
// plans line outages and generators plan jobs, overlaps are flagged against each job's
// sensitive lines, and either side can ask the other to move. Only active members of a
// space can read it. Needs the "Power Grid Operations" feature on an EnergyPower tenant.

var gridCoordinationRoles = []string{"tso", "generator"}

func gridSpaceArg() ArgDef {
	return ArgDef{Name: "spaceGuid", Description: "Coordination space GUID", Required: true, Type: "uuid"}
}

func gridOutageFlags() []FlagDef {
	return []FlagDef{
		{Name: "line-guid", BodyName: "lineGuid", Description: "Space line GUID that goes out", Required: true, Type: "uuid"},
		{Name: "date", BodyName: "date", Description: "Outage date (YYYY-MM-DD)", Required: true, Type: "string"},
		{Name: "start", BodyName: "start", Description: "Start time (HH:mm), before --end", Required: true, Type: "string"},
		{Name: "end", BodyName: "end", Description: "End time (HH:mm)", Required: true, Type: "string"},
		{Name: "note", BodyName: "note", Description: "Note, up to 300 characters", Type: "string"},
	}
}

func gridJobFlags() []FlagDef {
	return []FlagDef{
		{Name: "title", BodyName: "title", Description: "Job title, up to 200 characters", Required: true, Type: "string"},
		{Name: "date", BodyName: "date", Description: "Job date (YYYY-MM-DD)", Required: true, Type: "string"},
		{Name: "start", BodyName: "start", Description: "Start time (HH:mm), before --end", Required: true, Type: "string"},
		{Name: "end", BodyName: "end", Description: "End time (HH:mm)", Required: true, Type: "string"},
		{Name: "code-guid", BodyName: "codeGuid", Description: "Your industry code GUID; sets the code text and the sensitive lines from your grid state rules", Type: "uuid"},
		{Name: "code-text", BodyName: "codeText", Description: "Code text shown to the other members when no --code-guid is given, up to 60 characters", Type: "string"},
		{Name: "plant-short-code", BodyName: "plantShortCode", Description: "Plant short code, for example FOL", Type: "string"},
		{Name: "workorder-guid", BodyName: "workorderGuid", Description: "Your work order GUID (never shown to other members)", Type: "uuid"},
	}
}

func gridOutageArgs() []ArgDef {
	return []ArgDef{gridSpaceArg(), {Name: "outageGuid", Description: "Outage GUID", Required: true, Type: "uuid"}}
}

func gridJobArgs() []ArgDef {
	return []ArgDef{gridSpaceArg(), {Name: "jobGuid", Description: "Job GUID", Required: true, Type: "uuid"}}
}

func gridRequestArg() []ArgDef {
	return []ArgDef{{Name: "requestGuid", Description: "Coordination request GUID", Required: true, Type: "uuid"}}
}

func init() {
	Register(&Domain{
		Name:        "grid-coordination",
		Aliases:     []string{"gridcoordination"},
		Description: "Coordinate line outages and generator jobs across organisations in shared grid spaces",
		APIPath:     "/api/gridcoordination",
		Actions: []Action{
			{
				Name:        "spaces",
				Description: "List the coordination spaces your tenant belongs to or is invited to",
				ToolName:    "UteamupGridCoordinationSpaceList",
				HTTPMethod:  "GET",
				RESTPath:    "spaces",
			},
			{
				Name:        "space-create",
				Description: "Create a coordination space; your tenant becomes its first active member",
				ToolName:    "UteamupGridCoordinationSpaceCreate",
				HTTPMethod:  "POST",
				RESTPath:    "spaces",
				Flags: []FlagDef{
					{Name: "name", BodyName: "name", Description: "Space name, up to 150 characters", Required: true, Type: "string"},
					{Name: "role", BodyName: "role", Description: "Your role in the space: tso or generator", Required: true, Type: "string", AllowedValues: gridCoordinationRoles},
				},
			},
			{
				Name:        "space-get",
				Description: "Get a space for a date: members, lines, sites, outages, jobs, overlaps, requests and the latest log",
				ToolName:    "UteamupGridCoordinationSpaceGet",
				HTTPMethod:  "GET",
				RESTPath:    "spaces/{spaceGuid}",
				Args:        []ArgDef{gridSpaceArg()},
				Flags:       []FlagDef{gridDateFlag()},
			},
			{
				Name:        "space-update",
				Description: "Update a space's name, map bounds and plan window",
				ToolName:    "UteamupGridCoordinationSpaceUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "spaces/{spaceGuid}",
				Args:        []ArgDef{gridSpaceArg()},
				Flags: []FlagDef{
					{Name: "name", BodyName: "name", Description: "Space name, up to 150 characters", Required: true, Type: "string"},
					{Name: "map-bounds-json", BodyName: "mapBoundsJson", Description: "Map bounds as a JSON array [west, south, east, north], for example [-20.5,63.8,-18.5,64.4]", Type: "string"},
					{Name: "plan-from-date", BodyName: "planFromDate", Description: "First day of the shared plan (YYYY-MM-DD)", Type: "string"},
					{Name: "plan-days", BodyName: "planDays", Description: "Days in the shared plan (1-60)", Type: "int"},
				},
			},
			{
				Name:        "invite",
				Description: "Invite another tenant to the space",
				ToolName:    "UteamupGridCoordinationMemberInvite",
				HTTPMethod:  "POST",
				RESTPath:    "spaces/{spaceGuid}/members",
				Args:        []ArgDef{gridSpaceArg()},
				Flags: []FlagDef{
					{Name: "tenant-guid", BodyName: "tenantGuid", Description: "GUID of the tenant to invite", Required: true, Type: "uuid"},
					{Name: "role", BodyName: "role", Description: "Its role in the space: tso or generator", Required: true, Type: "string", AllowedValues: gridCoordinationRoles},
				},
			},
			{
				Name:        "accept-membership",
				Description: "Accept your tenant's invitation to a space",
				ToolName:    "UteamupGridCoordinationMembershipAccept",
				HTTPMethod:  "POST",
				RESTPath:    "spaces/{spaceGuid}/membership/accept",
				Args:        []ArgDef{gridSpaceArg()},
			},
			{
				Name:        "decline-membership",
				Description: "Decline your tenant's invitation to a space",
				ToolName:    "UteamupGridCoordinationMembershipDecline",
				HTTPMethod:  "POST",
				RESTPath:    "spaces/{spaceGuid}/membership/decline",
				Args:        []ArgDef{gridSpaceArg()},
			},
			{
				Name:        "leave",
				Description: "Leave a space",
				ToolName:    "UteamupGridCoordinationMembershipLeave",
				HTTPMethod:  "POST",
				RESTPath:    "spaces/{spaceGuid}/membership/leave",
				Args:        []ArgDef{gridSpaceArg()},
			},
			{
				Name:        "lines-import",
				Description: "Create or update space lines from a GeoJSON FeatureCollection (TSO members only)",
				ToolName:    "UteamupGridCoordinationLineImport",
				HTTPMethod:  "POST",
				RESTPath:    "spaces/{spaceGuid}/lines/import",
				Args:        []ArgDef{gridSpaceArg()},
				Flags: []FlagDef{
					{Name: "file", Short: "f", BodyName: "geoJson", Description: "GeoJSON FeatureCollection of LineString or MultiLineString features; properties name, voltage or kv, operator and ref are read", Required: true, Type: "string", JSONFile: true},
				},
			},
			{
				Name:        "outage-add",
				Description: "Plan a line outage (TSO members only)",
				ToolName:    "UteamupGridCoordinationOutageAdd",
				HTTPMethod:  "POST",
				RESTPath:    "spaces/{spaceGuid}/outages",
				Args:        []ArgDef{gridSpaceArg()},
				Flags:       gridOutageFlags(),
			},
			{
				Name:        "outage-update",
				Description: "Move or change a planned outage",
				ToolName:    "UteamupGridCoordinationOutageUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "spaces/{spaceGuid}/outages/{outageGuid}",
				Args:        gridOutageArgs(),
				Flags:       gridOutageFlags(),
			},
			{
				Name:        "outage-cancel",
				Description: "Cancel a planned outage",
				ToolName:    "UteamupGridCoordinationOutageCancel",
				HTTPMethod:  "POST",
				RESTPath:    "spaces/{spaceGuid}/outages/{outageGuid}/cancel",
				Args:        gridOutageArgs(),
			},
			{
				Name:        "job-add",
				Description: "Plan a generator job (generator members only)",
				ToolName:    "UteamupGridCoordinationJobAdd",
				HTTPMethod:  "POST",
				RESTPath:    "spaces/{spaceGuid}/jobs",
				Args:        []ArgDef{gridSpaceArg()},
				Flags:       gridJobFlags(),
			},
			{
				Name:        "job-update",
				Description: "Move or change a planned job",
				ToolName:    "UteamupGridCoordinationJobUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "spaces/{spaceGuid}/jobs/{jobGuid}",
				Args:        gridJobArgs(),
				Flags:       gridJobFlags(),
			},
			{
				Name:        "job-cancel",
				Description: "Cancel a planned job",
				ToolName:    "UteamupGridCoordinationJobCancel",
				HTTPMethod:  "POST",
				RESTPath:    "spaces/{spaceGuid}/jobs/{jobGuid}/cancel",
				Args:        gridJobArgs(),
			},
			{
				Name:        "request-send",
				Description: "Ask another member to move a job (TSO to job owner) or an outage (generator to TSO)",
				ToolName:    "UteamupGridCoordinationRequestSend",
				HTTPMethod:  "POST",
				RESTPath:    "spaces/{spaceGuid}/requests",
				Args:        []ArgDef{gridSpaceArg()},
				Flags: []FlagDef{
					{Name: "kind", BodyName: "kind", Description: "moveJob or moveOutage", Required: true, Type: "string", AllowedValues: []string{"moveJob", "moveOutage"}},
					{Name: "outage-guid", BodyName: "outageGuid", Description: "Outage to move (with --kind moveOutage)", Type: "uuid"},
					{Name: "job-guid", BodyName: "jobGuid", Description: "Job to move (with --kind moveJob)", Type: "uuid"},
					{Name: "proposed-date", BodyName: "proposedDate", Description: "Proposed new date (YYYY-MM-DD); omit to take the first free later date on accept", Type: "string"},
					{Name: "reason", BodyName: "reason", Description: "Reason, up to 500 characters", Type: "string"},
				},
			},
			{
				Name:        "request-accept",
				Description: "Accept a request sent to your tenant and apply the move",
				ToolName:    "UteamupGridCoordinationRequestAccept",
				HTTPMethod:  "POST",
				RESTPath:    "requests/{requestGuid}/accept",
				Args:        gridRequestArg(),
			},
			{
				Name:        "request-decline",
				Description: "Decline a request sent to your tenant",
				ToolName:    "UteamupGridCoordinationRequestDecline",
				HTTPMethod:  "POST",
				RESTPath:    "requests/{requestGuid}/decline",
				Args:        gridRequestArg(),
			},
			{
				Name:        "log",
				Description: "Read a space's coordination log, newest first",
				ToolName:    "UteamupGridCoordinationLog",
				HTTPMethod:  "GET",
				RESTPath:    "spaces/{spaceGuid}/log",
				Args:        []ArgDef{gridSpaceArg()},
				Flags: []FlagDef{
					{Name: "before", QueryName: "before", Description: "Only entries before this time (ISO 8601)", Type: "string"},
					{Name: "take", QueryName: "take", Description: "Entries to return (server caps at 200)", Default: 50, Type: "int"},
				},
			},
		},
	})
}
