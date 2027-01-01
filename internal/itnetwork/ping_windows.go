package itnetwork

import (
	"context"
	"encoding/binary"
	"net/netip"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	iphlpapi        = windows.NewLazySystemDLL("iphlpapi.dll")
	icmpCreateFile  = iphlpapi.NewProc("IcmpCreateFile")
	icmpSendEcho    = iphlpapi.NewProc("IcmpSendEcho")
	icmpCloseHandle = iphlpapi.NewProc("IcmpCloseHandle")
	getIPNetTable   = iphlpapi.NewProc("GetIpNetTable")
)

// IP_STATUS values that say the device did not answer. Others are problems on this server.
const (
	ipSuccess         = 0
	ipHostUnreachable = 11003
	ipRequestTimedOut = 11010
)

// ping sends one echo request through Windows, which needs no raw socket.
func ping(ctx context.Context, host string) string {
	if ctx.Err() != nil || icmpSendEcho.Find() != nil {
		return Unknown
	}
	handle, _, _ := icmpCreateFile.Call()
	if windows.Handle(handle) == windows.InvalidHandle {
		return Unknown
	}
	defer icmpCloseHandle.Call(handle)
	address := netip.MustParseAddr(host).As4()
	data := []byte("uteamup")
	reply := make([]byte, 256)
	count, _, callErr := icmpSendEcho.Call(handle, uintptr(binary.NativeEndian.Uint32(address[:])),
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 0,
		uintptr(unsafe.Pointer(&reply[0])), uintptr(len(reply)), uintptr(checkTimeout.Milliseconds()))
	var status uint32
	if count == 0 {
		code, ok := callErr.(syscall.Errno)
		if !ok || code == 0 {
			return Unknown
		}
		status = uint32(code)
	} else {
		status = binary.NativeEndian.Uint32(reply[4:]) // ICMP_ECHO_REPLY.Status
	}
	switch status {
	case ipSuccess:
		return Healthy
	case ipHostUnreachable, ipRequestTimedOut:
		return Unreachable
	}
	return Unknown
}
