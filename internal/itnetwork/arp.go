package itnetwork

import (
	"net"
	"net/netip"
	"strconv"
	"strings"
)

// parseARP reads the text of /proc/net/arp: address, type, flags, MAC, mask and device.
func parseARP(table string) []neighbor {
	var found []neighbor
	for line := range strings.Lines(table) {
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		address, err := netip.ParseAddr(fields[0])
		if err != nil {
			continue // the heading
		}
		flags, err := strconv.ParseUint(fields[2], 0, 32)
		const complete = 2
		if err != nil || flags&complete == 0 {
			continue
		}
		if mac, err := net.ParseMAC(fields[3]); err == nil {
			found = append(found, neighbor{address, mac})
		}
	}
	return found
}
