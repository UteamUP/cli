package registry

import "testing"

import "strings"

func TestIoTDeviceRenameUsesTheExistingGuidRouteAndOptionalMetadata(t *testing.T) {
	action := findIoTAction(t, "device-update")
	if action.HTTPMethod != "PUT" || action.RESTPath != "devices/{deviceGuid}" {
		t.Fatal("rename must keep the existing GUID-based device route")
	}
	for _, flag := range action.Flags {
		if flag.Name == "device-id" {
			if flag.BodyName != "deviceId" || flag.Type != "string" || flag.Required {
				t.Fatalf("device-id must be optional metadata: %+v", flag)
			}
			return
		}
	}
	t.Fatal("device-update must expose device-id")
}

func TestIoTDomainMirrorsMCPTools(t *testing.T) {
	domain := findDomain("iot")
	if domain == nil {
		t.Fatal("expected iot domain to be registered")
	}
	expected := map[string]string{
		"alerts":                         "UteamupIoTAlertsList",
		"alert-get":                      "UteamupIoTAlertGet",
		"device-alert-type-ignore":       "UteamupIoTDeviceAlertTypeIgnore",
		"device-alert-type-resume":       "UteamupIoTDeviceAlertTypeResume",
		"offline-timeouts":               "UteamupIoTOfflineTimeoutsGet",
		"offline-timeout-device":         "UteamupIoTOfflineTimeoutDeviceGet",
		"offline-timeout-tenant-set":     "UteamupIoTOfflineTimeoutSet",
		"offline-timeout-tenant-clear":   "UteamupIoTOfflineTimeoutClear",
		"offline-timeout-pipeline-set":   "UteamupIoTOfflineTimeoutSet",
		"offline-timeout-pipeline-clear": "UteamupIoTOfflineTimeoutClear",
		"offline-timeout-device-set":     "UteamupIoTOfflineTimeoutSet",
		"offline-timeout-device-clear":   "UteamupIoTOfflineTimeoutClear",
		"alert-workorder":                "UteamupIoTAlertWorkorderGet",
		"alert-convert":                  "UteamupIoTAlertConvertToWorkorder",
		"alert-by-workorder":             "",
		"alert-acknowledge":              "UteamupIoTAlertAcknowledge",
		"alert-resolve":                  "UteamupIoTAlertResolve",
		"alert-bulk-resolve":             "UteamupIoTAlertBulkResolve",
		"network-client-links":           "UteamupIoTNetworkClientLinks",
		"network-client-link":            "UteamupIoTNetworkClientLink",
		"network-client-preview":         "UteamupIoTNetworkClientLinkPreview",
		"network-client-unlink":          "UteamupIoTNetworkClientUnlink",
		"resource-meters":                "UteamupIoTResourceMeters",
		"resource-meter-history":         "UteamupIoTResourceMeterHistory",
		"overview":                       "UteamupIoTTelemetryOverview",
		"status":                         "UteamupIoTEnvironmentStatus",
		"monitoring":                     "UteamupIoTMonitoringDashboard",
		"telemetry":                      "UteamupIoTTelemetryPoints",
		"rules":                          "UteamupIoTRulesList",
		"device-types":                   "UteamupIoTDeviceTypesList",
		"device-type-create":             "UteamupIoTDeviceTypeCreate",
		"device-type-update":             "UteamupIoTDeviceTypeUpdate",
		"device-type-archive":            "UteamupIoTDeviceTypeArchive",
		"device-type-restore":            "UteamupIoTDeviceTypeRestore",
		"sensor-archive":                 "UteamupIoTSensorArchive",
		"sensor-restore":                 "UteamupIoTSensorRestore",
		"devices":                        "UteamupIoTDevicesList",
		"sensors":                        "UteamupIoTSensorsList",
		"device":                         "UteamupIoTDeviceGet",
		"device-create":                  "UteamupIoTDeviceCreate",
		"device-update":                  "UteamupIoTDeviceUpdate",
		"device-archive":                 "UteamupIoTDeviceArchive",
		"device-restore":                 "UteamupIoTDeviceRestore",
		"device-keys":                    "UteamupIoTDeviceKeysList",
		"device-key-issue":               "UteamupIoTDeviceKeyIssue",
		"device-key-revoke":              "UteamupIoTDeviceKeyRevoke",
		"command-definitions":            "UteamupIoTCommandDefinitionsList",
		"command-definition-history":     "UteamupIoTCommandDefinitionHistory",
		"command-definition-create":      "UteamupIoTCommandDefinitionCreate",
		"command-definition-update":      "UteamupIoTCommandDefinitionUpdate",
		"command-control":                "UteamupIoTCommandControlGet",
		"command-control-update":         "UteamupIoTCommandControlUpdate",
		"command-preview":                "UteamupIoTCommandRequestPreview",
		"command-requests":               "UteamupIoTCommandRequestsList",
		"command-request":                "UteamupIoTCommandRequestGet",
		"command-confirm":                "UteamupIoTCommandRequestConfirm",
		"command-approve":                "UteamupIoTCommandRequestApprove",
		"command-reject":                 "UteamupIoTCommandRequestReject",
		"command-cancel":                 "UteamupIoTCommandRequestCancel",
		"command-monitoring":             "UteamupIoTCommandMonitoringGet",
	}
	for _, action := range domain.Actions {
		if tool, ok := expected[action.Name]; ok {
			if action.ToolName != tool {
				t.Errorf("action %q maps to %q, want %q", action.Name, action.ToolName, tool)
			}
			delete(expected, action.Name)
		}
	}
	for missing := range expected {
		t.Errorf("missing iot action %q", missing)
	}
}

