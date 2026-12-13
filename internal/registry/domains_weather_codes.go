package registry

// Weather on industry codes: a code gets a point, a corridor or a location plus wind, gust and
// icing limits, and the weather routes report current weather, a Go/Caution/No-Go work window
// and nearby earthquakes for it. Needs the "Weather Monitoring" and "Industrial Coding" features.

func weatherCodeArg() []ArgDef {
	return []ArgDef{{Name: "codeGuid", Description: "Industry code GUID", Required: true, Type: "non-empty-uuid"}}
}

func weatherCodeActions() []Action {
	return []Action{
		{
			Name:        "codes",
			Description: "Current weather, icing risk and Go/No-Go at every located industry code (at most 100)",
			ToolName:    "UteamupWeatherCodes",
			HTTPMethod:  "GET",
			RESTPath:    "codes",
		},
		{
			Name:        "code-window",
			Description: "Go/Caution/No-Go for work on a code (default the next 24 hours, within the next 72 hours)",
			ToolName:    "UteamupWeatherCodeWindow",
			HTTPMethod:  "GET",
			RESTPath:    "codes/{codeGuid}/window",
			Args:        weatherCodeArg(),
			Flags: []FlagDef{
				{Name: "from", QueryName: "from", Description: "Window start (ISO 8601, UTC); default now", Type: "string"},
				{Name: "to", QueryName: "to", Description: "Window end (ISO 8601, UTC); default 24 hours after the start", Type: "string"},
			},
		},
		{
			Name:        "code-seismic",
			Description: "Earthquakes near a code's point or corridor (days 1-30, radius 5-300 km)",
			ToolName:    "UteamupWeatherCodeSeismic",
			HTTPMethod:  "GET",
			RESTPath:    "codes/{codeGuid}/seismic",
			Args:        weatherCodeArg(),
			Flags: []FlagDef{
				{Name: "days", QueryName: "days", Description: "Lookback days, 1-30", Default: 7, Type: "int"},
				{Name: "radius-km", QueryName: "radiusKm", Description: "Radius in kilometres, 5-300", Default: 50, Type: "int"},
			},
		},
		{
			Name:        "code-geo",
			Description: "Get a code's geo reference and weather limits",
			ToolName:    "UteamupWeatherCodeGeoGet",
			HTTPMethod:  "GET",
			RESTPath:    "codes/{codeGuid}/geo",
			Args:        weatherCodeArg(),
		},
		{
			Name:        "code-geo-set",
			Description: "Set a code's point, corridor or location and its wind, gust and icing limits (replaces the reference)",
			ToolName:    "UteamupWeatherCodeGeoSet",
			HTTPMethod:  "PUT",
			RESTPath:    "codes/{codeGuid}/geo",
			Args:        weatherCodeArg(),
			Flags: []FlagDef{
				{Name: "latitude", BodyName: "latitude", Description: "Latitude in decimal degrees (with --longitude)", Type: "float"},
				{Name: "longitude", BodyName: "longitude", Description: "Longitude in decimal degrees (with --latitude)", Type: "float"},
				{Name: "corridor-file", BodyName: "corridor", Description: "GeoJSON LineString or Feature file, 2-500 [lon,lat] vertices", Type: "string", JSONFile: true},
				{Name: "location-guid", BodyName: "locationGuid", Description: "Location GUID whose coordinates the code uses", Type: "non-empty-uuid"},
				{Name: "max-wind-ms", BodyName: "maxWindMs", Description: "Wind limit in m/s, 0-100", Type: "float"},
				{Name: "max-gust-ms", BodyName: "maxGustMs", Description: "Gust limit in m/s, 0-150", Type: "float"},
				{Name: "icing-sensitive", BodyName: "icingSensitive", Description: "Icing makes work on the code unsafe", Type: "bool"},
			},
		},
		{
			Name:        "code-geo-clear",
			Description: "Remove a code's geo reference (the code itself stays)",
			ToolName:    "UteamupWeatherCodeGeoClear",
			HTTPMethod:  "DELETE",
			RESTPath:    "codes/{codeGuid}/geo",
			Args:        weatherCodeArg(),
		},
	}
}
