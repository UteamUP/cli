package registry

import (
	"fmt"
	"strings"
	"time"

	"github.com/uteamup/cli/internal/itnetwork"
)

var (
	itDeviceKinds = []string{"unknown", "switch", "router", "firewall", "nas", "hypervisor", "printer", "ups",
		"legacyUnix", "bsd", "other", "wireless", "camera"}
	itDeviceVendors = []string{"generic", "synology", "qnap", "trueNas", "esxi", "proxmox", "hyperV", "pfSense",
		"aix", "solaris", "ibmI"}
	// SNMP v1 is left out on purpose: the server refuses it because it is always plaintext.
	itDeviceProtocols = []string{"snmpV3", "snmpV2c", "ping", "http", "https", "tls"}
)

// itDeviceActions mirrors ITManagementNetworkDeviceController. The server never contacts a device:
// an approved reader with the "network" read turned on does, and answers on its next round.
func itDeviceActions() []Action {
	device := []ArgDef{{Name: "device-guid", BodyName: "deviceGuid", Description: "Device GUID", Type: "non-empty-uuid", Required: true}}
	return []Action{
		{
			Group:       "device",
			Name:        "list",
			Description: "List monitored network devices; unknown means no fresh reading, not healthy",
			ToolName:    "UteamupITManagementDeviceList",
			HTTPMethod:  "GET",
			RESTPath:    "devices",
			Flags: []FlagDef{
				{Name: "page", Description: "Page number", Type: "int", Default: 1},
				{Name: "page-size", BodyName: "pageSize", Description: "Page size (1-100)", Type: "int", Default: 50},
			},
			RejectExtraArgs: true,
		},
		{
			Group:           "device",
			Name:            "status",
			Description:     "Show one device's last reading, its active reader and why a status is unknown",
			ToolName:        "UteamupITManagementDeviceList",
			HTTPMethod:      "GET",
			RESTPath:        "devices/{deviceGuid}",
			Args:            device,
			RejectExtraArgs: true,
		},
		{
			Group:       "device",
			Name:        "add",
			Description: "Monitor a private IPv4 device read-only through an approved reader; never takes credentials",
			ToolName:    "UteamupITManagementDeviceAdd",
			HTTPMethod:  "POST",
			RESTPath:    "devices",
			Flags: []FlagDef{
				{Name: "name", Description: "Device name (up to 200 characters)", Type: "string", Required: true},
				{Name: "host", BodyName: "hostOrIp", Description: "Private IPv4 address, for example 192.168.1.20", Type: "string", Required: true},
				{Name: "reader-guid", BodyName: "readerGuid", Description: "Approved server agent GUID with the network read turned on", Type: "non-empty-uuid", Required: true},
				{Name: "fallback-reader-guid", BodyName: "fallbackReaderGuid", Description: "Second approved agent that takes over when the first one is silent", Type: "non-empty-uuid"},
				{Name: "stable-identifier", BodyName: "stableIdentifier", Description: "MAC address or serial number that stays when the address changes", Type: "string"},
				{Name: "kind", Description: "Kind of device (default unknown)", Type: "string", AllowedValues: itDeviceKinds},
				{Name: "vendor-profile", BodyName: "vendorProfile", Description: "Vendor profile (default generic)", Type: "string", AllowedValues: itDeviceVendors},
				{Name: "protocol", Description: "How the reader checks the device (default snmpV3 with authPriv)", Type: "string", AllowedValues: itDeviceProtocols},
				{Name: "port", Description: "Port, when it is not the usual one (1-65535)", Type: "int"},
				{Name: "edgebridge-only", BodyName: "isEdgeBridgeOnly", Description: "The device is on a closed network behind EdgeBridge", Type: "bool"},
				{Name: "acknowledge-plaintext", BodyName: "snmpSecurityWarningAcknowledged", Description: "Accept that snmpV2c sends data in plaintext for this device", Type: "bool"},
				{Name: "plaintext-until", BodyName: "snmpExceptionUntilUtc", Description: "UTC time when the snmpV2c exception ends, for example 2027-02-01T00:00:00Z", Type: "string"},
			},
			RejectExtraArgs: true,
		},
		{
			Group:       "device",
			Name:        "test",
			Description: "Ask the reader for a fresh reading; shows the previous status unless you pass --wait",
			ToolName:    "UteamupITManagementDeviceTest",
			HTTPMethod:  "POST",
			RESTPath:    "devices/{deviceGuid}/test",
			Args:        device,
			Flags: []FlagDef{
				{Name: "wait", Description: "Wait up to 10 minutes for the fresh reading and show it", Type: "bool", LocalOnly: true},
			},
			PollWaitFlag:        "wait",
			PollPath:            "devices/{deviceGuid}",
			PollIdentifierField: "deviceGuid",
			pollDone:            itDeviceTested,
			RejectExtraArgs:     true,
		},
		{
			Group:       "device",
			Name:        "discover",
			Description: "Ask a reader which devices it already knows on one private network; adds nothing",
			ToolName:    "UteamupITManagementDeviceDiscover",
			HTTPMethod:  "POST",
			RESTPath:    "devices/discover",
			Args:        []ArgDef{{Name: "cidr", BodyName: "targetCidr", Description: "Private IPv4 network, /24 to /32, for example 192.168.1.0/24", Type: "string", Required: true}},
			Flags: []FlagDef{
				{Name: "reader-guid", BodyName: "readerGuid", Description: "Approved server agent GUID with the network read turned on", Type: "non-empty-uuid", Required: true},
				{Name: "rate-limit-ms", BodyName: "rateLimitMs", Description: "Shortest pause between checks in milliseconds (250-2000, default 500)", Type: "int"},
				{Name: "wait", Description: "Wait up to 10 minutes for the suggestions and show them", Type: "bool", LocalOnly: true},
			},
			PollWaitFlag:         "wait",
			PollPath:             "devices/discover/{guid}",
			PollIdentifierField:  "guid",
			PollStatusField:      "status",
			PollTerminalStatuses: []string{"completed", "failed"},
			RejectExtraArgs:      true,
		},
		{
			Group:           "device",
			Name:            "discovery",
			Description:     "Show the suggestions of one discovery to review before adding any",
			ToolName:        "UteamupITManagementDeviceDiscovery",
			HTTPMethod:      "GET",
			RESTPath:        "devices/discover/{jobGuid}",
			Args:            []ArgDef{{Name: "job-guid", BodyName: "jobGuid", Description: "Discovery GUID", Type: "non-empty-uuid", Required: true}},
			RejectExtraArgs: true,
		},
	}
}

