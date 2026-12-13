package registry

// 3D environments and 4D snapshots: scenes (geothermal field, plant, building, pipeline,
// warehouse) with geometry layers, wells (borehole profiles) and their trajectories, live
// signal bindings to digital twin anchors, and well-state snapshots that can be generated
// from live values and compared. Needs the "3D Environment" feature; generate also needs
// "3D Model Generation" and "IoT Integration". Scenes are archived, never deleted.

var environment3DLayerKinds = []string{
	"terrain", "wellPaths", "surface", "fractures", "seismicity",
	"pipeNetwork", "spaces", "equipment", "model", "heatmap",
}

var environment3DSignalMetrics = []string{
	"wellheadPressure", "wellheadTemperature", "flowRate", "bottomholeTemperature", "bottomholePressure",
}

func environment3DSceneArg() ArgDef {
	return ArgDef{Name: "sceneGuid", Description: "Scene GUID", Required: true, Type: "uuid"}
}

func environment3DSceneArgs() []ArgDef {
	return []ArgDef{environment3DSceneArg()}
}

func environment3DLayerArgs() []ArgDef {
	return []ArgDef{environment3DSceneArg(), {Name: "layerGuid", Description: "Layer GUID", Required: true, Type: "uuid"}}
}

func environment3DBindingArgs() []ArgDef {
	return []ArgDef{environment3DSceneArg(), {Name: "bindingGuid", Description: "Binding GUID", Required: true, Type: "uuid"}}
}

func environment3DSceneFlags() []FlagDef {
	return []FlagDef{
		{Name: "name", BodyName: "name", Description: "Scene name, up to 150 characters (unique among unarchived scenes)", Required: true, Type: "string"},
		{Name: "template-key", BodyName: "templateKey", Description: "Template offered to the tenant: geothermal, plant, building, pipeline or warehouse", Required: true, Type: "string",
			AllowedValues: []string{"geothermal", "plant", "building", "pipeline", "warehouse"}},
		{Name: "description", BodyName: "description", Description: "Description, up to 1000 characters", Type: "string"},
		{Name: "coordinate-reference", BodyName: "coordinateReference", Description: "Coordinate reference, for example EPSG:3057 (up to 40 characters)", Type: "string"},
		{Name: "origin-x", BodyName: "originX", Description: "Origin X in map coordinates; the viewer subtracts it", Type: "decimal"},
		{Name: "origin-y", BodyName: "originY", Description: "Origin Y in map coordinates", Type: "decimal"},
		{Name: "origin-z", BodyName: "originZ", Description: "Origin elevation in metres", Type: "decimal"},
		{Name: "code-guid", BodyName: "codeGuid", Description: "Industry code GUID (needs Industrial Coding and Coding.Read)", Type: "uuid"},
		{Name: "digital-twin-guid", BodyName: "digitalTwinGuid", Description: "Digital twin GUID of the scene", Type: "uuid"},
	}
}

func environment3DLayerFlags() []FlagDef {
	return []FlagDef{
		{Name: "kind", BodyName: "kind", Description: "terrain, wellPaths, surface, fractures, seismicity, pipeNetwork, spaces, equipment, model or heatmap", Required: true, Type: "string",
			AllowedValues: environment3DLayerKinds},
		{Name: "name", BodyName: "name", Description: "Layer name, up to 150 characters", Required: true, Type: "string"},
		{Name: "is-visible", BodyName: "isVisible", Description: "Show the layer (default true)", Type: "bool"},
		{Name: "is-confidential", BodyName: "isConfidential", Description: "Withhold the geometry from callers without DigitalTwin.Update", Type: "bool"},
		{Name: "display-order", BodyName: "displayOrder", Description: "Display order, 0-1000", Type: "int"},
		{Name: "uncertainty-m", BodyName: "uncertaintyM", Description: "Position uncertainty in metres", Type: "decimal"},
		{Name: "color-hex", BodyName: "colorHex", Description: "Colour, #RRGGBB or #RRGGBBAA", Type: "string"},
		{Name: "geometry-json", BodyName: "geometryJson", Description: "Geometry as a JSON string: grid, lines, points or mesh (max 3 MB); on update omit to keep, \"\" to clear. Use layers-import for files", Type: "string"},
		{Name: "model3d-guid", BodyName: "model3DGuid", Description: "3D model GUID for a model layer", Type: "uuid"},
		{Name: "code-guid", BodyName: "codeGuid", Description: "Industry code GUID (needs Industrial Coding and Coding.Read)", Type: "uuid"},
		{Name: "source", BodyName: "source", Description: "Source of the data, up to 200 characters", Type: "string"},
	}
}