func TestIoTResourceLinkPreviewAndSaveShareGuidOwnerFields(t *testing.T) {
	for _, name := range []string{"network-client-link", "network-client-preview"} {
		action := findIoTAction(t, name)
		flags := map[string]FlagDef{}
		for _, flag := range action.Flags {
			flags[flag.Name] = flag
		}
		for _, kind := range []string{"asset", "part", "tool"} {
			flag := flags[kind+"-guid"]
			if flag.Type != "uuid" || flag.BodyName != kind+"Guid" || flag.Required {
				t.Errorf("%s must expose optional public %s GUID ownership: %+v", name, kind, flag)
			}
		}
		if action.HTTPMethod != "POST" || action.RESTBasePath != "/api/iot" {
			t.Errorf("%s must use the existing IoT API: %+v", name, action)
		}
		want := "devices/{gatewayGuid}/network-clients/links"
		if name == "network-client-preview" {
			want += "/preview"
		}
		if action.RESTPath != want {
			t.Errorf("%s route = %q, want %q", name, action.RESTPath, want)
		}
	}
}

func TestIoTSensorPageUsesBoundedGetAndRepeatedGuidExclusions(t *testing.T) {
	action := findIoTAction(t, "sensors")
	if action.HTTPMethod != "GET" || action.RESTBasePath != "/api/iot" || action.RESTPath != "sensors" {
		t.Fatalf("sensor page must use the existing IoT API: %+v", action)
	}
	flags := map[string]FlagDef{}
	for _, flag := range action.Flags {
		flags[flag.Name] = flag
	}
	if flags["page-size"].QueryName != "pageSize" || flags["page-size"].Default != 25 {
		t.Fatal("sensor pages must default to 25")
	}
	if flags["excluded-guids"].Type != "stringSlice" || flags["excluded-guids"].QueryName != "excludedGuids" {
		t.Fatal("sensor exclusions must use repeated public GUID query values")
	}
	first := "11111111-1111-4111-8111-111111111111"
	second := "22222222-2222-4222-8222-222222222222"
	query := appendQueryParameters("/api/iot/sensors", map[string]any{"excludedGuids": []string{first, second}})
	if strings.Count(query, "excludedGuids=") != 2 || !strings.Contains(query, first) || !strings.Contains(query, second) {
		t.Fatalf("exclusions must remain separate query values: %s", query)
	}
}