// itDeviceTested tells a fresh reading from the previous one. The request also disappears when
// someone edits the device, and then no reading follows.
func itDeviceTested(first, latest map[string]any) (bool, error) {
	if latest["testRequestedAtUtc"] != nil {
		return false, nil
	}
	requested, err := time.Parse(time.RFC3339Nano, fmt.Sprint(first["requestedAtUtc"]))
	if err != nil {
		return false, fmt.Errorf("the server did not say when the test was requested")
	}
	polled, err := time.Parse(time.RFC3339Nano, fmt.Sprint(latest["lastPolledAtUtc"]))
	if err != nil || polled.Before(requested) {
		return false, fmt.Errorf("the device was changed before the reader answered; run the test again")
	}
	return true, nil
}

// validateITDevice repeats the server's rules so a mistake is explained before anything is sent.
func validateITDevice(action Action, args map[string]any, now time.Time) error {
	if action.Group != "device" || !strings.HasPrefix(action.ToolName, "UteamupITManagementDevice") {
		return nil
	}
	outside := func(field string, low, high int) bool {
		value, given := args[field].(int)
		return given && (value < low || value > high)
	}
	switch action.Name {
	case "list":
		if outside("page", 1, 100000) || outside("pageSize", 1, 100) {
			return fmt.Errorf("--page starts at 1 and --page-size must be 1-100")
		}
	case "discover":
		if network, _ := args["targetCidr"].(string); !itnetwork.LocalNetwork(network) {
			return fmt.Errorf("choose a private IPv4 network from /24 to /32 that starts on its own first address, for example 192.168.1.0/24")
		}
		if outside("rateLimitMs", 250, 2000) {
			return fmt.Errorf("--rate-limit-ms must be 250-2000")
		}
	case "add":
		if host, _ := args["hostOrIp"].(string); !itnetwork.LocalAddress(host) {
			return fmt.Errorf("--host must be a private IPv4 address without a name, port or URL, for example 192.168.1.20")
		}
		if outside("port", 1, 65535) {
			return fmt.Errorf("--port must be 1-65535")
		}
		if args["fallbackReaderGuid"] != nil && strings.EqualFold(fmt.Sprint(args["readerGuid"]), fmt.Sprint(args["fallbackReaderGuid"])) {
			return fmt.Errorf("choose two different readers")
		}
		until, hasUntil := args["snmpExceptionUntilUtc"].(string)
		acknowledged, _ := args["snmpSecurityWarningAcknowledged"].(bool)
		if args["protocol"] != "snmpV2c" {
			if hasUntil || acknowledged {
				return fmt.Errorf("--acknowledge-plaintext and --plaintext-until only apply to --protocol snmpV2c")
			}
			return nil
		}
		end, err := time.Parse(time.RFC3339, until)
		if !acknowledged || err != nil || !strings.HasSuffix(until, "Z") || !end.After(now) {
			return fmt.Errorf("snmpV2c sends data in plaintext; prefer snmpV3, or pass --acknowledge-plaintext and a future UTC time in --plaintext-until")
		}
	}
	return nil
}
