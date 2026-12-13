package registry

// Plant grid state and the KKS work-risk matrix: plants with their code roots, network
// elements that can be in or out, state rules that turn out elements into a grid mode,
// risk-class letter rules, per-code overrides and the mode × class tone matrix. Needs the
// "Power Grid Operations" feature on an EnergyPower tenant. Plants and elements are
// archived, never deleted; rules and overrides are config lines and can be removed.

var gridModes = []string{"weakened", "island", "offgrid"}
var gridRiskClasses = []string{"plant", "unit", "mishap", "none"}

func gridDateFlag() FlagDef {
	return FlagDef{Name: "date", QueryName: "date", Description: "Date (YYYY-MM-DD); defaults to today", Type: "string"}
}

func gridPlantArg() []ArgDef {
	return []ArgDef{{Name: "plantGuid", Description: "Grid plant GUID", Required: true, Type: "uuid"}}
}

func gridElementArg() []ArgDef {
	return []ArgDef{{Name: "elementGuid", Description: "Grid network element GUID", Required: true, Type: "uuid"}}
}

func gridPlantFlags() []FlagDef {
	return []FlagDef{
		{Name: "name", BodyName: "name", Description: "Plant name, up to 100 characters", Required: true, Type: "string"},
		{Name: "short-code", BodyName: "shortCode", Description: "Short code, for example FOL (unique among unarchived plants, up to 10 characters)", Required: true, Type: "string"},
		{Name: "root-code-guids", BodyName: "rootCodeGuids", Description: "Industry code GUIDs whose subtrees belong to the plant — repeatable or comma-separated", Type: "stringSlice"},
	}
}

func gridElementFlags() []FlagDef {
	return []FlagDef{
		{Name: "name", BodyName: "name", Description: "Element name, up to 150 characters", Required: true, Type: "string"},
		{Name: "short-code", BodyName: "shortCode", Description: "Short code (unique among unarchived elements, up to 20 characters)", Required: true, Type: "string"},
		{Name: "kind", BodyName: "kind", Description: "line, load, transformer or other", Required: true, Type: "string",
			AllowedValues: []string{"line", "load", "transformer", "other"}},
		{Name: "voltage-kv", BodyName: "voltageKv", Description: "Voltage in kV, for example 132", Type: "int"},
		{Name: "operator-name", BodyName: "operatorName", Description: "Operator, for example Landsnet (up to 100 characters)", Type: "string"},
		{Name: "asset-guid", BodyName: "assetGuid", Description: "Linked asset GUID; the element is out while the asset is offline or under maintenance", Type: "uuid"},
		{Name: "shared-line-guid", BodyName: "sharedLineGuid", Description: "Grid coordination line GUID this element mirrors", Type: "uuid"},
	}
}

func gridRuleFlags() []FlagDef {
	return []FlagDef{
		{Name: "plant-guid", BodyName: "plantGuid", Description: "Grid plant GUID", Required: true, Type: "uuid"},
		{Name: "mode", BodyName: "mode", Description: "Mode when every listed element is out: weakened, island or offgrid", Required: true, Type: "string", AllowedValues: gridModes},
		{Name: "element-guids", BodyName: "elementGuids", Description: "Element GUIDs that must all be out — repeatable or comma-separated", Required: true, Type: "stringSlice"},
		{Name: "note", BodyName: "note", Description: "Note, up to 300 characters", Type: "string"},
	}
}