func TestIoTResourceMeterRoutesKeepTypedOwnerAndPaginatedHistory(t *testing.T) {
	const owner = "11111111-1111-4111-8111-111111111111"
	const meter = "22222222-2222-4222-8222-222222222222"
	for _, kind := range []string{"asset", "part", "tool"} {
		for _, name := range []string{"resource-meters", "resource-meter-history"} {
			action := findIoTAction(t, name)
			path, _ := buildRESTPath(findDomain("iot"), action, map[string]interface{}{
				"resourceType": kind, "resourceGuid": owner, "attributeDefinitionGuid": meter,
			})
			want := "/api/iot/resources/" + kind + "/" + owner + "/meters"
			if name == "resource-meter-history" {
				want += "/" + meter + "/history"
				flags := map[string]FlagDef{}
				for _, flag := range action.Flags {
					flags[flag.Name] = flag
				}
				if flags["page"].Default != 1 || flags["page-size"].QueryName != "pageSize" || flags["page-size"].Default != 50 {
					t.Fatal("resource history must preserve pagination query names and defaults")
				}
			}
			if action.HTTPMethod != "GET" || path != want {
				t.Errorf("%s %s = %s %s, want GET %s", kind, name, action.HTTPMethod, path, want)
			}
			for _, arg := range action.Args {
				if arg.Name != "resourceType" && arg.Type != "uuid" {
					t.Errorf("resource identifiers must be GUIDs: %+v", arg)
				}
			}
		}
	}
}

func TestIoTAlertWorkorderUsesOnlyTheSourceGuidAndMatchingRestResource(t *testing.T) {
	for name, method := range map[string]string{"alert-workorder": "GET", "alert-convert": "POST"} {
		action := findIoTAction(t, name)
		if action.HTTPMethod != method || action.RESTBasePath != "/api/iot" || action.RESTPath != "alerts/{alertGuid}/workorder" {
			t.Errorf("%s must mirror the alert workorder REST resource: %+v", name, action)
		}
		if len(action.Args) != 1 || action.Args[0].Name != "alertGuid" || action.Args[0].Type != "uuid" || !action.Args[0].Required || len(action.Flags) != 0 {
			t.Errorf("%s must take only a required source alert GUID", name)
		}
	}
}

func TestIoTNetworkClientRoutesAndRevision(t *testing.T) {
	domain := findDomain("iot")
	for _, name := range []string{"network-client-links", "network-client-link", "network-client-unlink"} {
		var selected Action
		for _, action := range domain.Actions {
			if action.Name == name {
				selected = action
			}
		}
		args := map[string]interface{}{"gatewayGuid": "11111111-1111-4111-8111-111111111111", "linkGuid": "22222222-2222-4222-8222-222222222222"}
		path, _ := buildRESTPath(domain, selected, args)
		want := "/api/iot/devices/11111111-1111-4111-8111-111111111111/network-clients/links"
		if name == "network-client-unlink" {
			want += "/22222222-2222-4222-8222-222222222222"
			if selected.HTTPMethod != "DELETE" || selected.Flags[0].QueryName != "revision" || !selected.Flags[0].Required {
				t.Fatal("unlink must carry the current revision as a required query parameter")
			}
		}
		if path != want {
			t.Errorf("%s path = %s, want %s", name, path, want)
		}
		for _, arg := range selected.Args {
			if arg.Type != "uuid" {
				t.Fatalf("%s must use public GUID arguments", name)
			}
		}
	}
}

func TestIoTTelemetryUsesGuidFiltersAndBoundedLimit(t *testing.T) {
	domain := findDomain("iot")
	var telemetry Action
	for _, action := range domain.Actions {
		if action.Name == "telemetry" {
			telemetry = action
		}
	}
	flags := map[string]FlagDef{}
	for _, flag := range telemetry.Flags {
		flags[flag.Name] = flag
	}
	for _, name := range []string{"device-guid", "asset-guid", "part-guid", "tool-guid", "attribute-definition-guid", "before-point-guid"} {
		if flags[name].Type != "string" {
			t.Errorf("%s must be a GUID string flag", name)
		}
	}
	if flags["limit"].Default != 100 {
		t.Errorf("telemetry limit default = %v, want 100", flags["limit"].Default)
	}
}

