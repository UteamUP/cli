package registry

const iotCommandAPIPath = "/api/iot/commands"

const iotDeviceAPIPath = "/api/iot"

func iotNetworkClientLinkFields() []FlagDef {
	return []FlagDef{
		{Name: "mac-address", BodyName: "macAddress", Description: "Exact client MAC; supply this or --ip-address", Type: "string"},
		{Name: "ip-address", BodyName: "ipAddress", Description: "Literal source-local IP; manual linking only", Type: "string"},
		{Name: "target-device-guid", BodyName: "targetDeviceGuid", Description: "Existing IoT device already linked to an asset", Type: "uuid"},
		{Name: "asset-guid", BodyName: "assetGuid", Description: "Existing tenant asset GUID; choose one owner", Type: "uuid"},
		{Name: "part-guid", BodyName: "partGuid", Description: "Existing tenant part GUID; choose one owner", Type: "uuid"},
		{Name: "tool-guid", BodyName: "toolGuid", Description: "Existing tenant tool GUID; choose one owner", Type: "uuid"},
		{Name: "auto-match", BodyName: "autoMatch", Description: "Require a unique exact MAC device match", Type: "bool"},
		{Name: "expected-revision", BodyName: "expectedRevision", Description: "Current link revision, required to change or restore a link", Type: "uuid"},
	}
}

// iotAlertReasonFields mirrors IOTAlertReasonCodes and the note on the acknowledge and resolve models.
func iotAlertReasonFields() []FlagDef {
	return []FlagDef{
		{Name: "reason-code", BodyName: "reasonCode", Description: "falsePositive, fixed, duplicate, plannedMaintenance, expected or other", Type: "string",
			AllowedValues: []string{"falsePositive", "fixed", "duplicate", "plannedMaintenance", "expected", "other"}},
		{Name: "note", BodyName: "note", Description: "Note kept with the alert, at most 500 characters", Type: "string"},
	}
}

func iotOfflineMinutesField() FlagDef {
	return FlagDef{Name: "minutes", BodyName: "minutes", Description: "Minutes without contact before the device is offline, 5-10080", Required: true, Type: "int"}
}

func iotDeviceTypeFields() []FlagDef {
	return []FlagDef{
		{Name: "name", BodyName: "name", Description: "Device type name", Required: true, Type: "string"},
		{Name: "description", BodyName: "description", Description: "Device type description", Type: "string", Default: ""},
		{Name: "manufacturer", BodyName: "manufacturer", Description: "Manufacturer", Type: "string", Default: ""},
		{Name: "manufacturer-model", BodyName: "model", Description: "Manufacturer model", Type: "string", Default: ""},
		{Name: "configuration-schema", BodyName: "configurationSchema", Description: "Configuration schema JSON string", Type: "string", Default: "{}"},
	}
}

