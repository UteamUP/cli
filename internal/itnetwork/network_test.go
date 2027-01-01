package itnetwork

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

var now = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func at(address, mac string) neighbor {
	parsed, err := net.ParseMAC(mac)
	if err != nil {
		panic(err)
	}
	return neighbor{netip.MustParseAddr(address), parsed}
}

func fake(check func(Device) string, table ...neighbor) probes {
	return probes{
		check:     func(_ context.Context, d Device) string { return check(d) },
		neighbors: func() ([]neighbor, error) { return table, nil },
	}
}

func TestOnlyPrivateAddressesAndSmallNetworksAreLocal(t *testing.T) {
	for _, good := range []string{"10.0.0.1", "172.16.0.1", "172.31.255.1", "192.168.1.20"} {
		if !LocalAddress(good) {
			t.Errorf("%s refused", good)
		}
	}
	for _, bad := range []string{"", "8.8.8.8", "172.32.0.1", "127.0.0.1", "169.254.1.1", "192.168.1", "192.168.001.1",
		"192.168.1.1:80", "http://192.168.1.1", "nas.local", "fd00::1", "::ffff:192.168.1.1"} {
		if LocalAddress(bad) {
			t.Errorf("%s accepted", bad)
		}
	}
	for _, good := range []string{"192.168.1.0/24", "10.0.0.128/25", "10.0.0.7/32"} {
		if !LocalNetwork(good) {
			t.Errorf("%s refused", good)
		}
	}
	for _, bad := range []string{"", "192.168.1.0/23", "192.168.1.1/24", "8.8.8.0/24", "192.168.1.0", "192.168.1.0/024", "fd00::/64"} {
		if LocalNetwork(bad) {
			t.Errorf("%s accepted", bad)
		}
	}
}

func TestMeasureChecksOnlyPermittedDevices(t *testing.T) {
	plan := Plan{Devices: []Device{
		{GUID: "ping", Revision: "r1", Host: "192.168.1.2", Protocol: "ping"},
		{GUID: "public", Host: "8.8.8.8", Protocol: "ping"},
		{GUID: "port", Host: "192.168.1.3", Protocol: "http", Port: ptr(70000)},
		{GUID: "v1", Host: "192.168.1.4", Protocol: "snmpV1"},
		{GUID: "weak", Host: "192.168.1.5", Protocol: "snmpV3", SecurityLevel: ptr("noAuthNoPriv")},
		{GUID: "v3", Host: "192.168.1.6", Protocol: "snmpV3", SecurityLevel: ptr("authPriv")},
		{GUID: "endless", Host: "192.168.1.7", Protocol: "snmpV2c"},
		{GUID: "expired", Host: "192.168.1.8", Protocol: "snmpV2c", ExceptionUntil: ptr(now.Add(time.Minute))},
		{GUID: "v2c", Host: "192.168.1.9", Protocol: "snmpV2c", ExceptionUntil: ptr(now.Add(time.Hour))},
	}}
	var checked []string
	report := fake(func(d Device) string { checked = append(checked, d.GUID); return Healthy }).measure(t.Context(), plan, now)
	if got := strings.Join(checked, ","); got != "ping,v3,v2c" || len(report.Devices) != 3 {
		t.Fatalf("checked %s, reported %+v", got, report.Devices)
	}
}

func TestMeasureLeavesOutWhatItCouldNotFinish(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	plan := Plan{Devices: []Device{
		{GUID: "a", Host: "192.168.1.2", Protocol: "ping"}, {GUID: "b", Host: "192.168.1.3", Protocol: "ping"},
	}}
	report := fake(func(d Device) string {
		if d.GUID == "b" {
			cancel()
		}
		return Healthy
	}).measure(ctx, plan, now)
	if len(report.Devices) != 1 || report.Devices[0].GUID != "a" {
		t.Fatalf("an interrupted check was reported: %+v", report.Devices)
	}
}