func TestIoTMonitoringDescriptionExposesOperationalHealth(t *testing.T) {
	domain := findDomain("iot")
	for _, action := range domain.Actions {
		if action.Name != "monitoring" {
			continue
		}
		for _, term := range []string{"freshness", "backlogs", "credentials"} {
			if !strings.Contains(action.Description, term) {
				t.Errorf("monitoring description must mention %q", term)
			}
		}
		return
	}
	t.Fatal("expected monitoring action")
}

func TestIoTCommandRoutesUseGuidOnlyPublicIdentities(t *testing.T) {
	domain := findDomain("iot")
	tests := []struct {
		actionName string
		arguments  map[string]any
		path       string
	}{
		{
			"command-definition-update",
			map[string]any{"definitionGuid": "definition-guid"},
			"/api/iot/commands/definitions/definition-guid",
		},
		{
			"command-request",
			map[string]any{"requestGuid": "request-guid"},
			"/api/iot/commands/requests/request-guid",
		},
		{
			"command-confirm",
			map[string]any{"requestGuid": "request-guid"},
			"/api/iot/commands/requests/request-guid/confirm",
		},
		{
			"command-approve",
			map[string]any{"requestGuid": "request-guid"},
			"/api/iot/commands/requests/request-guid/approve",
		},
		{
			"command-reject",
			map[string]any{"requestGuid": "request-guid"},
			"/api/iot/commands/requests/request-guid/reject",
		},
		{
			"command-cancel",
			map[string]any{"requestGuid": "request-guid"},
			"/api/iot/commands/requests/request-guid/cancel",
		},
	}

	for _, test := range tests {
		t.Run(test.actionName, func(t *testing.T) {
			action := findIoTAction(t, test.actionName)
			path, consumed := buildRESTPath(domain, action, test.arguments)
			if path != test.path {
				t.Fatalf("path = %q, want %q", path, test.path)
			}
			if len(consumed) != 1 {
				t.Fatalf("expected one consumed GUID arg, got %v", consumed)
			}
			if action.Args[0].Type != "uuid" ||
				!strings.HasSuffix(action.Args[0].Name, "Guid") {
				t.Fatalf("public route identity is not GUID-only: %+v", action.Args[0])
			}
		})
	}
}

