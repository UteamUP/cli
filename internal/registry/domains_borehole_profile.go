package registry

// Borehole profiles for the schematic strip: status, depths, temperature, casing and feed
// intervals, plus a sync from the UOS borehole register that never overwrites a differing
// value (it records a conflict instead). Profiles are archived, never deleted.

func boreholeProfileFlags() []FlagDef {
	return []FlagDef{
		{Name: "name", BodyName: "name", Description: "Borehole name, for example HE-21 (unique among unarchived profiles)", Required: true, Type: "string"},
		{Name: "status", BodyName: "status", Description: "producing, unfinished, shutIn, closed, abandoned or other", Required: true, Type: "string",
			AllowedValues: []string{"producing", "unfinished", "shutIn", "closed", "abandoned", "other"}},
		{Name: "borehole-uid", BodyName: "boreholeUid", Description: "UOS borehole register id", Type: "int"},
		{Name: "code-guid", BodyName: "codeGuid", Description: "Industry code GUID of the borehole (needs Coding.Update)", Type: "uuid"},
		{Name: "status-note", BodyName: "statusNote", Description: "Note about the status, up to 500 characters", Type: "string"},
		{Name: "status-since", BodyName: "statusSince", Description: "Status since (YYYY-MM-DD)", Type: "string"},
		{Name: "kind", BodyName: "kind", Description: "Kind, for example production or reinjection", Type: "string"},
		{Name: "orifice-mm", BodyName: "orificeMm", Description: "Orifice in millimetres", Type: "decimal"},
		{Name: "total-depth-md", BodyName: "totalDepthMd", Description: "Total measured depth in metres", Type: "decimal"},
		{Name: "max-temperature-c", BodyName: "maxTemperatureC", Description: "Maximum measured temperature in °C", Type: "decimal"},
		{Name: "max-temperature-depth-md", BodyName: "maxTemperatureDepthMd", Description: "Measured depth of the maximum temperature in metres", Type: "decimal"},
		{Name: "max-temperature-at", BodyName: "maxTemperatureAt", Description: "When the maximum temperature was measured (YYYY-MM-DD)", Type: "string"},
		{Name: "drilling-started", BodyName: "drillingStarted", Description: "Drilling start date (YYYY-MM-DD)", Type: "string"},
		{Name: "drilling-ended", BodyName: "drillingEnded", Description: "Drilling end date (YYYY-MM-DD)", Type: "string"},
		{Name: "uos-register-name", BodyName: "uosRegisterName", Description: "Name in the UOS borehole register", Type: "string"},
	}
}

func boreholeProfileArg() []ArgDef {
	return []ArgDef{{Name: "profileGuid", Description: "Borehole profile GUID", Required: true, Type: "uuid"}}
}

func init() {
	Register(&Domain{
		Name:        "borehole-profile",
		Aliases:     []string{"boreholeprofile"},
		Description: "Manage borehole profiles for the schematic strip: status, depths, intervals and UOS sync",
		APIPath:     "/api/boreholes/profiles",
		Actions: []Action{
			{
				Name:              "list",
				Description:       "List borehole profiles with a status summary and the deepest depth; archived ones need --include-archived",
				ToolName:          "UteamupBoreholeProfileList",
				HTTPMethod:        "GET",
				UseDomainBasePath: true,
				Flags: []FlagDef{
					{Name: "include-archived", QueryName: "includeArchived", Description: "Include archived profiles", Type: "bool"},
					{Name: "code-guid", QueryName: "codeGuid", Description: "Only the wells on this industry code and the codes below it (needs Coding.Read)", Type: "uuid"},
				},
			},
			{
				Name:        "get",
				Description: "Get one borehole profile with intervals and UOS conflicts",
				ToolName:    "UteamupBoreholeProfileGet",
				HTTPMethod:  "GET",
				RESTPath:    "{profileGuid}",
				Args:        boreholeProfileArg(),
			},
			{
				Name:              "create",
				Description:       "Create a borehole profile",
				ToolName:          "UteamupBoreholeProfileCreate",
				HTTPMethod:        "POST",
				UseDomainBasePath: true,
				Flags:             boreholeProfileFlags(),
			},
			{
				Name:        "update",
				Description: "Replace a borehole profile; send every field you want to keep",
				ToolName:    "UteamupBoreholeProfileUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "{profileGuid}",
				Args:        boreholeProfileArg(),
				Flags:       boreholeProfileFlags(),
			},
			{
				Name:        "archive",
				Description: "Archive a borehole profile (hidden from the strip, restorable)",
				ToolName:    "UteamupBoreholeProfileArchive",
				HTTPMethod:  "POST",
				RESTPath:    "{profileGuid}/archive",
				Args:        boreholeProfileArg(),
			},
			{
				Name:        "restore",
				Description: "Restore an archived borehole profile",
				ToolName:    "UteamupBoreholeProfileRestore",
				HTTPMethod:  "POST",
				RESTPath:    "{profileGuid}/restore",
				Args:        boreholeProfileArg(),
			},
			{
				Name:        "intervals-set",
				Description: "Replace every interval of a profile (max 200, from < to, 0-10000 m)",
				ToolName:    "UteamupBoreholeProfileIntervalsSet",
				HTTPMethod:  "PUT",
				RESTPath:    "{profileGuid}/intervals",
				Args:        boreholeProfileArg(),
				Flags: []FlagDef{
					{Name: "intervals-file", BodyName: "intervals", Description: "JSON file with the intervals: [{\"kind\": \"casing\", \"fromMd\": 0, \"toMd\": 350, \"diameterInch\": 13.375, \"source\": \"UOS\"}]; kind is casing, liner, openHole, feedSteam or feedWater; [] clears them", Required: true, Type: "string", JSONFile: true},
				},
			},
			{
				Name:        "sync-uos",
				Description: "Fill empty fields from the UOS borehole register; differing values are reported as conflicts, never overwritten",
				ToolName:    "UteamupBoreholeProfileSyncUos",
				HTTPMethod:  "POST",
				RESTPath:    "{profileGuid}/sync-uos",
				Args:        boreholeProfileArg(),
			},
			{
				Name:        "import-summary",
				Description: "Create or update profiles (matched by name) from a summary CSV: WELL ID,Status,Orifice_mm,Max Depth,Type,...",
				ToolName:    "UteamupBoreholeProfileImport",
				HTTPMethod:  "POST",
				RESTPath:    "import",
				Flags: []FlagDef{
					{Name: "file", Short: "f", BodyName: "summary", Description: "Path to the summary CSV", Required: true, Type: "string", UploadFile: true},
				},
			},
			{
				Name:        "import-intervals",
				Description: "Replace intervals of profiles (matched by name) from an intervals CSV: WELL ID,from,to,casing,diameter_in",
				ToolName:    "UteamupBoreholeProfileImport",
				HTTPMethod:  "POST",
				RESTPath:    "import",
				Flags: []FlagDef{
					{Name: "file", Short: "f", BodyName: "intervals", Description: "Path to the intervals CSV", Required: true, Type: "string", UploadFile: true},
				},
			},
		},
	})
}
