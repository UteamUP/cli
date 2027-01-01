package itnetwork

import (
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const neighborRow = 24 // MIB_IPNETROW: index, length, address[8], IPv4 and type

// neighbors reads the ARP table with GetIpNetTable.
func neighbors() ([]neighbor, error) {
	if err := getIPNetTable.Find(); err != nil {
		return nil, err
	}
	size := uint32(16 << 10)
	for range 4 { // the table can grow between two calls
		table := make([]byte, size)
		code, _, _ := getIPNetTable.Call(uintptr(unsafe.Pointer(&table[0])), uintptr(unsafe.Pointer(&size)), 0)
		switch syscall.Errno(code) {
		case windows.ERROR_INSUFFICIENT_BUFFER:
			continue
		case windows.ERROR_NO_DATA:
			return nil, nil
		case 0:
			return parseNeighbors(table), nil
		default:
			return nil, syscall.Errno(code)
		}
	}
	return nil, errors.New("the neighbor table could not be read")
}

func parseNeighbors(table []byte) []neighbor {
	var found []neighbor
	rows := table[4:]
	for range binary.NativeEndian.Uint32(table) {
		if len(rows) < neighborRow {
			break
		}
		row := rows[:neighborRow]
		rows = rows[neighborRow:]
		const invalid = 2
		if binary.NativeEndian.Uint32(row[4:]) != 6 || binary.NativeEndian.Uint32(row[20:]) == invalid {
			continue
		}
		found = append(found, neighbor{netip.AddrFrom4([4]byte(row[16:20])), net.HardwareAddr(row[8:14])})
	}
	return found
}
