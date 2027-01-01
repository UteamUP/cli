//go:build !windows

package itnetwork

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"net"
	"slices"
)

// ping sends one echo request. Without the right to do so the answer is Unknown.
func ping(ctx context.Context, host string) string {
	checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(checkCtx, "ip4:icmp", host)
	if err != nil {
		return notReached(ctx, err)
	}
	defer conn.Close()
	deadline, _ := checkCtx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return Unknown
	}
	request := echoRequest()
	if _, err = conn.Write(request); err != nil {
		return notReached(ctx, err)
	}
	reply := make([]byte, 1500)
	for {
		// ReadFrom leaves out the IP header, Read does not.
		n, from, err := conn.(*net.IPConn).ReadFrom(reply)
		if err != nil {
			return notReached(ctx, err)
		}
		if from.String() == host && echoes(request, reply[:n]) {
			return Healthy
		}
	}
}

func echoRequest() []byte {
	packet := make([]byte, 24)
	packet[0] = 8
	_, _ = rand.Read(packet[4:]) // identifier, sequence and payload, all repeated in the reply
	binary.BigEndian.PutUint16(packet[2:], checksum(packet))
	return packet
}

func echoes(request, reply []byte) bool {
	return len(reply) == len(request) && reply[0] == 0 && reply[1] == 0 && slices.Equal(reply[4:], request[4:])
}

func checksum(packet []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(packet); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(packet[i:]))
	}
	for sum>>16 != 0 {
		sum = sum&0xffff + sum>>16
	}
	return ^uint16(sum)
}
