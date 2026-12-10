package registry

var homePropertyKinds = []string{
	"home", "apartment", "summerHouse", "abroad",
	"apartmentBlock", "rowHouse", "semiDetached", "detachedHouse", "other",
}

// homePropertyFlags mirror HomePropertySaveModel; update replaces every field, so an omitted
// optional flag clears that fact.
func homePropertyFlags() []FlagDef {
	renewed := func(name, part string) FlagDef {
		return FlagDef{Name: name + "-renewed-year", BodyName: toCamelCase(name) + "RenewedYear", Description: "Year the " + part + " was last renewed", Type: "int"}
	}
	return []FlagDef{
		{Name: "name", BodyName: "name", Description: "Name of the property, e.g. Vesturberg 111 (2 to 200 characters)", Required: true, Type: "string"},
		{Name: "kind", BodyName: "kind", Description: "home, apartment, summerHouse or abroad (household); apartmentBlock, rowHouse, semiDetached or detachedHouse (association); other", Required: true, Type: "string", AllowedValues: homePropertyKinds},
		{Name: "street", BodyName: "street", Description: "Street address (at most 200 characters)", Type: "string"},
		{Name: "postal-code", BodyName: "postalCode", Description: "Postal code", Type: "string"},
		{Name: "city", BodyName: "city", Description: "Town or city", Type: "string"},
		{Name: "country", BodyName: "country", Description: "Country", Type: "string"},
		{Name: "area-sq-m", BodyName: "areaSqM", Description: "Floor area in square metres", Type: "decimal"},
		{Name: "build-year", BodyName: "buildYear", Description: "Year built", Type: "int"},
		{Name: "construction-material", BodyName: "constructionMaterial", Description: "e.g. concrete, timber", Type: "string"},
		{Name: "heating-type", BodyName: "heatingType", Description: "e.g. geothermal, electric", Type: "string"},
		renewed("roof", "roof"),
		renewed("pipes", "plumbing"),
		renewed("electrics", "wiring"),
		renewed("windows", "windows"),
		renewed("drains", "drains"),
		{Name: "has-leak-sensors", BodyName: "hasLeakSensors", Description: "Water leak sensors are installed", Type: "bool"},
		{Name: "has-smoke-detectors", BodyName: "hasSmokeDetectors", Description: "Smoke detectors are installed", Type: "bool"},
		{Name: "has-fire-extinguisher", BodyName: "hasFireExtinguisher", Description: "A fire extinguisher is at hand", Type: "bool"},
		{Name: "has-security-system", BodyName: "hasSecuritySystem", Description: "A security system is installed", Type: "bool"},
		{Name: "fire-valuation", BodyName: "fireValuation", Description: "Fire insurance valuation (brunabótamat)", Type: "decimal"},
		{Name: "notes", BodyName: "notes", Description: "Notes (at most 2000 characters)", Type: "string"},
	}
}

func init() {
	propertyArg := []ArgDef{{Name: "propertyGuid", Description: "GUID of the property", Required: true, Type: "non-empty-uuid"}}

	Register(&Domain{
		Name:    "homeproperty",
		Aliases: []string{"home-property"},
		Description: "UteamUP Home: the property of a household or housing association (a house asset at a location with its facts) " +
			"and its condition sheet (reads need Asset.View, writes Asset.Create or Asset.Update)",
		APIPath: "/api/homeproperty",
		Actions: []Action{
			{
				Name: "list", Description: "List the home's properties",
				ToolName: "uteamup_homeproperty_list", HTTPMethod: "GET", UseDomainBasePath: true,
				Flags:           []FlagDef{{Name: "archived", QueryName: "archived", Description: "List only archived properties", Type: "bool"}},
				RejectExtraArgs: true,
			},
			{
				Name: "get", Description: "Show one property, archived or not",
				ToolName: "uteamup_homeproperty_get", HTTPMethod: "GET", RESTPath: "{propertyGuid}",
				Args: propertyArg, RejectExtraArgs: true,
			},
			{
				Name: "create", Description: "Add a property with its house asset, on a new location or on one of the home's with --location-guid (Asset.Create)",
				ToolName: "uteamup_homeproperty_create", HTTPMethod: "POST", UseDomainBasePath: true,
				Flags: append(homePropertyFlags(),
					FlagDef{Name: "location-guid", BodyName: "locationGuid", Description: "GUID of one of the home's own locations to put the property on", Type: "uuid"}),
				RejectExtraArgs: true,
			},
			{
				Name: "update", Description: "Replace a property's name, kind, address, area and facts; an omitted optional flag clears that value (Asset.Update)",
				ToolName: "uteamup_homeproperty_update", HTTPMethod: "PUT", RESTPath: "{propertyGuid}",
				Args: propertyArg, Flags: homePropertyFlags(), RejectExtraArgs: true,
			},
			{
				Name: "archive", Description: "Archive a property; its asset and location stay (Asset.Update)",
				ToolName: "uteamup_homeproperty_archive", HTTPMethod: "POST", RESTPath: "{propertyGuid}/archive",
				Args: propertyArg, RejectExtraArgs: true,
			},
			{
				Name: "restore", Description: "Restore an archived property (Asset.Update)",
				ToolName: "uteamup_homeproperty_restore", HTTPMethod: "POST", RESTPath: "{propertyGuid}/restore",
				Args: propertyArg, RejectExtraArgs: true,
			},
			{
				Name: "condition", Description: "The condition sheet to show an insurer or a buyer: facts, works done and planned, policies (Asset.View and Contract.View)",
				ToolName: "uteamup_homeproperty_condition_sheet", HTTPMethod: "GET", RESTPath: "{propertyGuid}/condition",
				Args: propertyArg, RejectExtraArgs: true,
			},
		},
	})
}
