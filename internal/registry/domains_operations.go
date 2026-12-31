package registry

func init() {
	routeGUIDArg := []ArgDef{{
		Name:        "routeGuid",
		Description: "Public operational route GUID",
		Required:    true,
		Type:        "string",
	}}
	executionGUIDArg := []ArgDef{{
		Name:        "executionGuid",
		Description: "Public route execution GUID",
		Required:    true,
		Type:        "string",
	}}
	assetGUIDArg := []ArgDef{{
		Name:        "assetGuid",
		Description: "Public asset GUID",
		Required:    true,
		Type:        "string",
	}}

	Register(&Domain{
		Name:        "route",
		Aliases:     []string{"routes", "operational-route"},
		Description: "Manage operational routes",
		// Routes mirror OperationalRoute{,Schedule,Execution}Controller. Without APIPath the REST
		// fallback derived /api/route — no such controller, so every verb 404'd. Actions whose REST
		// adapter could not be confirmed against a real [Http*] template are MCPOnly (their governed
		// MCP tool is the working surface) rather than pointed at a guessed URL.
		APIPath: "/api/operationalroutes",
		Actions: []Action{
			{Name: "list", Description: "List operational routes", ToolName: "UteamupOperationalRouteList", HTTPMethod: "GET", Flags: append(paginationFlags(), FlagDef{Name: "is-active", BodyName: "isActive", Description: "Filter active status", Type: "bool"})},
			{Name: "get", Description: "Get an operational route by GUID", ToolName: "UteamupOperationalRouteGet", HTTPMethod: "GET", RESTPath: "by-guid/{routeGuid}", Args: routeGUIDArg},
			{Name: "archive", Description: "Archive an operational route (a route is never deleted)", ToolName: "ArchiveReferenceRecord", HTTPMethod: "POST", RESTPath: "by-guid/{routeGuid}/archive", Args: routeGUIDArg},
			{Name: "restore", Description: "Restore an archived operational route", ToolName: "RestoreReferenceRecord", HTTPMethod: "POST", RESTPath: "by-guid/{routeGuid}/restore", Args: routeGUIDArg},
			{Name: "schedules", Description: "List schedules for a route GUID", ToolName: "UteamupInspectionScheduleList", MCPOnly: true, Args: routeGUIDArg},
			{Name: "overdue", Description: "List overdue route schedules", ToolName: "UteamupInspectionScheduleGetOverdue", HTTPMethod: "GET", RESTBasePath: "/api/operationalrouteschedules", RESTPath: "overdue"},
			{Name: "executions", Description: "List route executions", ToolName: "UteamupInspectionExecutionList", HTTPMethod: "GET", RESTBasePath: "/api/operationalrouteexecutions", Flags: append(paginationFlags(), FlagDef{Name: "route-guid", BodyName: "routeGuid", Description: "Filter by public route GUID", Type: "string"})},
			{Name: "execution", Description: "Get a route execution by GUID", ToolName: "UteamupInspectionExecutionGet", HTTPMethod: "GET", RESTBasePath: "/api/operationalrouteexecutions", RESTPath: "{executionGuid}", Args: executionGUIDArg},
			{Name: "start", Description: "Start a route execution using GUID data", ToolName: "UteamupInspectionExecutionStart", HTTPMethod: "POST", RESTBasePath: "/api/operationalrouteexecutions", RESTPath: "by-guid/start", Flags: []FlagDef{jsonFlag()}},
			{Name: "complete-stop", Description: "Record passed, passedWithNotes or failed for one visit. In the JSON body, stopGuid is the operationalRouteStopGuid", ToolName: "UteamupInspectionStopComplete", HTTPMethod: "PUT", RESTBasePath: "/api/operationalrouteexecutions", RESTPath: "by-guid/stops/{stopGuid}/complete", Args: []ArgDef{
				{Name: "stopGuid", Description: "Visit GUID from stopExecutions[].guid in the current execution", Required: true, Type: "string"},
			}, Flags: []FlagDef{jsonFlag()}},
			{Name: "flag-issue", Description: "Flag an issue at a route stop GUID", ToolName: "UteamupInspectionIssueflag", HTTPMethod: "POST", RESTBasePath: "/api/operationalrouteexecutions", RESTPath: "by-guid/stops/{stopGuid}/flag-issue", Args: []ArgDef{
				{Name: "stopGuid", Description: "Visit GUID from stopExecutions[].guid in the current execution", Required: true, Type: "string"},
			}, Flags: []FlagDef{jsonFlag()}},
			{Name: "complete", Description: "Complete a route execution by GUID", ToolName: "UteamupInspectionExecutionComplete", HTTPMethod: "PUT", RESTBasePath: "/api/operationalrouteexecutions", RESTPath: "by-guid/{executionGuid}/complete", Args: executionGUIDArg},
			{Name: "abandon", Description: "Abandon a route execution by GUID", ToolName: "UteamupInspectionExecutionAbandon", HTTPMethod: "PUT", RESTBasePath: "/api/operationalrouteexecutions", RESTPath: "by-guid/{executionGuid}/abandon", Args: append(executionGUIDArg, ArgDef{
				Name: "reason", Description: "Reason for abandoning the execution", Required: true, Type: "string",
			})},
			{Name: "analytics", Description: "Get tenant route analytics", ToolName: "UteamupInspectionAnalyticsOverview", MCPOnly: true},
			{Name: "asset-health-summary", Description: "Get observed asset health and evidence coverage across the current tenant", ToolName: "UteamupInspectionAssetHealthSummary", HTTPMethod: "GET", RESTBasePath: "/api/v1/inspectionanalytics", RESTPath: "summary"},
			{Name: "anomalies", Description: "List route anomalies", ToolName: "UteamupInspectionAnomalyList", MCPOnly: true, Flags: []FlagDef{
				{Name: "route-guid", BodyName: "routeGuid", Description: "Filter by public route GUID", Type: "string"},
				{Name: "status", Description: "Filter by anomaly status", Type: "string"},
			}},
			{Name: "asset-health", Description: "Get inspection health for an asset GUID", ToolName: "UteamupInspectionAssetHealthscore", MCPOnly: true, Args: assetGUIDArg},
			{
				Name:         "optimize",
				Description:  "Get a deterministic review-only route optimization by public GUID",
				ToolName:     "UteamupOperationalRouteOptimize",
				HTTPMethod:   "GET",
				RESTBasePath: "/api/inspectionai",
				RESTPath:     "routes/by-guid/{routeGuid}/optimize",
				Args:         routeGUIDArg,
			},
		},
	})

	Register(&Domain{Name: "automation", Aliases: []string{"automations"}, Description: "Manage automations", Actions: crudActions("Automation")})
	Register(&Domain{Name: "notification", Aliases: []string{"notifications"}, Description: "Manage notifications", Actions: crudActions("Notification")})
	Register(&Domain{Name: "helpdesk", Description: "Manage helpdesk", Actions: crudActions("Helpdesk")})
	Register(&Domain{Name: "extension", Aliases: []string{"extensions"}, Description: "Manage extensions", Actions: listGetActions("Extension")})
	// Weather mirrors WeatherController (Weather.Read plus the Weather Monitoring feature). The
	// derived /api/weather base is right, but the old list/get actions resolved to /api/weather
	// and /api/weather/{id}, neither of which exists.
	Register(&Domain{
		Name:        "weather",
		Description: "Get weather for tenant locations, sea-site work windows and industry codes",
		APIPath:     "/api/weather",
		Actions: append([]Action{
			{Name: "list", Description: "Current weather for every location with coordinates", ToolName: "UteamupWeatherGetAll", HTTPMethod: "GET", RESTPath: "locations"},
			{Name: "get", Description: "Current weather for one location by GUID", ToolName: "UteamupWeatherGetForLocation", HTTPMethod: "GET", RESTPath: "locations/{locationGuid}", Args: []ArgDef{
				{Name: "locationGuid", Description: "Public location GUID", Required: true, Type: "non-empty-uuid"},
			}},
			{Name: "seismic", Description: "Nearby earthquakes and ground-motion sensor readings (days 1–30, radius 5–300 km)", ToolName: "UteamupWeatherGetSeismic", HTTPMethod: "GET", RESTPath: "locations/{locationGuid}/seismic", Args: []ArgDef{
				{Name: "locationGuid", Description: "Public location GUID", Required: true, Type: "non-empty-uuid"},
			}, Flags: []FlagDef{
				{Name: "days", Description: "Lookback days, 1–30", Type: "int", Default: 7, QueryName: "days"},
				{Name: "radius-km", Description: "Radius in kilometres, 5–300", Type: "int", Default: 50, QueryName: "radiusKm"},
			}},
			{Name: "coordinates", Description: "Current weather at a coordinate that is not a location (rounded to about 1 km)", ToolName: "UteamupWeatherGetForCoordinates", HTTPMethod: "GET", RESTPath: "coordinates", Flags: []FlagDef{
				{Name: "latitude", Description: "Latitude in decimal degrees, -90 to 90", Type: "float", Required: true, QueryName: "latitude"},
				{Name: "longitude", Description: "Longitude in decimal degrees, -180 to 180", Type: "float", Required: true, QueryName: "longitude"},
			}},
			{Name: "alerts", Description: "Active, unacknowledged severe weather alerts", ToolName: "UteamupWeatherGetAlerts", HTTPMethod: "GET", RESTPath: "alerts"},
			{Name: "windows", Description: "Next 72 hours of work windows for sites with weather limits (MET Norway, CC BY 4.0)", ToolName: "UteamupWeatherSiteWindows", HTTPMethod: "GET", RESTPath: "windows", Flags: []FlagDef{
				{Name: "location-guid", Description: "Evaluate one location by public GUID", Type: "non-empty-uuid", QueryName: "locationGuid"},
			}},
		}, weatherCodeActions()...),
	})
}