func environment3DBindingFlags() []FlagDef {
	return []FlagDef{
		{Name: "metric", BodyName: "metric", Description: "wellheadPressure, wellheadTemperature, flowRate, bottomholeTemperature or bottomholePressure", Required: true, Type: "string",
			AllowedValues: environment3DSignalMetrics},
		{Name: "anchor-guid", BodyName: "anchorGuid", Description: "Digital twin anchor GUID that carries the live value", Required: true, Type: "uuid"},
		{Name: "borehole-profile-guid", BodyName: "boreholeProfileGuid", Description: "Well of the scene; omit for a scene-wide binding", Type: "uuid"},
		{Name: "code-guid", BodyName: "codeGuid", Description: "Industry code GUID (needs Industrial Coding and Coding.Read)", Type: "uuid"},
	}
}

func environment3DCollarImportFlags(part, columns string) []FlagDef {
	return []FlagDef{
		{Name: "file", Short: "f", BodyName: part, Description: "Path to the CSV (max 5 MB, 20 000 rows, 500 wells): " + columns, Required: true, Type: "string", UploadFile: true},
		{Name: "coordinate-reference", BodyName: "coordinateReference", Description: "Coordinate reference of the file, for example EPSG:3057", Type: "string"},
	}
}

func init() {
	Register(&Domain{
		Name:        "environment3d",
		Aliases:     []string{"environment-3d", "env3d"},
		Description: "Manage 3D environment scenes, layers, wells and signal bindings, and generate and compare 4D snapshots",
		APIPath:     "/api/environment3d",
		Actions: []Action{
			{
				Name:        "availability",
				Description: "Show whether 3D environments and generation are available, with the templates offered to the tenant",
				ToolName:    "UteamupEnvironment3DAvailability",
				HTTPMethod:  "GET",
				RESTPath:    "availability",
			},
			{
				Name:        "scenes-list",
				Description: "List scenes (at most 500); archived ones need --include-archived",
				ToolName:    "UteamupEnvironment3DSceneList",
				HTTPMethod:  "GET",
				RESTPath:    "scenes",
				Flags: []FlagDef{
					{Name: "include-archived", QueryName: "includeArchived", Description: "Include archived scenes", Type: "bool"},
				},
			},
			{
				Name:        "scenes-get",
				Description: "Get a scene with its layers (no geometry), wells and bindings",
				ToolName:    "UteamupEnvironment3DSceneGet",
				HTTPMethod:  "GET",
				RESTPath:    "scenes/{sceneGuid}",
				Args:        environment3DSceneArgs(),
			},
			{
				Name:        "scenes-by-code",
				Description: "List scenes in use that reference an industry code on the scene, a layer or a signal binding (at most 500, by name); needs Industrial Coding and Coding.Read",
				ToolName:    "uteamup_environment3d_scene_list_by_code",
				HTTPMethod:  "GET",
				RESTPath:    "scenes/bycode/{codeGuid}",
				Flags: []FlagDef{
					{Name: "code-guid", Description: "Industry code GUID", Required: true, Type: "non-empty-uuid"},
				},
			},
			{
				Name:        "scenes-create",
				Description: "Create a scene with the template's starting layers",
				ToolName:    "UteamupEnvironment3DSceneCreate",
				HTTPMethod:  "POST",
				RESTPath:    "scenes",
				Flags:       environment3DSceneFlags(),
			},
			{
				Name:        "scenes-update",
				Description: "Replace a scene's settings; send every field you want to keep",
				ToolName:    "UteamupEnvironment3DSceneUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "scenes/{sceneGuid}",
				Args:        environment3DSceneArgs(),
				Flags:       environment3DSceneFlags(),
			},
			{
				Name:        "scenes-archive",
				Description: "Archive a scene (hidden from lists, restorable)",
				ToolName:    "UteamupEnvironment3DSceneArchive",
				HTTPMethod:  "POST",
				RESTPath:    "scenes/{sceneGuid}/archive",
				Args:        environment3DSceneArgs(),
			},
			{
				Name:        "scenes-restore",
				Description: "Restore an archived scene (409 when its name is in use)",
				ToolName:    "UteamupEnvironment3DSceneRestore",
				HTTPMethod:  "POST",
				RESTPath:    "scenes/{sceneGuid}/restore",
				Args:        environment3DSceneArgs(),
			},
			{
				Name:        "layers-get",
				Description: "Get one layer with its geometry; scenes-get lists every layer of a scene",
				ToolName:    "UteamupEnvironment3DLayerGet",
				HTTPMethod:  "GET",
				RESTPath:    "scenes/{sceneGuid}/layers/{layerGuid}",
				Args:        environment3DLayerArgs(),
			},
			{
				Name:        "layers-add",
				Description: "Add a layer to a scene (at most 50 per scene)",
				ToolName:    "UteamupEnvironment3DLayerAdd",
				HTTPMethod:  "POST",
				RESTPath:    "scenes/{sceneGuid}/layers",
				Args:        environment3DSceneArgs(),
				Flags:       environment3DLayerFlags(),
			},
			{
				Name:        "layers-update",
				Description: "Replace a layer; omit --geometry-json to keep the geometry",
				ToolName:    "UteamupEnvironment3DLayerUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "scenes/{sceneGuid}/layers/{layerGuid}",
				Args:        environment3DLayerArgs(),
				Flags:       environment3DLayerFlags(),
			},
			{
				Name:        "layers-remove",
				Description: "Remove a layer from a scene",
				ToolName:    "UteamupEnvironment3DLayerRemove",
				HTTPMethod:  "DELETE",
				RESTPath:    "scenes/{sceneGuid}/layers/{layerGuid}",
				Args:        environment3DLayerArgs(),
			},
			{
				Name:        "layers-import",
				Description: "Import a layer from a file (max 16 MB): .asc grid becomes terrain, lines fractures, points seismicity",
				ToolName:    "UteamupEnvironment3DLayerImport",
				HTTPMethod:  "POST",
				RESTPath:    "scenes/{sceneGuid}/layers/import",
				FormBody:    true,
				Args:        environment3DSceneArgs(),
				Flags: []FlagDef{
					{Name: "file", Short: "f", BodyName: "file", Description: "Path to the layer file (.asc grid, or CSV lines or points)", Required: true, Type: "string", UploadFile: true},
					{Name: "kind", BodyName: "kind", Description: "Layer kind instead of the default for the file; model is refused", Type: "string",
						AllowedValues: environment3DLayerKinds},
					{Name: "name", BodyName: "name", Description: "Layer name; defaults to the file name", Type: "string"},
					{Name: "is-confidential", BodyName: "isConfidential", Description: "Withhold the geometry from callers without DigitalTwin.Update", Type: "bool"},
					{Name: "color-hex", BodyName: "colorHex", Description: "Colour, #RRGGBB or #RRGGBBAA", Type: "string"},
					{Name: "uncertainty-m", BodyName: "uncertaintyM", Description: "Position uncertainty in metres", Type: "decimal"},
				},
			},
			{
				Name:        "wells-set",
				Description: "Replace the scene's wells with these borehole profiles (at most 100); none clears them",
				ToolName:    "UteamupEnvironment3DWellsSet",
				HTTPMethod:  "PUT",
				RESTPath:    "scenes/{sceneGuid}/wells",
				Args:        environment3DSceneArgs(),
				Flags: []FlagDef{
					{Name: "borehole-profile-guids", BodyName: "boreholeProfileGuids", Description: "Borehole profile GUIDs, repeatable or comma-separated", Type: "stringSlice", Default: []string{}},
				},
			},
			{
				Name:        "trajectories",
				Description: "Get each well's trajectory (minimum curvature; vertical to total depth without survey stations)",
				ToolName:    "UteamupEnvironment3DTrajectories",
				HTTPMethod:  "GET",
				RESTPath:    "scenes/{sceneGuid}/trajectories",
				Args:        environment3DSceneArgs(),
			},
			{
				Name:        "bindings-list",
				Description: "List the scene's live signal bindings",
				ToolName:    "UteamupEnvironment3DBindingList",
				HTTPMethod:  "GET",
				RESTPath:    "scenes/{sceneGuid}/bindings",
				Args:        environment3DSceneArgs(),
			},
			{
				Name:        "bindings-add",
				Description: "Bind a well metric to a digital twin anchor (one per well and metric, at most 200 per scene)",
				ToolName:    "UteamupEnvironment3DBindingAdd",
				HTTPMethod:  "POST",
				RESTPath:    "scenes/{sceneGuid}/bindings",
				Args:        environment3DSceneArgs(),
				Flags:       environment3DBindingFlags(),
			},
			{
				Name:        "bindings-update",
				Description: "Replace a binding",
				ToolName:    "UteamupEnvironment3DBindingUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "scenes/{sceneGuid}/bindings/{bindingGuid}",
				Args:        environment3DBindingArgs(),
				Flags:       environment3DBindingFlags(),
			},
			{
				Name:        "bindings-remove",
				Description: "Remove a binding",
				ToolName:    "UteamupEnvironment3DBindingRemove",
				HTTPMethod:  "DELETE",
				RESTPath:    "scenes/{sceneGuid}/bindings/{bindingGuid}",
				Args:        environment3DBindingArgs(),
			},
			{
				Name:        "generate",
				Description: "Generate a 4D snapshot of the wells from live signals and depth logs",
				ToolName:    "UteamupEnvironment3DSnapshotGenerate",
				HTTPMethod:  "POST",
				RESTPath:    "scenes/{sceneGuid}/generate",
				Args:        environment3DSceneArgs(),
				Flags: []FlagDef{
					{Name: "label", BodyName: "label", Description: "Label, up to 150 characters (default 'Generated <date> UTC')", Type: "string"},
					{Name: "event-label", BodyName: "eventLabel", Description: "What happened, for example 'After stimulation' (up to 150 characters)", Type: "string"},
					{Name: "notes", BodyName: "notes", Description: "Notes, up to 2000 characters", Type: "string"},
				},
			},
			{
				Name:        "snapshots-list",
				Description: "List the scene's 4D snapshots, newest first (at most 500)",
				ToolName:    "UteamupEnvironment3DSnapshotList",
				HTTPMethod:  "GET",
				RESTPath:    "scenes/{sceneGuid}/snapshots",
				Args:        environment3DSceneArgs(),
			},
			{
				Name:        "snapshots-get",
				Description: "Get a snapshot with each well's metrics, provenance and depth profile",
				ToolName:    "UteamupEnvironment3DSnapshotGet",
				HTTPMethod:  "GET",
				RESTPath:    "scenes/{sceneGuid}/snapshots/{snapshotGuid}",
				Args: []ArgDef{
					environment3DSceneArg(),
					{Name: "snapshotGuid", Description: "Snapshot GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "snapshots-create",
				Description: "Record a manual or imported snapshot of the wells",
				ToolName:    "UteamupEnvironment3DSnapshotCreate",
				HTTPMethod:  "POST",
				RESTPath:    "scenes/{sceneGuid}/snapshots",
				Args:        environment3DSceneArgs(),
				Flags: []FlagDef{
					{Name: "label", BodyName: "label", Description: "Label, up to 150 characters", Required: true, Type: "string"},
					{Name: "taken-at", BodyName: "takenAt", Description: "When the state was observed (ISO 8601, not in the future); defaults to now", Type: "string"},
					{Name: "event-label", BodyName: "eventLabel", Description: "What happened, up to 150 characters", Type: "string"},
					{Name: "notes", BodyName: "notes", Description: "Notes, up to 2000 characters", Type: "string"},
					{Name: "source", BodyName: "source", Description: "manual (default) or import", Type: "string", AllowedValues: []string{"manual", "import"}},
					{Name: "wells-file", BodyName: "wells", Description: "JSON file with the wells (at most 100): [{\"boreholeProfileGuid\": \"...\", \"boilingDepthMd\": 850, \"maxTemperatureC\": 301.4, \"maxTemperatureDepthMd\": 2100, \"wellheadPressureBar\": 18.2, \"steamCushionDepthMd\": 320}]", Type: "string", JSONFile: true},
				},
			},
			{
				Name:        "compare",
				Description: "Compare two snapshots well by well: A, B and B minus A",
				ToolName:    "UteamupEnvironment3DSnapshotCompare",
				HTTPMethod:  "GET",
				RESTPath:    "scenes/{sceneGuid}/compare",
				Args:        environment3DSceneArgs(),
				Flags: []FlagDef{
					{Name: "a", QueryName: "a", Description: "Earlier snapshot GUID (A)", Required: true, Type: "uuid"},
					{Name: "b", QueryName: "b", Description: "Later snapshot GUID (B)", Required: true, Type: "uuid"},
				},
			},
			{
				Name:        "collars-import",
				Description: "Set well collars from a collar CSV; wells are matched to borehole profiles by name",
				ToolName:    "UteamupEnvironment3DCollarImport",
				HTTPMethod:  "POST",
				RESTPath:    "boreholes/collars/import",
				FormBody:    true,
				Flags:       environment3DCollarImportFlags("collar", "WELL ID,X,Y,Z,Max Depth"),
			},
			{
				Name:        "paths-import",
				Description: "Replace well survey stations from a path CSV; wells are matched to borehole profiles by name",
				ToolName:    "UteamupEnvironment3DCollarImport",
				HTTPMethod:  "POST",
				RESTPath:    "boreholes/collars/import",
				FormBody:    true,
				Flags:       environment3DCollarImportFlags("path", "WELL ID, depth/MD/Max Depth, Inclination or Dip, Az"),
			},
		},
	})
}