func init() {
	Register(&Domain{
		Name:        "iot",
		Aliases:     []string{"internet-of-things"},
		Description: "Inspect the selected tenant's dedicated IoT Preview environment",
		Actions: append([]Action{
			{
				Name: "sensors", Description: "Page tenant sensor metadata on active devices; search and exclusions apply before paging",
				ToolName: "UteamupIoTSensorsList", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "GET", RESTPath: "sensors",
				Flags: []FlagDef{
					{Name: "search", Description: "Sensor name or type", Type: "string"},
					{Name: "page", Description: "Page number, 1-100000", Type: "int", Default: 1},
					{Name: "page-size", QueryName: "pageSize", Description: "Sensors per page, 1-100", Type: "int", Default: 25},
					{Name: "excluded-guids", QueryName: "excludedGuids", Description: "Sensor GUIDs to exclude, at most 100 (repeatable)", Type: "stringSlice"},
				},
			},
			{
				Name: "alerts", Description: "List IoT alerts (UPSense, Sentinel and other devices), newest first. Shows workorderGuid and workorderStatus with WorkOrder.View",
				ToolName: "UteamupIoTAlertsList", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "GET", RESTPath: "alerts/summaries",
				Flags: []FlagDef{
					{Name: "from", Description: "Earliest triggered time, UTC ISO-8601", Type: "string"},
					{Name: "to", Description: "Latest triggered time, UTC ISO-8601", Type: "string"},
					{Name: "severity", Description: "Info, Warning, Error or Critical", Type: "string"},
					{Name: "device-guid", QueryName: "deviceGuid", Description: "Device public GUID", Type: "uuid"},
					{Name: "sensor-guid", QueryName: "sensorGuid", Description: "Sensor public GUID", Type: "uuid"},
					{Name: "text", Description: "Text in the title or description, such as an IP address or event id", Type: "string"},
					{Name: "status", Description: "open, acknowledged, resolved or all", Type: "string"},
					{Name: "page", Description: "Page number", Type: "int", Default: 1},
					{Name: "page-size", QueryName: "pageSize", Description: "Alerts per page, 1-100", Type: "int", Default: 25},
				},
			},
			{
				Name: "alert-get", Description: "Read one IoT alert with its full description, status and linked workorder. Needs IOT.View",
				ToolName: "UteamupIoTAlertGet", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "GET", RESTPath: "alerts/summaries/{alertGuid}",
				Args: []ArgDef{{Name: "alertGuid", Description: "Alert public GUID", Required: true, Type: "uuid"}},
			},
			{
				Name: "device-alert-type-ignore", Description: "Ignore one alert type for an IoT device. Needs IOT.Update",
				ToolName: "UteamupIoTDeviceAlertTypeIgnore", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "devices/{deviceGuid}/alerts/ignore", RejectExtraArgs: true,
				Args: []ArgDef{
					{Name: "deviceGuid", Description: "Device public GUID", Required: true, Type: "non-empty-uuid"},
					{Name: "alertType", Description: "Alert type number (1 threshold, 2 offline, 3 sensor failure, 4 connection lost, 5 low battery, 6 maintenance, 99 custom)", Required: true, Type: "int"},
				},
				Flags: []FlagDef{
					{Name: "close-open-alerts", BodyName: "closeOpenAlerts", Description: "Close matching open alerts", Type: "bool", Default: true},
					{Name: "resolution-notes", BodyName: "resolutionNotes", Description: "Optional note for closed alerts", Type: "string"},
				},
			},
			{
				Name: "device-alert-type-resume", Description: "Resume one ignored alert type for an IoT device. Needs IOT.Update",
				ToolName: "UteamupIoTDeviceAlertTypeResume", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "devices/{deviceGuid}/alerts/resume", RejectExtraArgs: true,
				Args: []ArgDef{
					{Name: "deviceGuid", Description: "Device public GUID", Required: true, Type: "non-empty-uuid"},
					{Name: "alertType", QueryName: "alertType", Description: "Alert type number (1 threshold, 2 offline, 3 sensor failure, 4 connection lost, 5 low battery, 6 maintenance, 99 custom)", Required: true, Type: "int"},
				},
			},
			{
				Name: "offline-timeouts", Description: "Read the default, tenant, EdgeBridge site and own device offline timeouts",
				ToolName: "UteamupIoTOfflineTimeoutsGet", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "GET", RESTPath: "offline-timeouts", RejectExtraArgs: true,
			},
			{
				Name: "offline-timeout-device", Description: "Read the offline timeout in effect for one device and where it comes from",
				ToolName: "UteamupIoTOfflineTimeoutDeviceGet", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "GET", RESTPath: "offline-timeouts/devices/{deviceGuid}", RejectExtraArgs: true,
				Args: []ArgDef{{Name: "deviceGuid", Description: "Device public GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name: "offline-timeout-tenant-set", Description: "Set the offline timeout for the tenant. Needs IOT.Configure",
				ToolName: "UteamupIoTOfflineTimeoutSet", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "PUT", RESTPath: "offline-timeouts/tenant", RejectExtraArgs: true,
				Flags: []FlagDef{iotOfflineMinutesField()},
			},
			{
				Name: "offline-timeout-tenant-clear", Description: "Clear the offline timeout for the tenant, so it inherits again. Needs IOT.Configure",
				ToolName: "UteamupIoTOfflineTimeoutClear", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "DELETE", RESTPath: "offline-timeouts/tenant", RejectExtraArgs: true,
			},
			{
				Name: "offline-timeout-pipeline-set", Description: "Set the offline timeout for one EdgeBridge site. Needs IOT.Configure",
				ToolName: "UteamupIoTOfflineTimeoutSet", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "PUT", RESTPath: "offline-timeouts/pipelines/{siteGuid}", RejectExtraArgs: true,
				Args:  []ArgDef{{Name: "siteGuid", Description: "EdgeBridge site public GUID, from offline-timeouts", Required: true, Type: "non-empty-uuid"}},
				Flags: []FlagDef{iotOfflineMinutesField()},
			},
			{
				Name: "offline-timeout-pipeline-clear", Description: "Clear the offline timeout for one EdgeBridge site, so it inherits again. Needs IOT.Configure",
				ToolName: "UteamupIoTOfflineTimeoutClear", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "DELETE", RESTPath: "offline-timeouts/pipelines/{siteGuid}", RejectExtraArgs: true,
				Args: []ArgDef{{Name: "siteGuid", Description: "EdgeBridge site public GUID, from offline-timeouts", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name: "offline-timeout-device-set", Description: "Set the offline timeout for one device. Needs IOT.Configure",
				ToolName: "UteamupIoTOfflineTimeoutSet", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "PUT", RESTPath: "offline-timeouts/devices/{deviceGuid}", RejectExtraArgs: true,
				Args:  []ArgDef{{Name: "deviceGuid", Description: "Device public GUID", Required: true, Type: "non-empty-uuid"}},
				Flags: []FlagDef{iotOfflineMinutesField()},
			},
			{
				Name: "offline-timeout-device-clear", Description: "Clear the offline timeout for one device, so it inherits again. Needs IOT.Configure",
				ToolName: "UteamupIoTOfflineTimeoutClear", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "DELETE", RESTPath: "offline-timeouts/devices/{deviceGuid}", RejectExtraArgs: true,
				Args: []ArgDef{{Name: "deviceGuid", Description: "Device public GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name: "alert-workorder", Description: "Read the workorder linked to an IoT alert; prints nothing when none is linked. Needs IOT.View and WorkOrder.View",
				ToolName: "UteamupIoTAlertWorkorderGet", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "GET", RESTPath: "alerts/{alertGuid}/workorder",
				Args: []ArgDef{{Name: "alertGuid", Description: "Alert public GUID", Required: true, Type: "uuid"}},
			},
			{
				Name: "alert-convert", Description: "Convert an alert to one workorder; retries reuse the existing workorder and the alert stays open. Needs IOT.View, WorkOrder.View and WorkOrder.Create",
				ToolName: "UteamupIoTAlertConvertToWorkorder", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "alerts/{alertGuid}/workorder",
				Args: []ArgDef{{Name: "alertGuid", Description: "Alert public GUID", Required: true, Type: "uuid"}},
			},
			{
				// REST only: the MCP alert tools return the same link as workorderGuid.
				Name: "alert-by-workorder", Description: "Read the IoT alert a workorder was created from; prints nothing when none is linked. Needs IOT.View and WorkOrder.View",
				RESTBasePath: iotDeviceAPIPath,
				HTTPMethod:   "GET", RESTPath: "alerts/by-workorder/{workorderGuid}", RejectExtraArgs: true,
				Args: []ArgDef{{Name: "workorderGuid", Description: "Workorder public GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name: "alert-acknowledge", Description: "Acknowledge one IoT alert; it stays open until resolved. Needs IOT.Update; an API key also needs its IoT alert setting, and safety, rule and custom alerts need a person",
				ToolName: "UteamupIoTAlertAcknowledge", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "alerts/{alertGuid}/acknowledge", RejectExtraArgs: true,
				Args:  []ArgDef{{Name: "alertGuid", Description: "Alert public GUID", Required: true, Type: "non-empty-uuid"}},
				Flags: iotAlertReasonFields(),
			},
			{
				Name: "alert-resolve", Description: "Resolve one IoT alert. Refused with 409 while the sensor has not confirmed recovery. Needs IOT.Update; an API key resolves alerts it raised itself, and with its IoT alert setting also system alerts that do not concern safety",
				ToolName: "UteamupIoTAlertResolve", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "alerts/{alertGuid}/resolve", RejectExtraArgs: true,
				Args:  []ArgDef{{Name: "alertGuid", Description: "Alert public GUID", Required: true, Type: "non-empty-uuid"}},
				Flags: iotAlertReasonFields(),
			},
			{
				Name: "alert-bulk-resolve", Description: "Resolve open IoT alerts by GUID or filter. Faults that have not recovered stay open. An API key needs its IoT alert setting; personRequiredCount counts the alerts left for a person",
				ToolName: "UteamupIoTAlertBulkResolve", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "alerts/bulk-resolve", RejectExtraArgs: true,
				Flags: append([]FlagDef{
					{Name: "alert-guids", BodyName: "alertGuids", Description: "Alert GUIDs, repeatable or comma-separated", Type: "stringSlice"},
					{Name: "device-guid", BodyName: "deviceGuid", Description: "Only alerts on this device", Type: "uuid"},
					{Name: "alert-type", BodyName: "alertType", Description: "Alert type number (1 threshold, 2 offline, 3 sensor failure, 4 connection lost, 5 low battery, 6 maintenance, 99 custom)", Type: "int"},
					{Name: "unacknowledged-only", BodyName: "unacknowledgedOnly", Description: "Only alerts nobody has acknowledged", Type: "bool"},
				}, iotAlertReasonFields()...),
			},
			{
				Name: "network-client-links", Description: "List persisted gateway client associations and explicit unlinks",
				ToolName: "UteamupIoTNetworkClientLinks", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "GET", RESTPath: "devices/{gatewayGuid}/network-clients/links",
				Args: []ArgDef{{Name: "gatewayGuid", Description: "Existing gateway device GUID", Required: true, Type: "uuid"}},
			},
			{
				Name: "network-client-link", Description: "Link a source-local MAC or IP to an existing asset, part or tool with separate network meters",
				ToolName: "UteamupIoTNetworkClientLink", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "devices/{gatewayGuid}/network-clients/links",
				Args:  []ArgDef{{Name: "gatewayGuid", Description: "Existing gateway device GUID", Required: true, Type: "uuid"}},
				Flags: iotNetworkClientLinkFields(),
			},
			{
				Name: "network-client-preview", Description: "Preview the target, required additional asset type and meters without saving an association",
				ToolName: "UteamupIoTNetworkClientLinkPreview", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "devices/{gatewayGuid}/network-clients/links/preview",
				Args:  []ArgDef{{Name: "gatewayGuid", Description: "Existing gateway device GUID", Required: true, Type: "uuid"}},
				Flags: iotNetworkClientLinkFields(),
			},
			{
				Name: "network-client-unlink", Description: "Stop future client samples while keeping the linked resource, meter definitions and readings",
				ToolName: "UteamupIoTNetworkClientUnlink", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "DELETE", RESTPath: "devices/{gatewayGuid}/network-clients/links/{linkGuid}",
				Args: []ArgDef{
					{Name: "gatewayGuid", Description: "Existing gateway device GUID", Required: true, Type: "uuid"},
					{Name: "linkGuid", Description: "Persisted client link GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{{Name: "revision", QueryName: "revision", Description: "Current link revision", Required: true, Type: "uuid"}},
			},
			{
				Name: "resource-meters", Description: "Read the current network meters for an existing asset, part or tool",
				ToolName: "UteamupIoTResourceMeters", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "GET", RESTPath: "resources/{resourceType}/{resourceGuid}/meters",
				Args: []ArgDef{
					{Name: "resourceType", Description: "Resource type: asset, part or tool", Required: true, Type: "string"},
					{Name: "resourceGuid", Description: "Existing tenant resource GUID", Required: true, Type: "uuid"},
				},
			},
			{
				Name: "resource-meter-history", Description: "Read one resource meter's paginated measurement history",
				ToolName: "UteamupIoTResourceMeterHistory", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "GET", RESTPath: "resources/{resourceType}/{resourceGuid}/meters/{attributeDefinitionGuid}/history",
				Args: []ArgDef{
					{Name: "resourceType", Description: "Resource type: asset, part or tool", Required: true, Type: "string"},
					{Name: "resourceGuid", Description: "Existing tenant resource GUID", Required: true, Type: "uuid"},
					{Name: "attributeDefinitionGuid", Description: "Resource meter attribute GUID", Required: true, Type: "uuid"},
				},
				Flags: []FlagDef{
					{Name: "from", Description: "UTC observation start (ISO-8601)", Type: "string"},
					{Name: "to", Description: "UTC observation end (ISO-8601)", Type: "string"},
					{Name: "page", Description: "Page number", Type: "int", Default: 1},
					{Name: "page-size", QueryName: "pageSize", Description: "Readings per page (maximum 100)", Type: "int", Default: 50},
				},
			},
			{
				Name:         "status",
				Description:  "Show environment, pricing, usage and lifecycle status",
				ToolName:     "UteamupIoTEnvironmentStatus",
				RESTBasePath: "/api/iot/environment",
				HTTPMethod:   "GET",
			},
			{
				Name:         "monitoring",
				Description:  "Show device health, data freshness, queue backlogs, credentials and alerts",
				ToolName:     "UteamupIoTMonitoringDashboard",
				RESTBasePath: "/api/iot/monitoring",
				HTTPMethod:   "GET",
			},
			{
				Name:         "overview",
				Description:  "Summarize electrical measurements, coverage and energy over a complete window",
				ToolName:     "UteamupIoTTelemetryOverview",
				RESTBasePath: "/api/iot/monitoring",
				HTTPMethod:   "GET",
				RESTPath:     "telemetry/overview",
				Flags: []FlagDef{
					{Name: "from", Description: "UTC observation start (ISO-8601); default last 24h, at most 31 days", Type: "string"},
					{Name: "to", Description: "UTC observation end (ISO-8601); default now", Type: "string"},
				},
			},
			{
				Name:         "telemetry",
				Description:  "Query normalized telemetry with bounded cursor pagination",
				ToolName:     "UteamupIoTTelemetryPoints",
				RESTBasePath: "/api/iot/monitoring",
				HTTPMethod:   "GET",
				RESTPath:     "telemetry/points",
				Flags: []FlagDef{
					{Name: "from", Description: "UTC range start (ISO-8601); default 24h before --to, range at most 90 days", Type: "string"},
					{Name: "to", Description: "UTC range end (ISO-8601); default now", Type: "string"},
					{Name: "device-guid", Description: "Device GUID filter", Type: "string"},
					{Name: "asset-guid", Description: "Asset GUID filter", Type: "string"},
					{Name: "part-guid", Description: "Part GUID filter", Type: "string"},
					{Name: "tool-guid", Description: "Tool GUID filter", Type: "string"},
					{Name: "attribute-definition-guid", Description: "Attribute definition GUID filter", Type: "string"},
					{Name: "limit", Description: "Page size (1-500)", Type: "int", Default: 100},
					{Name: "before-received-at", Description: "UTC cursor timestamp", Type: "string"},
					{Name: "before-point-guid", Description: "Point GUID paired with cursor timestamp", Type: "string"},
				},
			},
			{
				Name:         "rules",
				Description:  "List baseline, threshold and heartbeat automation rules",
				ToolName:     "UteamupIoTRulesList",
				RESTBasePath: "/api/iot/rules",
				HTTPMethod:   "GET",
			},
			{
				Name:         "device-types",
				Description:  "List IoT device types; a type GUID is needed to create a device",
				ToolName:     "UteamupIoTDeviceTypesList",
				RESTBasePath: iotDeviceAPIPath,
				HTTPMethod:   "GET",
				RESTPath:     "device-types",
			},
			{
				Name: "device-type-create", Description: "Create an IoT device type with manufacturer, model and configuration schema",
				ToolName: "UteamupIoTDeviceTypeCreate", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "device-types",
				Flags: iotDeviceTypeFields(),
			},
			{
				Name: "device-type-update", Description: "Replace a device type by GUID; send its complete fields because omitted fields reset to defaults",
				ToolName: "UteamupIoTDeviceTypeUpdate", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "PUT", RESTPath: "device-types/{deviceTypeGuid}",
				Args:  []ArgDef{{Name: "deviceTypeGuid", Description: "Device type public GUID", Required: true, Type: "non-empty-uuid"}},
				Flags: iotDeviceTypeFields(),
			},
			{
				Name: "device-type-archive", Description: "Archive an IoT device type: it leaves lists and pickers and stays on its devices. Needs IOT.Delete",
				ToolName: "UteamupIoTDeviceTypeArchive", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "device-types/{deviceTypeGuid}/archive", RejectExtraArgs: true,
				Args: []ArgDef{{Name: "deviceTypeGuid", Description: "Device type public GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name: "device-type-restore", Description: "Restore an archived IoT device type to lists and pickers. Needs IOT.Delete",
				ToolName: "UteamupIoTDeviceTypeRestore", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "device-types/{deviceTypeGuid}/restore", RejectExtraArgs: true,
				Args: []ArgDef{{Name: "deviceTypeGuid", Description: "Device type public GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name: "sensor-archive", Description: "Archive an IoT sensor: it leaves lists and pickers; its readings and alerts stay. Needs IOT.Delete",
				ToolName: "UteamupIoTSensorArchive", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "sensors/{sensorGuid}/archive", RejectExtraArgs: true,
				Args: []ArgDef{{Name: "sensorGuid", Description: "Sensor public GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name: "sensor-restore", Description: "Restore an archived IoT sensor to lists and pickers. Needs IOT.Delete",
				ToolName: "UteamupIoTSensorRestore", RESTBasePath: iotDeviceAPIPath,
				HTTPMethod: "POST", RESTPath: "sensors/{sensorGuid}/restore", RejectExtraArgs: true,
				Args: []ArgDef{{Name: "sensorGuid", Description: "Sensor public GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name:         "devices",
				Description:  "List IoT devices with status and connectionState (noActiveKey, neverConnected or connected)",
				ToolName:     "UteamupIoTDevicesList",
				RESTBasePath: iotDeviceAPIPath,
				HTTPMethod:   "GET",
				RESTPath:     "devices",
				Flags: []FlagDef{
					{Name: "search", Description: "Text in the device name, device id or serial number", Type: "string"},
					{Name: "page", Description: "Page number, from 1", Type: "int", Default: 1},
					{Name: "page-size", BodyName: "pageSize", Description: "Devices per page (1-100)", Type: "int", Default: 25},
					{Name: "is-active", QueryName: "isActive", Description: "true (default) lists active devices; false lists only inactive (archived) ones", Type: "bool", Default: true},
				},
			},
			{
				Name: "device-archive",
				Description: "Mark an IoT device inactive: ingestion refuses its data and lists hide it, while its " +
					"sensors, readings, alerts and keys stay. Needs IOT.Delete",
				ToolName:        "UteamupIoTDeviceArchive",
				RESTBasePath:    iotDeviceAPIPath,
				HTTPMethod:      "POST",
				RESTPath:        "devices/by-guid/{deviceGuid}/archive",
				RejectExtraArgs: true,
				Args:            []ArgDef{{Name: "deviceGuid", Description: "Device GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name:            "device-restore",
				Description:     "Reactivate an inactive IoT device so it shows in lists and can send data again. Needs IOT.Delete",
				ToolName:        "UteamupIoTDeviceRestore",
				RESTBasePath:    iotDeviceAPIPath,
				HTTPMethod:      "POST",
				RESTPath:        "devices/by-guid/{deviceGuid}/restore",
				RejectExtraArgs: true,
				Args:            []ArgDef{{Name: "deviceGuid", Description: "Device GUID", Required: true, Type: "non-empty-uuid"}},
			},
			{
				Name:         "device",
				Description:  "Get one IoT device by GUID",
				ToolName:     "UteamupIoTDeviceGet",
				RESTBasePath: iotDeviceAPIPath,
				HTTPMethod:   "GET",
				RESTPath:     "devices/{deviceGuid}",
				Args:         []ArgDef{{Name: "deviceGuid", Description: "Device GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:         "device-create",
				Description:  "Create an IoT device; then issue it a key with device-key-issue",
				ToolName:     "UteamupIoTDeviceCreate",
				RESTBasePath: iotDeviceAPIPath,
				HTTPMethod:   "POST",
				RESTPath:     "devices",
				Flags: append([]FlagDef{
					{Name: "name", Description: "Device name", Required: true, Type: "string"},
					{Name: "device-id", BodyName: "deviceId", Description: "Identifier the device reports with, e.g. a Home Assistant entity id", Required: true, Type: "string"},
					{Name: "device-type-guid", BodyName: "deviceTypeGuid", Description: "Device type GUID from 'ut iot device-types'", Required: true, Type: "uuid"},
				}, iotDeviceDetailFlags()...),
			},
			{
				Name:         "device-update",
				Description:  "Update an IoT device; omitted optional fields keep their value",
				ToolName:     "UteamupIoTDeviceUpdate",
				RESTBasePath: iotDeviceAPIPath,
				HTTPMethod:   "PUT",
				RESTPath:     "devices/{deviceGuid}",
				Args:         []ArgDef{{Name: "deviceGuid", Description: "Device GUID", Required: true, Type: "uuid"}},
				// Keep the requested active state explicit for terminal operators.
				Flags: append([]FlagDef{
					{Name: "name", Description: "Device name", Required: true, Type: "string"},
					{Name: "is-active", BodyName: "isActive", Description: "Active (true) or inactive (false)", Required: true, Type: "bool"},
					{Name: "device-id", BodyName: "deviceId", Description: "New human-readable identifier; device GUID, keys and sender routing stay unchanged", Type: "string"},
				}, iotDeviceDetailFlags()...),
			},
			{
				Name:         "device-keys",
				Description:  "List a device's keys (prefix, expiry, last use, active); secrets are never shown again",
				ToolName:     "UteamupIoTDeviceKeysList",
				RESTBasePath: iotDeviceAPIPath,
				HTTPMethod:   "GET",
				RESTPath:     "devices/{deviceGuid}/api-keys",
				Args:         []ArgDef{{Name: "deviceGuid", Description: "Device GUID", Required: true, Type: "uuid"}},
			},
			{
				Name:         "device-key-issue",
				Description:  "Issue a device key; the secret is shown once (MQTT username {tenantGuid}:{deviceGuid})",
				ToolName:     "UteamupIoTDeviceKeyIssue",
				RESTBasePath: iotDeviceAPIPath,
				HTTPMethod:   "POST",
				RESTPath:     "devices/{deviceGuid}/api-keys",
				Args:         []ArgDef{{Name: "deviceGuid", Description: "Device GUID", Required: true, Type: "uuid"}},
				Flags: []FlagDef{
					{Name: "name", Description: "Key name (1-100 characters)", Required: true, Type: "string"},
					{Name: "description", Description: "Key description (up to 500 characters)", Type: "string"},
					{Name: "expires-at", BodyName: "expiresAt", Description: "UTC expiry (ISO-8601), in the future; omit for none", Type: "string"},
				},
			},
			{
				Name:         "device-key-revoke",
				Description:  "Revoke a device key; the device can no longer authenticate with it",
				ToolName:     "UteamupIoTDeviceKeyRevoke",
				RESTBasePath: iotDeviceAPIPath,
				HTTPMethod:   "DELETE",
				RESTPath:     "api-keys/{apiKeyGuid}",
				Args:         []ArgDef{{Name: "apiKeyGuid", Description: "Device key GUID from 'ut iot device-keys'", Required: true, Type: "uuid"}},
			},
			{
				Name:         "command-definitions",
				Description:  "List versioned command definitions and their risk controls",
				ToolName:     "UteamupIoTCommandDefinitionsList",
				RESTBasePath: iotCommandAPIPath,
				HTTPMethod:   "GET",
				RESTPath:     "definitions",
				Flags: []FlagDef{
					{Name: "device-type-guid", BodyName: "deviceTypeGuid", Description: "Optional IoT device type GUID", Type: "uuid"},
				},
			},
			{
				Name:         "command-definition-history",
				Description:  "List active and inactive command-definition revisions with lifecycle evidence",
				ToolName:     "UteamupIoTCommandDefinitionHistory",
				RESTBasePath: iotCommandAPIPath,
				HTTPMethod:   "GET",
				RESTPath:     "definitions/history",
				Flags: []FlagDef{
					{Name: "device-type-guid", BodyName: "deviceTypeGuid", Description: "Optional IoT device type GUID", Type: "uuid"},
				},
			},
			{
				Name:         "command-definition-create",
				Description:  "Create an allowlisted, versioned IoT command definition",
				ToolName:     "UteamupIoTCommandDefinitionCreate",
				RESTBasePath: iotCommandAPIPath,
				HTTPMethod:   "POST",
				RESTPath:     "definitions",
				Flags:        iotCommandDefinitionFlags(false),
			},
			{
				Name:         "command-definition-update",
				Description:  "Create a concurrency-bound revision of a command definition",
				ToolName:     "UteamupIoTCommandDefinitionUpdate",
				RESTBasePath: iotCommandAPIPath,
				HTTPMethod:   "PUT",
				RESTPath:     "definitions/{definitionGuid}",
				Args: []ArgDef{
					{Name: "definitionGuid", Description: "Current command-definition GUID", Required: true, Type: "uuid"},
				},
				Flags: iotCommandDefinitionFlags(true),
			},
			{
				Name:         "command-control",
				Description:  "Read global, tenant, and effective command kill switches",
				ToolName:     "UteamupIoTCommandControlGet",
				RESTBasePath: iotCommandAPIPath,
				HTTPMethod:   "GET",
				RESTPath:     "control",
			},
			{
				Name:         "command-control-update",
				Description:  "Update the tenant command kill switch with a reviewed reason",
				ToolName:     "UteamupIoTCommandControlUpdate",
				RESTBasePath: iotCommandAPIPath,
				HTTPMethod:   "PUT",
				RESTPath:     "control",
				Flags: []FlagDef{
					iotCommandIdempotencyFlag(),
					{Name: "commands-enabled", BodyName: "commandsEnabled", Description: "Enable or pause tenant command dispatch", Required: true, Type: "bool"},
					{Name: "reason", Description: "Reviewed kill-switch reason", Required: true, Type: "string"},
					{Name: "expected-updated-at", BodyName: "expectedUpdatedAt", Description: "Current control UpdatedAt value; omit only when creating it", Type: "string"},
				},
			},
			{
				Name:         "command-preview",
				Description:  "Validate and persist an evidence-bound command preview without dispatch",
				ToolName:     "UteamupIoTCommandRequestPreview",
				RESTBasePath: iotCommandAPIPath,
				HTTPMethod:   "POST",
				RESTPath:     "requests/preview",
				Flags: []FlagDef{
					iotCommandIdempotencyFlag(),
					{Name: "definition-guid", BodyName: "definitionGuid", Description: "Active command-definition GUID", Required: true, Type: "uuid"},
					{Name: "device-guid", BodyName: "deviceGuid", Description: "Active IoT device GUID", Required: true, Type: "uuid"},
					{Name: "parameters-file", BodyName: "parameters", Description: "JSON file containing reviewed command parameters", Required: true, Type: "string", JSONFile: true},
					{Name: "expected-updated-at", BodyName: "expectedUpdatedAt", Description: "Current IoT device UpdatedAt value", Required: true, Type: "string"},
				},
			},
			{
				Name:         "command-requests",
				Description:  "List bounded governed command requests and current status",
				ToolName:     "UteamupIoTCommandRequestsList",
				RESTBasePath: iotCommandAPIPath,
				HTTPMethod:   "GET",
				RESTPath:     "requests",
				Flags: []FlagDef{
					{Name: "page", Description: "Page number", Type: "int", Default: 1},
					{Name: "page-size", BodyName: "pageSize", Description: "Page size, 1-100", Type: "int", Default: 25},
					{Name: "device-guid", BodyName: "deviceGuid", Description: "Optional IoT device GUID", Type: "uuid"},
					{Name: "status", Description: "Optional request status", Type: "string"},
					{Name: "risk-class", BodyName: "riskClass", Description: "Optional Low or High risk class", Type: "string"},
					{Name: "command-key", BodyName: "commandKey", Description: "Optional exact command key", Type: "string"},
				},
			},
			{
				Name:         "command-request",
				Description:  "Read one command request with approvals, receipts, and outcomes",
				ToolName:     "UteamupIoTCommandRequestGet",
				RESTBasePath: iotCommandAPIPath,
				HTTPMethod:   "GET",
				RESTPath:     "requests/{requestGuid}",
				Args: []ArgDef{
					{Name: "requestGuid", Description: "IoT command request GUID", Required: true, Type: "uuid"},
				},
			},
			iotCommandDecisionAction(
				"command-confirm",
				"Confirm the requester's exact preview",
				"UteamupIoTCommandRequestConfirm",
				"confirm",
				false,
			),
			iotCommandDecisionAction(
				"command-approve",
				"Approve a confirmed high-risk command as a second signed-in person; API keys are refused",
				"UteamupIoTCommandRequestApprove",
				"approve",
				false,
			),
			iotCommandDecisionAction(
				"command-reject",
				"Reject a confirmed high-risk command as a second signed-in person; API keys are refused",
				"UteamupIoTCommandRequestReject",
				"reject",
				false,
			),
			iotCommandDecisionAction(
				"command-cancel",
				"Cancel an eligible command request with an explicit reason",
				"UteamupIoTCommandRequestCancel",
				"cancel",
				true,
			),
			{
				Name:         "command-monitoring",
				Description:  "Review command queue, approval, failure, and receipt health",
				ToolName:     "UteamupIoTCommandMonitoringGet",
				RESTBasePath: iotCommandAPIPath,
				HTTPMethod:   "GET",
				RESTPath:     "monitoring",
			},
		}, append(iotComponentIdentityActions(), iotRuleReplayAction())...),
	})
}

func iotCommandIdempotencyFlag() FlagDef {
	return FlagDef{
		Name:               "idempotency-key",
		BodyName:           "idempotencyKey",
		HeaderName:         "Idempotency-Key",
		MirrorHeaderInBody: true,
		Description:        "Retry-stable idempotency GUID",
		Required:           true,
		Type:               "uuid",
	}
}

func iotCommandDefinitionFlags(includeExpectedVersion bool) []FlagDef {
	flags := []FlagDef{
		iotCommandIdempotencyFlag(),
		{Name: "device-type-guid", BodyName: "deviceTypeGuid", Description: "IoT device type GUID", Required: true, Type: "uuid"},
		{Name: "command-key", BodyName: "commandKey", Description: "Stable allowlisted command key", Required: true, Type: "string"},
		{Name: "display-name", BodyName: "displayName", Description: "Human-readable command name", Required: true, Type: "string"},
		{Name: "description", Description: "Optional reviewed description", Type: "string"},
		{Name: "parameters-schema-json", BodyName: "parametersSchemaJson", Description: "Closed JSON Schema for command parameters", Required: true, Type: "string"},
		{Name: "risk-class", BodyName: "riskClass", Description: "Low or High", Type: "string", Default: "Low"},
		{Name: "timeout-seconds", BodyName: "timeoutSeconds", Description: "Provider timeout, 1-300 seconds", Type: "int", Default: 30},
		{Name: "is-reversible", BodyName: "isReversible", Description: "Whether the device command is reversible", Type: "bool", Default: false},
		{Name: "required-permission", BodyName: "requiredPermission", Description: "Permission checked again before dispatch", Type: "string", Default: "IOT.Control"},
		{Name: "minimum-firmware-version", BodyName: "minimumFirmwareVersion", Description: "Optional minimum firmware version", Type: "string"},
		{Name: "maximum-firmware-version", BodyName: "maximumFirmwareVersion", Description: "Optional maximum firmware version", Type: "string"},
	}
	if includeExpectedVersion {
		flags = append(flags,
			FlagDef{
				Name:        "expected-updated-at",
				BodyName:    "expectedUpdatedAt",
				Description: "Current definition UpdatedAt value",
				Required:    true,
				Type:        "string",
			},
			FlagDef{
				Name:        "is-active",
				BodyName:    "isActive",
				Description: "Whether the new immutable revision can be previewed",
				Type:        "bool",
				Default:     true,
			},
			FlagDef{
				Name:        "lifecycle-reason",
				BodyName:    "lifecycleReason",
				Description: "Reason required when active availability changes",
				Type:        "string",
			},
		)
	}
	return flags
}

func iotCommandDecisionAction(
	name string,
	description string,
	toolName string,
	route string,
	requireReason bool,
) Action {
	flags := []FlagDef{
		iotCommandIdempotencyFlag(),
		{Name: "expected-updated-at", BodyName: "expectedUpdatedAt", Description: "Current request UpdatedAt value", Required: true, Type: "string"},
		{Name: "comment", Description: "Optional review comment", Type: "string"},
	}
	if requireReason {
		flags = append(flags, FlagDef{
			Name:        "reason",
			Description: "Explicit cancellation reason",
			Required:    true,
			Type:        "string",
		})
	}
	return Action{
		Name:         name,
		Description:  description,
		ToolName:     toolName,
		RESTBasePath: iotCommandAPIPath,
		HTTPMethod:   "POST",
		RESTPath:     "requests/{requestGuid}/" + route,
		Args: []ArgDef{
			{Name: "requestGuid", Description: "IoT command request GUID", Required: true, Type: "uuid"},
		},
		Flags: flags,
	}
}

func iotDeviceDetailFlags() []FlagDef {
	return []FlagDef{
		{Name: "serial-number", BodyName: "serialNumber", Description: "Serial number", Type: "string"},
		{Name: "firmware-version", BodyName: "firmwareVersion", Description: "Firmware version", Type: "string"},
		{Name: "description", Description: "Description", Type: "string"},
		{Name: "location-guid", BodyName: "locationGuid", Description: "Location GUID", Type: "uuid"},
		{Name: "location-floor-guid", BodyName: "locationFloorGuid", Description: "Room GUID (from 'ut location node-tree'); must lie inside --location-guid. On update, 00000000-0000-0000-0000-000000000000 clears the room", Type: "uuid"},
		{Name: "asset-guid", BodyName: "assetGuid", Description: "GUID of the asset the device measures", Type: "uuid"},
		{Name: "ip-address", BodyName: "ipAddress", Description: "IP address", Type: "string"},
		{Name: "mac-address", BodyName: "macAddress", Description: "MAC address", Type: "string"},
		{Name: "data-source-kind", BodyName: "dataSourceKind", Description: "Incoming data source kind, such as router, adguard, suricata or a site-defined kind; empty clears it", Type: "string"},
		{Name: "tag-guids", BodyName: "tagGuids", Description: "Tag GUIDs, repeatable or comma-separated (complete set)", Type: "stringSlice"},
	}
}