func TestAnotherDeviceAtTheSameAddressIsUnknown(t *testing.T) {
	device := func(guid, host string, id *string) Device {
		return Device{GUID: guid, Host: host, Protocol: "ping", StableIdentifier: id}
	}
	report := fake(func(Device) string { return Healthy },
		at("192.168.1.2", "00:11:32:00:00:01"), at("192.168.1.3", "00:11:32:00:00:02"), at("192.168.1.4", "00:11:32:00:00:03"),
	).measure(t.Context(), Plan{Devices: []Device{
		device("same", "192.168.1.2", ptr("00-11-32-00-00-01")),
		device("other", "192.168.1.3", ptr("00:11:32:ff:ff:ff")),
		device("serial", "192.168.1.4", ptr("SN-1")),
		device("routed", "192.168.9.9", ptr("00:11:32:00:00:09")),
	}}, now)
	same, other := report.Devices[0], report.Devices[1]
	// The server compares the identifier as text, so it goes back exactly as it came.
	if same.Status != Healthy || same.StableIdentifier == nil || *same.StableIdentifier != "00-11-32-00-00-01" {
		t.Errorf("same device = %+v", same)
	}
	if other.Status != Unknown || other.StableIdentifier != nil {
		t.Errorf("replaced device = %+v", other)
	}
	for _, unverified := range report.Devices[2:] {
		if unverified.Status != Healthy || unverified.StableIdentifier != nil {
			t.Errorf("unverified device = %+v", unverified)
		}
	}
}

func TestSearchSuggestsOnlyKnownDevicesOnTheChosenNetwork(t *testing.T) {
	plan := Plan{Discovery: &Search{JobGUID: "job", Network: "192.168.1.0/24", ExpiresAt: now.Add(time.Minute)}}
	p := fake(func(Device) string { t.Error("a search contacted a device"); return Unknown },
		at("192.168.1.5", "00:11:32:00:00:01"), at("192.168.1.5", "00:11:32:00:00:01"), at("192.168.1.6", "aa:bb:cc:00:00:01"),
		at("192.168.2.5", "aa:bb:cc:00:00:02"), at("192.168.1.255", "ff:ff:ff:ff:ff:ff"), at("192.168.1.7", "00:00:00:00:00:00"))
	got, err := json.Marshal(p.measure(t.Context(), plan, now))
	want := `{"discovery":{"jobGuid":"job","candidates":[` +
		`{"hostOrIp":"192.168.1.5","stableIdentifier":"00:11:32:00:00:01","kind":"nas","vendorProfile":"synology"},` +
		`{"hostOrIp":"192.168.1.6","stableIdentifier":"aa:bb:cc:00:00:01","kind":"unknown","vendorProfile":"generic"}],"failed":false}}`
	if err != nil || string(got) != want {
		t.Fatalf("got %s (%v)", got, err)
	}

	p.neighbors = func() ([]neighbor, error) { return nil, errors.New("no table") }
	got, _ = json.Marshal(p.measure(t.Context(), plan, now))
	if string(got) != `{"discovery":{"jobGuid":"job","candidates":[],"failed":true}}` {
		t.Errorf("an unreadable table = %s", got)
	}
	plan.Discovery.ExpiresAt = now
	if report := p.measure(t.Context(), plan, now); report.Discovery != nil {
		t.Error("an expired search was answered")
	}
}

func TestForDropsWhatChangedSinceItWasMeasured(t *testing.T) {
	device := func(guid, revision string) Device {
		return Device{GUID: guid, Revision: revision, Host: "192.168.1.2", Protocol: "ping"}
	}
	report := Report{
		Devices:   []Observation{{GUID: "kept", Revision: "1"}, {GUID: "edited", Revision: "1"}, {GUID: "removed", Revision: "1"}},
		Discovery: &SearchResult{JobGUID: "old"},
	}
	got := report.For(Plan{Devices: []Device{device("kept", "1"), device("edited", "2")}, Discovery: &Search{JobGUID: "new"}}, now)
	if got == nil || len(got.Devices) != 1 || got.Devices[0].GUID != "kept" || got.Discovery != nil {
		t.Fatalf("got %+v", got)
	}
	if report.For(Plan{}, now) != nil {
		t.Error("a withdrawn read still sends a report")
	}
}

