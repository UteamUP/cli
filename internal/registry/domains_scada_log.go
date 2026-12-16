package registry

// Industry log (SCADA alarm log): imported alarm screens (read-only from SCADA), alarm acknowledgement
// in UteamUP, and the tag list with alarm and trip limits. Needs the "SCADA Log" feature.

func init() {
	Register(&Domain{
		Name:        "scada-log",
		Aliases:     []string{"scadalog"},
		Description: "Industry log: import SCADA/PLC alarm logs, read and acknowledge alarms, and manage SCADA tags",
		APIPath:     "/api/scadalog",
		Actions: []Action{
			{
				Name:        "imports",
				Description: "List imported alarm logs with clock source, trip reason and unacknowledged count",
				ToolName:    "UteamupScadaLogImportList",
				HTTPMethod:  "GET",
				RESTPath:    "imports",
			},
			{
				Name:        "import",
				Description: "Import an alarm log file (.csv or .txt, max 5 MB)",
				ToolName:    "UteamupScadaLogImport",
				HTTPMethod:  "POST",
				RESTPath:    "imports",
				FormBody:    true,
				Flags: []FlagDef{
					{Name: "file", Short: "f", BodyName: "file", Description: "Path to the alarm log (.csv or .txt)", Required: true, Type: "string", UploadFile: true},
					{Name: "clock-source", BodyName: "clockSource", Description: "Whose clock the times come from, for example \"M+M PLC\"", Required: true, Type: "string"},
					{Name: "year", BodyName: "year", Description: "Year for rows without a year (2000-2100)", Required: true, Type: "int"},
					{Name: "clock-offset-seconds", BodyName: "clockOffsetSeconds", Description: "Known clock offset in seconds against the reference", Type: "int"},
					{Name: "clock-offset-reference", BodyName: "clockOffsetReference", Description: "Reference for the offset, for example NTP", Type: "string"},
					{Name: "clock-note", BodyName: "clockNote", Description: "Note about the clock, up to 500 characters", Type: "string"},
					{Name: "atmospheric-pressure-bar", BodyName: "atmosphericPressureBar", Description: "Atmospheric pressure used for bar(g)/bar(a) conversion (0.5-1.2, default 1.01325)", Type: "decimal"},
					{Name: "trip-reason", BodyName: "tripReason", Description: "Trip reason; omit to use the earliest trip row", Type: "string"},
					{Name: "trip-alarm-numbers", BodyName: "tripAlarmNumbers", Description: "Comma-separated alarm numbers that count as trips, for example 42,57", Type: "string"},
				},
			},
			{
				Name:        "alarms",
				Description: "List alarms newest first, with limits converted between bar(g) and bar(a)",
				ToolName:    "UteamupScadaLogAlarmList",
				HTTPMethod:  "GET",
				RESTPath:    "alarms",
				Flags: []FlagDef{
					{Name: "import-guid", QueryName: "importGuid", Description: "Only alarms from this import", Type: "uuid"},
					{Name: "code-guid", QueryName: "codeGuid", Description: "Only alarms on this industry code", Type: "uuid"},
					{Name: "include-child-codes", QueryName: "includeChildCodes", Description: "With --code-guid: also alarms on every code below it (a whole system)", Type: "bool"},
					{Name: "trip-only", QueryName: "tripOnly", Description: "Only trip alarms", Type: "bool"},
					{Name: "unacknowledged-only", QueryName: "unacknowledgedOnly", Description: "Only alarms nobody has acknowledged", Type: "bool"},
					{Name: "page", Short: "p", QueryName: "page", Description: "Page number, from 1", Default: 1, Type: "int"},
					{Name: "page-size", Short: "s", QueryName: "pageSize", Description: "Alarms per page (server caps at 200)", Default: 50, Type: "int"},
				},
			},
			{
				Name:        "alarm-systems",
				Description: "Count alarms per system of the plant (the code directly below a top-level code), plus the rows without a code",
				ToolName:    "UteamupScadaLogAlarmSystems",
				HTTPMethod:  "GET",
				RESTPath:    "alarms/systems",
				Flags: []FlagDef{
					{Name: "import-guid", QueryName: "importGuid", Description: "Only alarms from this import", Type: "uuid"},
					{Name: "trip-only", QueryName: "tripOnly", Description: "Only trip alarms", Type: "bool"},
					{Name: "unacknowledged-only", QueryName: "unacknowledgedOnly", Description: "Only alarms nobody has acknowledged", Type: "bool"},
				},
			},
			{
				Name:        "acknowledge",
				Description: "Acknowledge alarms (up to 500); already acknowledged alarms are skipped",
				ToolName:    "UteamupScadaLogAlarmAcknowledge",
				HTTPMethod:  "POST",
				RESTPath:    "alarms/acknowledge",
				Flags: []FlagDef{
					{Name: "alarm-guids", BodyName: "alarmGuids", Description: "Alarm GUIDs — repeatable or comma-separated", Required: true, Type: "stringSlice"},
				},
			},
			{
				Name:        "tags",
				Description: "List SCADA tags with their industry code and alarm and trip limits",
				ToolName:    "UteamupScadaLogTagList",
				HTTPMethod:  "GET",
				RESTPath:    "tags",
			},
			{
				Name:        "tag-import",
				Description: "Import or update tags from a CSV (KKS;PIN;Label;Trip minmin;Alarm min;Normal;Alarm max;time delay;Trip maxmax;range;unit;sheet)",
				ToolName:    "UteamupScadaLogTagImport",
				HTTPMethod:  "POST",
				RESTPath:    "tags/import",
				Flags: []FlagDef{
					{Name: "file", Short: "f", BodyName: "file", Description: "Path to the tag CSV", Required: true, Type: "string", UploadFile: true},
				},
			},
			{
				Name:        "tag-update",
				Description: "Replace a SCADA tag; send every field you want to keep",
				ToolName:    "UteamupScadaLogTagUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "tags/{tagGuid}",
				Args:        []ArgDef{{Name: "tagGuid", Description: "SCADA tag GUID", Required: true, Type: "uuid"}},
				Flags: []FlagDef{
					{Name: "tag", BodyName: "tag", Description: "Tag as written in SCADA, for example MAV10CP001", Required: true, Type: "string"},
					{Name: "code-guid", BodyName: "codeGuid", Description: "Industry code GUID the tag measures", Type: "uuid"},
					{Name: "pin", BodyName: "pin", Description: "PIN, up to 10 characters", Type: "string"},
					{Name: "label", BodyName: "label", Description: "Label, up to 200 characters", Type: "string"},
					{Name: "unit", BodyName: "unit", Description: "Unit, for example bar or °C", Type: "string"},
					{Name: "pressure-basis", BodyName: "pressureBasis", Description: "Pressure basis: none, gauge or absolute", Type: "string", AllowedValues: []string{"none", "gauge", "absolute"}},
					{Name: "range-low", BodyName: "rangeLow", Description: "Low end of the measuring range", Type: "decimal"},
					{Name: "range-high", BodyName: "rangeHigh", Description: "High end of the measuring range", Type: "decimal"},
					{Name: "trip-min-min", BodyName: "tripMinMin", Description: "Trip limit low-low", Type: "decimal"},
					{Name: "alarm-min", BodyName: "alarmMin", Description: "Alarm limit low", Type: "decimal"},
					{Name: "normal", BodyName: "normal", Description: "Normal value", Type: "decimal"},
					{Name: "alarm-max", BodyName: "alarmMax", Description: "Alarm limit high", Type: "decimal"},
					{Name: "trip-max-max", BodyName: "tripMaxMax", Description: "Trip limit high-high", Type: "decimal"},
					{Name: "time-delay-seconds", BodyName: "timeDelaySeconds", Description: "Alarm time delay in seconds", Type: "int"},
					{Name: "plc-address", BodyName: "plcAddress", Description: "PLC address, up to 50 characters", Type: "string"},
					{Name: "sheet-reference", BodyName: "sheetReference", Description: "Drawing sheet reference, up to 50 characters", Type: "string"},
				},
			},
		},
	})
}
