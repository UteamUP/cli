package registry

// itPackActions mirrors ITMonitoringPackController. Limits differ per check and are listed by the
// API, so only the bounds that the contract fixes for every check are repeated here.
func itPackActions() []Action {
	pack := []ArgDef{{Name: "pack-guid", BodyName: "packGuid", Description: "Pack GUID from pack list", Type: "non-empty-uuid", Required: true}}
	return []Action{
		{
			Group:           "pack",
			Name:            "list",
			Description:     "List IT monitoring packs, whether each is on, and its checks with limits and data status (use -o json to see check GUIDs)",
			ToolName:        "UteamupITManagementPackList",
			HTTPMethod:      "GET",
			RESTPath:        "packs",
			RejectExtraArgs: true,
		},
		{
			Group:           "pack",
			Name:            "enable",
			Description:     "Turn an IT monitoring pack on, or off with --enabled=false; its limits are kept",
			ToolName:        "UteamupITManagementPackEnable",
			HTTPMethod:      "PUT",
			RESTPath:        "packs/{packGuid}/enable",
			Args:            pack,
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "enabled", Description: "Whether the pack is on; write --enabled=false to turn it off", Type: "bool", Default: true},
			},
		},
		{
			Group:           "pack",
			Name:            "test",
			Description:     "Estimate how often a pack would have notified you in the last 7 days; sends and changes nothing. Incomplete when limited or missingData is true",
			ToolName:        "UteamupITManagementPackTest",
			HTTPMethod:      "POST",
			RESTPath:        "packs/{packGuid}/test",
			Args:            pack,
			RejectExtraArgs: true,
		},
		{
			Group:           "pack",
			Name:            "set",
			Description:     "Set the limit of one check in an IT monitoring pack; pack list -o json shows its unit, minimum and maximum",
			ToolName:        "UteamupITManagementPackSet",
			HTTPMethod:      "PUT",
			RESTPath:        "packs/{packGuid}/set",
			Args:            pack,
			RejectExtraArgs: true,
			Flags: []FlagDef{
				{Name: "check-guid", BodyName: "checkGuid", Description: "Check GUID from pack list -o json", Type: "non-empty-uuid", Required: true},
				{Name: "threshold", Description: "Whole number in the check's own unit (minutes, count, percent or days)", Type: "int", Required: true, MinValue: 1},
				{Name: "free-gib", BodyName: "freeGiB", Description: "Disk check only: free space limit in GiB (1-1024, default: unchanged)", Type: "int", MinValue: 1, MaxValue: 1024},
			},
		},
	}
}