// Every IoT action's URL is pinned to its backend [Route]. The four read actions used to
// declare no path, so each fell through to the bare domain base /api/iot, which no
// controller serves — `ut iot status` answered 404 for every tenant. A new action must be
// added here, or this test fails.
func TestIoTActionsRouteToTheirBackendControllers(t *testing.T) {
	domain := findDomain("iot")
	expected := map[string]string{
		"alerts":                         "/api/iot/alerts/summaries",
		"alert-get":                      "/api/iot/alerts/summaries/alert-guid",
		"device-alert-type-ignore":       "/api/iot/devices/device-guid/alerts/ignore",
		"device-alert-type-resume":       "/api/iot/devices/device-guid/alerts/resume",
		"offline-timeouts":               "/api/iot/offline-timeouts",
		"offline-timeout-device":         "/api/iot/offline-timeouts/devices/device-guid",
		"offline-timeout-tenant-set":     "/api/iot/offline-timeouts/tenant",
		"offline-timeout-tenant-clear":   "/api/iot/offline-timeouts/tenant",
		"offline-timeout-pipeline-set":   "/api/iot/offline-timeouts/pipelines/site-guid",
		"offline-timeout-pipeline-clear": "/api/iot/offline-timeouts/pipelines/site-guid",
		"offline-timeout-device-set":     "/api/iot/offline-timeouts/devices/device-guid",
		"offline-timeout-device-clear":   "/api/iot/offline-timeouts/devices/device-guid",
		"alert-workorder":                "/api/iot/alerts/alert-guid/workorder",
		"alert-convert":                  "/api/iot/alerts/alert-guid/workorder",
		"alert-by-workorder":             "/api/iot/alerts/by-workorder/workorder-guid",
		"alert-acknowledge":              "/api/iot/alerts/alert-guid/acknowledge",
		"alert-resolve":                  "/api/iot/alerts/alert-guid/resolve",
		"alert-bulk-resolve":             "/api/iot/alerts/bulk-resolve",
		"network-client-links":           "/api/iot/devices/gateway-guid/network-clients/links",
		"network-client-link":            "/api/iot/devices/gateway-guid/network-clients/links",
		"network-client-preview":         "/api/iot/devices/gateway-guid/network-clients/links/preview",
		"resource-meters":                "/api/iot/resources/part/resource-guid/meters",
		"resource-meter-history":         "/api/iot/resources/part/resource-guid/meters/attribute-guid/history",
		"network-client-unlink":          "/api/iot/devices/gateway-guid/network-clients/links/link-guid",
		"overview":                       "/api/iot/monitoring/telemetry/overview",
		"status":                         "/api/iot/environment",                 // TenantIoTSelfServiceController.GetStatus
		"monitoring":                     "/api/iot/monitoring",                  // IoTMonitoringController dashboard
		"telemetry":                      "/api/iot/monitoring/telemetry/points", // IoTMonitoringController.GetTelemetryPoints
		"rules":                          "/api/iot/rules",                       // IoTRuleController.Get
		"device-types":                   "/api/iot/device-types",                // IOTController.GetDeviceTypes
		"device-type-create":             "/api/iot/device-types",
		"device-type-update":             "/api/iot/device-types/type-guid",
		"device-type-archive":            "/api/iot/device-types/type-guid/archive",
		"device-type-restore":            "/api/iot/device-types/type-guid/restore",
		"sensor-archive":                 "/api/iot/sensors/sensor-guid/archive",
		"sensor-restore":                 "/api/iot/sensors/sensor-guid/restore",
		"sensors":                        "/api/iot/sensors",
		"devices":                        "/api/iot/devices",             // IOTController.GetDevices
		"device":                         "/api/iot/devices/device-guid", // IOTController.GetDeviceByGuid
		"device-create":                  "/api/iot/devices",             // IOTController.CreateDevice
		"device-update":                  "/api/iot/devices/device-guid", // IOTController.UpdateDeviceByGuid
		"device-archive":                 "/api/iot/devices/by-guid/device-guid/archive",
		"device-restore":                 "/api/iot/devices/by-guid/device-guid/restore",
		"device-keys":                    "/api/iot/devices/device-guid/api-keys", // IOTController.GetDeviceApiKeysByGuid
		"device-key-issue":               "/api/iot/devices/device-guid/api-keys", // IOTController.CreateDeviceApiKeyByGuid
		"device-key-revoke":              "/api/iot/api-keys/key-guid",            // IOTController.RevokeApiKeyByGuid
		"command-definitions":            "/api/iot/commands/definitions",
		"command-definition-history":     "/api/iot/commands/definitions/history",
		"command-definition-create":      "/api/iot/commands/definitions",
		"command-definition-update":      "/api/iot/commands/definitions/definition-guid",
		"command-control":                "/api/iot/commands/control",
		"command-control-update":         "/api/iot/commands/control",
		"command-preview":                "/api/iot/commands/requests/preview",
		"command-requests":               "/api/iot/commands/requests",
		"command-request":                "/api/iot/commands/requests/request-guid",
		"command-confirm":                "/api/iot/commands/requests/request-guid/confirm",
		"command-approve":                "/api/iot/commands/requests/request-guid/approve",
		"command-reject":                 "/api/iot/commands/requests/request-guid/reject",
		"command-cancel":                 "/api/iot/commands/requests/request-guid/cancel",
		"command-monitoring":             "/api/iot/commands/monitoring",
		// Component identity and collector generation actions (IOTController.ComponentIdentities).
		"source-generations":       "/api/iot/devices/source-guid/source-generations",
		"source-enroll":            "/api/iot/devices/source-guid/source-generations",
		"source-retire":            "/api/iot/devices/source-guid/source-generations/retire",
		"source-key-issue":         "/api/iot/devices/source-guid/api-keys",
		"physical-identities":      "/api/iot/devices/source-guid/identities",
		"physical-identity-review": "/api/iot/devices/source-guid/identities/review",
		"physical-identity-end":    "/api/iot/devices/source-guid/identities/identity-guid/end",
	}

	for _, action := range domain.Actions {
		want, ok := expected[action.Name]
		if !ok {
			t.Errorf("iot action %q has no pinned route; add it to this table", action.Name)
			continue
		}
		args := map[string]any{"definitionGuid": "definition-guid", "requestGuid": "request-guid", "alertGuid": "alert-guid", "workorderGuid": "workorder-guid",
			"deviceGuid": "device-guid", "deviceTypeGuid": "type-guid", "apiKeyGuid": "key-guid", "gatewayGuid": "gateway-guid", "linkGuid": "link-guid",
			"sourceGuid": "source-guid", "identityGuid": "identity-guid", "sensorGuid": "sensor-guid", "siteGuid": "site-guid",
			"resourceType": "part", "resourceGuid": "resource-guid", "attributeDefinitionGuid": "attribute-guid"}
		if path, _ := buildRESTPath(domain, action, args); path != want {
			t.Errorf("%s routes to %q, want %q", action.Name, path, want)
		}
		delete(expected, action.Name)
	}
	for missing := range expected {
		t.Errorf("missing iot action %q", missing)
	}
}

