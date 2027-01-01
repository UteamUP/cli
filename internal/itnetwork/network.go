// Package itnetwork holds the read-only network checks of an approved UteamUP server agent
// (UTE-6858). It knows nothing about transport: the agent receives a Plan in its own outbound
// exchange, calls Measure, and sends what Report.For still allows. Nothing here listens, writes
// to a device, runs a command, follows a redirect or uses a password or SNMP community.
package itnetwork

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"time"
)

const (
	maxDevices    = 32
	maxCandidates = 256
	checkTimeout  = 3 * time.Second
	checkPause    = 250 * time.Millisecond
	// The server asks for devices it heard from longest ago first, so the ones that do not fit
	// in one round come first in the next.
	measureBudget = 45 * time.Second
	// A plaintext exception that ends while a report is on its way would make the server refuse
	// the whole report.
	expiryMargin = 2 * time.Minute
)

// Status values of the server. Unknown means "not measured" and is never a fault of the device.
const (
	Unknown     = "unknown"
	Healthy     = "healthy"
	Warning     = "warning"
	Critical    = "critical"
	Unreachable = "unreachable"
)

// Plan is what the server allows this reader to check right now.
type Plan struct {
	Devices   []Device `json:"devices"`
	Discovery *Search  `json:"discovery"`
}

// Device is one check chosen by a person.
type Device struct {
	GUID             string     `json:"deviceGuid"`
	Revision         string     `json:"revision"`
	Host             string     `json:"hostOrIp"`
	StableIdentifier *string    `json:"stableIdentifier"`
	Protocol         string     `json:"protocol"`
	Port             *int       `json:"port"`
	SecurityLevel    *string    `json:"snmpSecurityLevel"`
	ExceptionUntil   *time.Time `json:"snmpExceptionUntilUtc"`
	EdgeBridgeOnly   bool       `json:"isEdgeBridgeOnly"`
}

// Search asks which devices this server already knows on one network.
type Search struct {
	JobGUID   string    `json:"jobGuid"`
	Network   string    `json:"targetCidr"`
	ExpiresAt time.Time `json:"expiresAtUtc"`
}

// Report is the "network" part of a server reading.
type Report struct {
	Devices   []Observation `json:"devices,omitempty"`
	Discovery *SearchResult `json:"discovery,omitempty"`
}

// Observation is one result, tied to the revision it was measured for.
type Observation struct {
	GUID             string  `json:"deviceGuid"`
	Revision         string  `json:"revision"`
	Host             string  `json:"hostOrIp"`
	StableIdentifier *string `json:"stableIdentifier,omitempty"`
	Status           string  `json:"status"`
}

// SearchResult holds suggestions only. A person decides whether any of them is added.
type SearchResult struct {
	JobGUID    string      `json:"jobGuid"`
	Candidates []Candidate `json:"candidates"`
	Failed     bool        `json:"failed"`
}

// Candidate is a device found in the local neighbor table.
type Candidate struct {
	Host             string `json:"hostOrIp"`
	StableIdentifier string `json:"stableIdentifier"`
	Kind             string `json:"kind"`
	VendorProfile    string `json:"vendorProfile"`
}

// LocalAddress accepts only a private IPv4 address in its usual form.
func LocalAddress(value string) bool {
	address, err := netip.ParseAddr(value)
	return err == nil && address.Is4() && address.IsPrivate() && address.String() == value
}

// LocalNetwork accepts only a private IPv4 network from /24 to /32, written from its first address.
func LocalNetwork(value string) bool {
	network, err := netip.ParsePrefix(value)
	return err == nil && network.Bits() >= 24 && LocalAddress(network.Addr().String()) &&
		network.Masked() == network && network.String() == value
}

// permitted repeats the server's rules, so a wrong plan can never widen what is checked.
func (d Device) permitted(now time.Time) bool {
	if !LocalAddress(d.Host) || d.Port != nil && (*d.Port < 1 || *d.Port > 65535) {
		return false
	}
	switch d.Protocol {
	case "ping", "http", "https", "tls":
		return true
	case "snmpV3":
		return d.SecurityLevel != nil && *d.SecurityLevel == "authPriv"
	case "snmpV2c":
		return d.ExceptionUntil != nil && d.ExceptionUntil.After(now.Add(expiryMargin))
	}
	return false
}