// The names and values here are the ones ITNetworkPlan uses on the wire.
func TestPlanReadsTheServerContract(t *testing.T) {
	var plan Plan
	err := json.Unmarshal([]byte(`{"devices":[{"deviceGuid":"d","revision":"r","hostOrIp":"192.168.1.2","stableIdentifier":null,
		"protocol":"snmpV2c","vendorProfile":"generic","port":161,"snmpSecurityLevel":null,"snmpExceptionUntilUtc":"2027-01-02T00:00:00Z",
		"testRequested":true,"isEdgeBridgeOnly":true}],"discovery":{"jobGuid":"j","targetCidr":"192.168.1.0/24","rateLimitMs":500,
		"expiresAtUtc":"2027-01-01T12:15:00.1234567Z"}}`), &plan)
	if err != nil {
		t.Fatal(err)
	}
	if d := plan.Devices[0]; !d.permitted(now) || !d.EdgeBridgeOnly || *d.Port != 161 || plan.Discovery.ExpiresAt.IsZero() {
		t.Errorf("plan = %+v", plan)
	}
}

func TestDevicesThisAgentCannotReadAreUnknown(t *testing.T) {
	for _, d := range []Device{
		{Host: "192.168.1.2", Protocol: "snmpV3"}, {Host: "192.168.1.2", Protocol: "snmpV2c"},
		{Host: "192.168.1.2", Protocol: "ping", EdgeBridgeOnly: true},
	} {
		if got := check(t.Context(), d); got != Unknown {
			t.Errorf("%+v = %s", d, got)
		}
	}
}

func TestServiceCheckReadsOneAnswerAndFollowsNothing(t *testing.T) {
	var code, requests atomic.Int32
	code.Store(http.StatusOK)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Method != http.MethodGet || r.URL.Path != "/" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		w.Header().Set("Location", "/elsewhere")
		w.WriteHeader(int(code.Load()))
	})
	plain, secure := httptest.NewServer(handler), httptest.NewTLSServer(handler)
	defer plain.Close()
	defer secure.Close()
	plainAt, secureAt := plain.Listener.Addr().String(), secure.Listener.Addr().String()

	for status, want := range map[int32]string{200: Healthy, 302: Healthy, 401: Healthy, 503: Critical} {
		code.Store(status)
		requests.Store(0)
		if got := checkService(t.Context(), "http", plainAt); got != want || requests.Load() != 1 {
			t.Errorf("http %d = %s after %d requests, want %s", status, got, requests.Load(), want)
		}
	}
	code.Store(http.StatusOK)
	requests.Store(0)
	if got := checkService(t.Context(), "https", secureAt); got != Healthy || requests.Load() != 1 {
		t.Errorf("https = %s after %d requests", got, requests.Load())
	}
	if got := checkService(t.Context(), "tls", secureAt); got != Healthy || requests.Load() != 1 {
		t.Errorf("tls = %s, and it must not send a request", got)
	}
	if got := checkService(t.Context(), "tls", plainAt); got != Unknown {
		t.Errorf("tls against plain http = %s", got)
	}
	plain.Close()
	if got := checkService(t.Context(), "http", plainAt); got != Unreachable {
		t.Errorf("closed port = %s", got)
	}
}

func TestProblemsOnThisServerAreNotBlamedOnTheDevice(t *testing.T) {
	for _, err := range []error{syscall.EPERM, syscall.ENETUNREACH, syscall.ENETDOWN} {
		if got := notReached(t.Context(), &net.OpError{Op: "dial", Err: err}); got != Unknown {
			t.Errorf("%v = %s", err, got)
		}
	}
	if got := notReached(t.Context(), context.DeadlineExceeded); got != Unreachable {
		t.Errorf("a silent device = %s", got)
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if got := notReached(stopped, context.Canceled); got != Unknown {
		t.Errorf("a stopped agent = %s", got)
	}
}

func TestCertificateDates(t *testing.T) {
	for left, want := range map[time.Duration]string{-time.Hour: Critical, 24 * time.Hour: Warning, 90 * 24 * time.Hour: Healthy} {
		if got := certificateStatus(now.Add(left), now); got != want {
			t.Errorf("%s left = %s, want %s", left, got, want)
		}
	}
}

func TestParseARPSkipsIncompleteEntries(t *testing.T) {
	got := parseARP("IP address       HW type     Flags       HW address            Mask     Device\n" +
		"192.168.1.1      0x1         0x2         aa:bb:cc:00:00:01     *        eth0\n" +
		"192.168.1.2      0x1         0x0         00:00:00:00:00:00     *        eth0\n" +
		"broken\n")
	if len(got) != 1 || got[0].address.String() != "192.168.1.1" || got[0].mac.String() != "aa:bb:cc:00:00:01" {
		t.Errorf("got %+v", got)
	}
}