func TestIoTReadActionsAreGets(t *testing.T) {
	for _, name := range []string{"status", "monitoring", "telemetry", "rules"} {
		if method := findIoTAction(t, name).HTTPMethod; method != "GET" {
			t.Errorf("%s HTTPMethod = %q, want GET", name, method)
		}
	}
}

func TestIoTCommandMutationsMirrorIdempotencyHeaderInBody(t *testing.T) {
	for _, actionName := range []string{
		"command-definition-create",
		"command-definition-update",
		"command-control-update",
		"command-preview",
		"command-confirm",
		"command-approve",
		"command-reject",
		"command-cancel",
	} {
		action := findIoTAction(t, actionName)
		var found bool
		for _, flag := range action.Flags {
			if flag.Name != "idempotency-key" {
				continue
			}
			found = true
			if flag.HeaderName != "Idempotency-Key" ||
				flag.BodyName != "idempotencyKey" ||
				!flag.MirrorHeaderInBody ||
				!flag.Required {
				t.Fatalf("%s idempotency flag is not governed: %+v", actionName, flag)
			}
		}
		if !found {
			t.Fatalf("%s is missing the idempotency flag", actionName)
		}
	}
}

func TestIoTCommandPreviewUsesReviewedJSONFileAndConcurrency(t *testing.T) {
	action := findIoTAction(t, "command-preview")
	flags := make(map[string]FlagDef)
	for _, flag := range action.Flags {
		flags[flag.Name] = flag
	}
	parameters := flags["parameters-file"]
	if !parameters.JSONFile || parameters.BodyName != "parameters" || !parameters.Required {
		t.Fatalf("parameters-file must carry a required reviewed JSON object: %+v", parameters)
	}
	expected := flags["expected-updated-at"]
	if expected.BodyName != "expectedUpdatedAt" || !expected.Required {
		t.Fatalf("preview must bind the exact device version: %+v", expected)
	}
}

func TestIoTCommandDefinitionListsSeparateActivePreviewFromConfigureHistory(t *testing.T) {
	active := findIoTAction(t, "command-definitions")
	history := findIoTAction(t, "command-definition-history")
	if active.RESTPath != "definitions" {
		t.Fatalf("active list path = %q, want definitions", active.RESTPath)
	}
	if history.RESTPath != "definitions/history" {
		t.Fatalf("history path = %q, want definitions/history", history.RESTPath)
	}
	for _, flag := range active.Flags {
		if flag.Name == "include-inactive" {
			t.Fatal("active preview list must not expose include-inactive")
		}
	}
}

