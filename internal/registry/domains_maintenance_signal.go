package registry

// Maintenance signals: vendor sensor sources, energy anomalies and the inspections proposed from them.
// Approving or rejecting a proposal needs a signed-in person in the app, so there is no command for it.

const maintenanceSignalPath = "/api/maintenance-signals"

const signalSourceGates = "Needs IoT Integration, IOT.Create, Asset.View and TenantApiKey.Create"

func signalSourceAction(name, description, tool string) Action {
	return Action{
		Name: name, Description: description, ToolName: tool, HTTPMethod: "POST", RESTPath: "{sourceGuid}/" + name,
		Args:            []ArgDef{{Name: "source-guid", BodyName: "sourceGuid", Description: "Signal source public GUID", Required: true, Type: "non-empty-uuid"}},
		RejectExtraArgs: true,
	}
}

func init() {
	proposal := FlagDef{Name: "proposal-guid", QueryName: "proposalGuid", Description: "Show one proposal", Type: "non-empty-uuid"}

	Register(&Domain{
		Name: "signal-source", Aliases: []string{"signal-sources"}, APIPath: maintenanceSignalPath + "/sources",
		Description: "Register, test and revoke vendor sensor sources",
		Actions: []Action{
			{
				Name: "create", UseDomainBasePath: true, HTTPMethod: "POST", ToolName: "UteamupSignalSourceCreate",
				Description: "Register a vendor source for one asset. Its token is issued once and saved only to --token-file. " + signalSourceGates,
				Flags: []FlagDef{
					{Name: "name", Description: "Source name, up to 100 characters", Required: true, Type: "string"},
					{Name: "asset-guid", Description: "Asset the source reports on", Required: true, Type: "non-empty-uuid"},
					{Name: "token-file", Description: "New owner-only file for the source token", Required: true, Type: "string"},
				},
				SecretResponseField: "token", SecretOutputFlag: "token-file",
				RejectExtraArgs: true, DisableResponseExport: true,
			},
			signalSourceAction("test", "Check that a source is active and bound to its asset. "+signalSourceGates, "UteamupSignalSourceTest"),
			signalSourceAction("revoke", "Revoke a source so its token stops working. "+signalSourceGates, "UteamupSignalSourceRevoke"),
		},
	})

	Register(&Domain{
		Name: "energy", APIPath: maintenanceSignalPath + "/energy",
		Description: "Read electricity anomalies and whether use fell after a repair",
		Actions: []Action{
			{
				Name: "anomalies", UseDomainBasePath: true, HTTPMethod: "GET", ToolName: "UteamupEnergyAnomalies",
				Description: "List the latest 100 energy anomalies. Needs Sustainability, EnergyAnomaly.Read and Asset.View; readings also need EnergyReading.Read",
				Flags: []FlagDef{
					{Name: "meter-guid", QueryName: "meterGuid", Description: "Filter by utility meter", Type: "non-empty-uuid"},
					proposal,
				},
				RejectExtraArgs: true,
			},
			{
				Name: "effect", HTTPMethod: "GET", RESTPath: "effect/{workorderGuid}", ToolName: "UteamupEnergyEffect",
				Description:     "Show whether energy use fell after a work order: yes, no or uncertain. Needs Sustainability, EnergyAnomaly.Read, Asset.View and WorkOrder.View; readings also need EnergyReading.Read",
				Args:            []ArgDef{{Name: "workorderGuid", Description: "Work order public GUID", Required: true, Type: "non-empty-uuid"}},
				RejectExtraArgs: true,
			},
		},
	})

	Register(&Domain{
		Name: "sensor", APIPath: maintenanceSignalPath + "/sensor",
		Description: "Read inspections proposed from vendor sensor signals",
		Actions: []Action{{
			Name: "proposals", UseDomainBasePath: true, HTTPMethod: "GET", ToolName: "UteamupSensorProposals",
			Description:     "List the latest 100 sensor proposals. Approve or reject them in the app. Needs IoT Integration, IOT.View and Asset.View",
			Flags:           []FlagDef{proposal},
			RejectExtraArgs: true,
		}},
	})
}
