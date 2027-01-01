package itnetwork

import "os"

func neighbors() ([]neighbor, error) {
	table, err := os.ReadFile("/proc/net/arp")
	if err != nil {
		return nil, err
	}
	return parseARP(string(table)), nil
}