func init() {
	Register(&Domain{
		Name:        "grid-state",
		Aliases:     []string{"gridstate"},
		Description: "Read plant grid modes and work-risk tones, and manage plants, elements, state rules and the risk matrix",
		APIPath:     "/api/gridstate",
		Actions: []Action{
			{
				Name:        "availability",
				Description: "Show whether power grid operations are eligible, enabled and available for the tenant",
				ToolName:    "UteamupGridStateAvailability",
				HTTPMethod:  "GET",
				RESTPath:    "availability",
			},
			{
				Name:              "get",
				Description:       "Get every plant's grid mode for a date, with the out elements and why they are out",
				ToolName:          "UteamupGridStateGet",
				HTTPMethod:        "GET",
				UseDomainBasePath: true,
				Flags:             []FlagDef{gridDateFlag()},
			},
			{
				Name:        "codes",
				Description: "Get a plant's code tree with risk class, inheritance and work tone for a date",
				ToolName:    "UteamupGridStateCodes",
				HTTPMethod:  "GET",
				RESTPath:    "codes",
				Flags: []FlagDef{
					{Name: "plant-guid", QueryName: "plantGuid", Description: "Grid plant GUID", Required: true, Type: "uuid"},
					gridDateFlag(),
				},
			},
			{
				Name:        "workorders",
				Description: "List open coded work orders with their work tone and the reason for it",
				ToolName:    "UteamupGridStateWorkorders",
				HTTPMethod:  "GET",
				RESTPath:    "workorders",
				Flags: []FlagDef{
					gridDateFlag(),
					{Name: "plant-guid", QueryName: "plantGuid", Description: "Only work orders on this plant", Type: "uuid"},
				},
			},
			{
				Name:        "verdict",
				Description: "Get the plant mode, risk class and work tone for one industry code on a date",
				ToolName:    "UteamupGridStateVerdict",
				HTTPMethod:  "GET",
				RESTPath:    "verdict",
				Flags: []FlagDef{
					{Name: "code-guid", QueryName: "codeGuid", Description: "Industry code GUID", Required: true, Type: "non-empty-uuid"},
					gridDateFlag(),
				},
			},
			{
				Name:        "workorder-verdicts",
				Description: "Get the work tone for up to 200 work orders, from each work order's code or first linked asset's code",
				ToolName:    "UteamupGridStateWorkorderVerdicts",
				HTTPMethod:  "POST",
				RESTPath:    "workorders/verdicts",
				Flags: []FlagDef{
					{Name: "workorder-guids", BodyName: "workorderGuids", Description: "Work order GUIDs — repeatable or comma-separated, at most 200", Required: true, Type: "stringSlice", MaxItems: 200},
					{Name: "date", BodyName: "date", Description: "Date (YYYY-MM-DD); defaults to today", Type: "string"},
				},
			},
			{
				Name:        "plants-list",
				Description: "List grid plants with their code roots",
				ToolName:    "UteamupGridStatePlantList",
				HTTPMethod:  "GET",
				RESTPath:    "plants",
				Flags: []FlagDef{
					{Name: "include-archived", QueryName: "includeArchived", Description: "Include archived plants", Type: "bool"},
				},
			},
			{
				Name:        "plants-create",
				Description: "Create a grid plant",
				ToolName:    "UteamupGridStatePlantCreate",
				HTTPMethod:  "POST",
				RESTPath:    "plants",
				Flags:       gridPlantFlags(),
			},
			{
				Name:        "plants-update",
				Description: "Replace a grid plant; send every field you want to keep, including the code roots",
				ToolName:    "UteamupGridStatePlantUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "plants/{plantGuid}",
				Args:        gridPlantArg(),
				Flags:       gridPlantFlags(),
			},
			{
				Name:        "plants-archive",
				Description: "Archive a grid plant (hidden, restorable)",
				ToolName:    "UteamupGridStatePlantArchive",
				HTTPMethod:  "POST",
				RESTPath:    "plants/{plantGuid}/archive",
				Args:        gridPlantArg(),
			},
			{
				Name:        "plants-restore",
				Description: "Restore an archived grid plant",
				ToolName:    "UteamupGridStatePlantRestore",
				HTTPMethod:  "POST",
				RESTPath:    "plants/{plantGuid}/restore",
				Args:        gridPlantArg(),
			},
			{
				Name:        "elements-list",
				Description: "List network elements with whether each is out and why",
				ToolName:    "UteamupGridStateElementList",
				HTTPMethod:  "GET",
				RESTPath:    "elements",
				Flags: []FlagDef{
					{Name: "include-archived", QueryName: "includeArchived", Description: "Include archived elements", Type: "bool"},
				},
			},
			{
				Name:        "elements-create",
				Description: "Create a network element",
				ToolName:    "UteamupGridStateElementCreate",
				HTTPMethod:  "POST",
				RESTPath:    "elements",
				Flags:       gridElementFlags(),
			},
			{
				Name:        "elements-update",
				Description: "Replace a network element; send every field you want to keep",
				ToolName:    "UteamupGridStateElementUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "elements/{elementGuid}",
				Args:        gridElementArg(),
				Flags:       gridElementFlags(),
			},
			{
				Name:        "elements-archive",
				Description: "Archive a network element (hidden, restorable)",
				ToolName:    "UteamupGridStateElementArchive",
				HTTPMethod:  "POST",
				RESTPath:    "elements/{elementGuid}/archive",
				Args:        gridElementArg(),
			},
			{
				Name:        "elements-restore",
				Description: "Restore an archived network element",
				ToolName:    "UteamupGridStateElementRestore",
				HTTPMethod:  "POST",
				RESTPath:    "elements/{elementGuid}/restore",
				Args:        gridElementArg(),
			},
			{
				Name:        "elements-set-out",
				Description: "Mark a network element manually out of service, or back in",
				ToolName:    "UteamupGridStateElementSetOut",
				HTTPMethod:  "POST",
				RESTPath:    "elements/{elementGuid}/out",
				Args:        gridElementArg(),
				Flags: []FlagDef{
					{Name: "is-out", BodyName: "isOut", Description: "true to take the element out, false to put it back in", Required: true, Type: "bool"},
					{Name: "note", BodyName: "note", Description: "Why, up to 500 characters", Type: "string"},
				},
			},
			{
				Name:        "rules-list",
				Description: "List grid state rules: which out elements put a plant in which mode",
				ToolName:    "UteamupGridStateRuleList",
				HTTPMethod:  "GET",
				RESTPath:    "rules",
			},
			{
				Name:        "rules-create",
				Description: "Create a grid state rule",
				ToolName:    "UteamupGridStateRuleCreate",
				HTTPMethod:  "POST",
				RESTPath:    "rules",
				Flags:       gridRuleFlags(),
			},
			{
				Name:        "rules-update",
				Description: "Replace a grid state rule",
				ToolName:    "UteamupGridStateRuleUpdate",
				HTTPMethod:  "PUT",
				RESTPath:    "rules/{ruleGuid}",
				Args:        []ArgDef{{Name: "ruleGuid", Description: "Grid state rule GUID", Required: true, Type: "uuid"}},
				Flags:       gridRuleFlags(),
			},
			{
				Name:        "rules-delete",
				Description: "Remove a grid state rule (a config line, not a record)",
				ToolName:    "UteamupGridStateRuleDelete",
				HTTPMethod:  "DELETE",
				RESTPath:    "rules/{ruleGuid}",
				Args:        []ArgDef{{Name: "ruleGuid", Description: "Grid state rule GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "risk-classes-get",
				Description: "List the risk-class letter rules",
				ToolName:    "UteamupGridStateRiskClassList",
				HTTPMethod:  "GET",
				RESTPath:    "risk-classes",
			},
			{
				Name:        "risk-classes-set",
				Description: "Replace every risk-class letter rule (max 200)",
				ToolName:    "UteamupGridStateRiskClassSet",
				HTTPMethod:  "PUT",
				RESTPath:    "risk-classes",
				Flags: []FlagDef{
					{Name: "file", Short: "f", BodyName: "rules", Description: "JSON file with the rules: [{\"letters\": \"MAV\", \"unitScope\": \"nonZero\", \"riskClass\": \"unit\"}]; unitScope is any, zero or nonZero; riskClass is plant, unit, mishap or none; [] clears them", Required: true, Type: "string", JSONFile: true},
				},
			},
			{
				Name:        "code-override-set",
				Description: "Pin one industry code to a risk class instead of the letter rules",
				ToolName:    "UteamupGridStateCodeOverrideSet",
				HTTPMethod:  "PUT",
				RESTPath:    "code-overrides/{codeGuid}",
				Args:        []ArgDef{{Name: "codeGuid", Description: "Industry code GUID", Required: true, Type: "uuid"}},
				Flags: []FlagDef{
					{Name: "risk-class", BodyName: "riskClass", Description: "plant, unit, mishap or none", Required: true, Type: "string", AllowedValues: gridRiskClasses},
				},
			},
			{
				Name:        "code-override-clear",
				Description: "Remove a code's risk-class override so the letter rules apply again",
				ToolName:    "UteamupGridStateCodeOverrideClear",
				HTTPMethod:  "DELETE",
				RESTPath:    "code-overrides/{codeGuid}",
				Args:        []ArgDef{{Name: "codeGuid", Description: "Industry code GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:        "matrix-get",
				Description: "Get the mode × risk-class tone matrix (defaults when none is stored)",
				ToolName:    "UteamupGridStateMatrixGet",
				HTTPMethod:  "GET",
				RESTPath:    "matrix",
			},
			{
				Name:        "matrix-set",
				Description: "Replace the tone matrix (16 cells: 4 modes × 4 risk classes)",
				ToolName:    "UteamupGridStateMatrixSet",
				HTTPMethod:  "PUT",
				RESTPath:    "matrix",
				Flags: []FlagDef{
					{Name: "file", Short: "f", BodyName: "cells", Description: "JSON file with the cells: [{\"mode\": \"weakened\", \"riskClass\": \"plant\", \"tone\": \"forbidden\"}]; mode is normal, weakened, island or offgrid; tone is free, plan or forbidden", Required: true, Type: "string", JSONFile: true},
				},
			},
		},
	})
}
