package registry

import (
	"maps"
	"net/http"
	"testing"
	"time"
)

func TestITDeviceCommandsUseTheDeviceRoutes(t *testing.T) {
	const other = stakeholderNoticeTestItemGUID
	tests := []struct {
		args         []string
		method, path string
		body         map[string]any
	}{
		{[]string{"status", codingTestGUID}, http.MethodGet, "/api/itmanagement/devices/" + codingTestGUID, nil},
		{[]string{"test", codingTestGUID}, http.MethodPost, "/api/itmanagement/devices/" + codingTestGUID + "/test", nil},
		{[]string{"discovery", codingTestGUID}, http.MethodGet, "/api/itmanagement/devices/discover/" + codingTestGUID, nil},
		{[]string{"discover", "192.168.1.0/24", "--reader-guid", codingTestGUID, "--rate-limit-ms", "750"},
			http.MethodPost, "/api/itmanagement/devices/discover",
			map[string]any{"targetCidr": "192.168.1.0/24", "readerGuid": codingTestGUID, "rateLimitMs": 750.0}},
		// Nothing about SNMP is sent here, so the server applies snmpV3 with authPriv.
		{[]string{"add", "--name", "NAS", "--host", "192.168.1.20", "--reader-guid", codingTestGUID},
			http.MethodPost, "/api/itmanagement/devices",
			map[string]any{"name": "NAS", "hostOrIp": "192.168.1.20", "readerGuid": codingTestGUID}},
		{[]string{"add", "--name", "Old switch", "--host", "10.0.0.2", "--reader-guid", codingTestGUID, "--fallback-reader-guid", other,
			"--kind", "switch", "--vendor-profile", "generic", "--protocol", "snmpV2c", "--port", "161", "--edgebridge-only",
			"--stable-identifier", "00:11:32:00:00:01", "--acknowledge-plaintext", "--plaintext-until", "2999-01-01T00:00:00Z"},
			http.MethodPost, "/api/itmanagement/devices",
			map[string]any{"name": "Old switch", "hostOrIp": "10.0.0.2", "readerGuid": codingTestGUID, "fallbackReaderGuid": other,
				"kind": "switch", "vendorProfile": "generic", "protocol": "snmpV2c", "port": 161.0, "isEdgeBridgeOnly": true,
				"stableIdentifier": "00:11:32:00:00:01", "snmpSecurityWarningAcknowledged": true, "snmpExceptionUntilUtc": "2999-01-01T00:00:00Z"}},
	}
	for _, test := range tests {
		request, err := runCodingCommand(t, "itmanagement", append([]string{"device"}, test.args...)...)
		if err != nil || request == nil {
			t.Errorf("%v: %v", test.args, err)
			continue
		}
		if request.method != test.method || request.path != test.path || len(request.query) != 0 || !maps.Equal(request.body, test.body) {
			t.Errorf("%v sent %s %s %v %v", test.args, request.method, request.path, request.query, request.body)
		}
	}

	request, err := runCodingCommand(t, "itmanagement", "device", "list", "--page", "2", "--page-size", "100")
	if err != nil || request == nil {
		t.Fatalf("list: %v", err)
	}
	if request.path != "/api/itmanagement/devices" || request.query.Get("page") != "2" || request.query.Get("pageSize") != "100" {
		t.Errorf("list sent %s %v", request.path, request.query)
	}
}