// neighbor is one entry of the operating system's own address table.
type neighbor struct {
	address netip.Addr
	mac     net.HardwareAddr
}

type probes struct {
	check     func(context.Context, Device) string
	neighbors func() ([]neighbor, error)
	pause     time.Duration
}

// Measure checks the devices of plan one at a time. Devices it had no time for are left out.
func Measure(ctx context.Context, plan Plan) Report {
	return probes{check: check, neighbors: neighbors, pause: checkPause}.measure(ctx, plan, time.Now())
}

func (p probes) measure(ctx context.Context, plan Plan, now time.Time) Report {
	ctx, cancel := context.WithTimeout(ctx, measureBudget)
	defer cancel()
	var report Report
	for i, device := range plan.Devices[:min(len(plan.Devices), maxDevices)] {
		if !device.permitted(now) {
			continue
		}
		if i > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(p.pause):
			}
		}
		if ctx.Err() != nil {
			break
		}
		status := p.check(ctx, device)
		if ctx.Err() != nil {
			break // An interrupted check says nothing about the device.
		}
		report.Devices = append(report.Devices, Observation{GUID: device.GUID, Revision: device.Revision,
			Host: device.Host, Status: status})
	}
	search := plan.Discovery
	if search != nil && (!search.ExpiresAt.After(now) || !LocalNetwork(search.Network)) {
		search = nil
	}
	if len(report.Devices) == 0 && search == nil {
		return report
	}
	known, err := p.neighbors()
	if search != nil {
		report.Discovery = suggest(*search, known, err)
	}
	// A checked device is in the table by now. Another network card at the same address means
	// that the answer came from a different device.
	for i := range report.Devices {
		reading := &report.Devices[i]
		at := slices.IndexFunc(plan.Devices, func(d Device) bool { return d.GUID == reading.GUID })
		expected := plan.Devices[at].StableIdentifier
		if expected == nil {
			continue
		}
		want, err := net.ParseMAC(*expected)
		if err != nil {
			continue // A serial number. Nothing here can read it.
		}
		for _, n := range known {
			if n.address.String() != reading.Host {
				continue
			}
			if slices.Equal(n.mac, want) {
				reading.StableIdentifier = expected
			} else {
				reading.Status = Unknown
			}
		}
	}
	return report
}

// suggest reads the table this server already has. It sends nothing to the network.
func suggest(search Search, known []neighbor, err error) *SearchResult {
	result := &SearchResult{JobGUID: search.JobGUID, Candidates: []Candidate{}, Failed: err != nil}
	if err != nil {
		return result
	}
	network := netip.MustParsePrefix(search.Network)
	seen := map[netip.Addr]bool{}
	for _, n := range known {
		if len(n.mac) != 6 || n.mac[0]&1 != 0 || slices.Equal(n.mac, make(net.HardwareAddr, 6)) { // broadcast, multicast or no answer yet
			continue
		}
		if !network.Contains(n.address) || !LocalAddress(n.address.String()) || seen[n.address] || len(result.Candidates) == maxCandidates {
			continue
		}
		seen[n.address] = true
		found := Candidate{Host: n.address.String(), StableIdentifier: n.mac.String(), Kind: Unknown, VendorProfile: "generic"}
		switch n.mac.String()[:8] {
		case "00:11:32", "90:09:d0":
			found.Kind, found.VendorProfile = "nas", "synology"
		case "24:5e:be", "00:08:9b":
			found.Kind, found.VendorProfile = "nas", "qnap"
		}
		result.Candidates = append(result.Candidates, found)
	}
	return result
}

// For keeps only what the newest plan still asks for, or returns nil when nothing is left.
// The server refuses a whole reading if one device in it changed after it was measured, so call
// this with the plan of the same challenge that the reading is sent with.
func (r Report) For(latest Plan, now time.Time) *Report {
	var kept Report
	for _, reading := range r.Devices {
		if slices.ContainsFunc(latest.Devices, func(d Device) bool {
			return d.GUID == reading.GUID && d.Revision == reading.Revision && d.permitted(now)
		}) {
			kept.Devices = append(kept.Devices, reading)
		}
	}
	if r.Discovery != nil && latest.Discovery != nil && r.Discovery.JobGUID == latest.Discovery.JobGUID {
		kept.Discovery = r.Discovery
	}
	if kept.Devices == nil && kept.Discovery == nil {
		return nil
	}
	return &kept
}