func TestIoTCommandDefinitionUpdateExposesLifecycleEvidence(t *testing.T) {
	action := findIoTAction(t, "command-definition-update")
	flags := make(map[string]FlagDef)
	for _, flag := range action.Flags {
		flags[flag.Name] = flag
	}
	if flags["is-active"].Default != true || flags["is-active"].BodyName != "isActive" {
		t.Fatalf("is-active must preserve active revisions by default: %+v", flags["is-active"])
	}
	if flags["lifecycle-reason"].BodyName != "lifecycleReason" {
		t.Fatalf("lifecycle-reason must bind durable lifecycle evidence: %+v", flags["lifecycle-reason"])
	}
}

func findIoTAction(t *testing.T, name string) Action {
	t.Helper()
	domain := findDomain("iot")
	if domain == nil {
		t.Fatal("expected iot domain to be registered")
	}
	for _, action := range domain.Actions {
		if action.Name == name {
			return action
		}
	}
	t.Fatalf("expected iot action %q", name)
	return Action{}
}

// The REST device model always applies isActive, so an update without --is-active would
// silently deactivate the device; the flag must be required, never defaulted.
func TestIoTDeviceUpdateRequiresIsActiveAndName(t *testing.T) {
	action := findIoTAction(t, "device-update")
	required := map[string]bool{}
	for _, flag := range action.Flags {
		if flag.Required {
			required[flag.Name] = true
		}
		if flag.Default != nil {
			t.Errorf("device-update flag %q must not have a default", flag.Name)
		}
	}
	for _, name := range []string{"name", "is-active"} {
		if !required[name] {
			t.Errorf("device-update flag %q must be required", name)
		}
	}
	if action.HTTPMethod != "PUT" {
		t.Errorf("device-update HTTPMethod = %q, want PUT", action.HTTPMethod)
	}
}

func TestIoTDeviceKeyActionsUseGuidArgsAndTheRestMethods(t *testing.T) {
	cases := map[string]string{"device-keys": "GET", "device-key-issue": "POST", "device-key-revoke": "DELETE"}
	for name, method := range cases {
		action := findIoTAction(t, name)
		if action.HTTPMethod != method {
			t.Errorf("%s HTTPMethod = %q, want %q", name, action.HTTPMethod, method)
		}
		if len(action.Args) != 1 || action.Args[0].Type != "uuid" || !action.Args[0].Required {
			t.Errorf("%s must take exactly one required GUID argument", name)
		}
	}
}

func TestIoTDeviceActionsExposeTheRoomFlag(t *testing.T) {
	for _, name := range []string{"device-create", "device-update"} {
		action := findIoTAction(t, name)
		var room FlagDef
		for _, flag := range action.Flags {
			if flag.Name == "location-floor-guid" {
				room = flag
			}
		}
		if room.Name == "" {
			t.Fatalf("%s must expose --location-floor-guid", name)
		}
		if room.BodyName != "locationFloorGuid" || room.Type != "uuid" || room.Required {
			t.Errorf("%s --location-floor-guid = %+v, want optional uuid bound to locationFloorGuid", name, room)
		}
	}
}

func TestIoTClientIPAndSourceMarkerContracts(t *testing.T) {
	domain := findDomain("iot")
	for _, action := range domain.Actions {
		if action.Name != "network-client-link" {
			continue
		}
		fields := map[string]FlagDef{}
		for _, flag := range action.Flags {
			fields[flag.Name] = flag
		}
		if fields["mac-address"].Required || fields["ip-address"].BodyName != "ipAddress" {
			t.Fatal("manual IP linking must not require or invent a MAC address")
		}
	}
	found := false
	for _, flag := range iotDeviceDetailFlags() {
		if flag.Name == "data-source-kind" && flag.BodyName == "dataSourceKind" {
			found = true
		}
	}
	if !found {
		t.Fatal("device create/update must expose the incoming-source marker")
	}
}