func TestITDeviceCommandsRejectBadInputBeforeSending(t *testing.T) {
	add := func(host string, more ...string) []string {
		return append([]string{"add", "--name", "x", "--host", host, "--reader-guid", codingTestGUID}, more...)
	}
	discover := func(network string, more ...string) []string {
		return append([]string{"discover", network, "--reader-guid", codingTestGUID}, more...)
	}
	for _, args := range [][]string{
		{"list", "--page", "0"}, {"list", "--page-size", "101"},
		{"status", "nas"}, {"status", emptyUUIDValue}, {"test", "nas"}, {"discovery", "nas"},
		{"discover", "192.168.1.0/24"},
		discover("192.168.0.0/16"), discover("8.8.8.0/24"), discover("192.168.1.9/24"),
		discover("192.168.1.0/24", "--rate-limit-ms", "100"), discover("192.168.1.0/24", "--rate-limit-ms", "2001"),
		{"add", "--name", "x", "--host", "192.168.1.2"},
		add("8.8.8.8"), add("nas.local"), add("192.168.1.2:80"), add("192.168.1.2", "--port", "0"), add("192.168.1.2", "--port", "65536"),
		add("192.168.1.2", "--fallback-reader-guid", codingTestGUID),
		add("192.168.1.2", "--protocol", "snmpV1", "--acknowledge-plaintext", "--plaintext-until", "2999-01-01T00:00:00Z"),
		add("192.168.1.2", "--protocol", "snmpV2c"),
		add("192.168.1.2", "--protocol", "snmpV2c", "--acknowledge-plaintext"),
		add("192.168.1.2", "--protocol", "snmpV2c", "--plaintext-until", "2999-01-01T00:00:00Z"),
		add("192.168.1.2", "--protocol", "snmpV2c", "--acknowledge-plaintext", "--plaintext-until", "2020-01-01T00:00:00Z"),
		add("192.168.1.2", "--protocol", "snmpV2c", "--acknowledge-plaintext", "--plaintext-until", "2999-01-01T00:00:00+01:00"),
		add("192.168.1.2", "--acknowledge-plaintext"),
	} {
		request, err := runCodingCommand(t, "itmanagement", append([]string{"device"}, args...)...)
		if err == nil || request != nil {
			t.Errorf("%v: error = %v, request = %+v; want an error and no request", args, err, request)
		}
	}
}

func TestITDeviceTestWaitsForAFreshReading(t *testing.T) {
	first := map[string]any{"deviceGuid": codingTestGUID, "requestedAtUtc": "2027-01-01T12:00:00.5Z", "status": "healthy"}
	tests := map[string]struct {
		latest       map[string]any
		done, failed bool
	}{
		"still waiting":  {map[string]any{"testRequestedAtUtc": "2027-01-01T12:00:00.5Z", "status": "healthy", "lastPolledAtUtc": "2027-01-01T11:59:00Z"}, false, false},
		"fresh":          {map[string]any{"testRequestedAtUtc": nil, "lastPolledAtUtc": "2027-01-01T12:01:00Z", "status": "unknown"}, true, false},
		"device changed": {map[string]any{"testRequestedAtUtc": nil, "lastPolledAtUtc": nil}, false, true},
		"old reading":    {map[string]any{"testRequestedAtUtc": nil, "lastPolledAtUtc": "2027-01-01T11:59:00Z"}, false, true},
	}
	for name, test := range tests {
		if done, err := itDeviceTested(first, test.latest); done != test.done || (err != nil) != test.failed {
			t.Errorf("%s: done = %v, error = %v", name, done, err)
		}
	}
}

// No device command may ask for a password, a community or a key.
func TestITDeviceCommandsTakeNoCredentials(t *testing.T) {
	allowed := map[string]bool{"name": true, "host": true, "reader-guid": true, "fallback-reader-guid": true, "stable-identifier": true,
		"kind": true, "vendor-profile": true, "protocol": true, "port": true, "edgebridge-only": true, "acknowledge-plaintext": true,
		"plaintext-until": true, "page": true, "page-size": true, "rate-limit-ms": true, "wait": true}
	for _, action := range itDeviceActions() {
		for _, flag := range action.Flags {
			if !allowed[flag.Name] {
				t.Errorf("device %s has an unreviewed flag --%s", action.Name, flag.Name)
			}
		}
		if err := validateITDevice(action, map[string]any{}, time.Now()); (action.Name == "add" || action.Name == "discover") != (err != nil) {
			t.Errorf("device %s without input: %v", action.Name, err)
		}
	}
}
