//go:build !windows

package itnetwork

import "testing"

func TestEchoMatchesOnlyItsOwnReply(t *testing.T) {
	request := echoRequest()
	if checksum(request) != 0 {
		t.Error("the checksum does not add up")
	}
	reply := append([]byte{}, request...)
	reply[0] = 0
	if !echoes(request, reply) {
		t.Error("its own reply was refused")
	}
	if echoes(request, request) || echoes(request, reply[:8]) {
		t.Error("a request or a short packet was accepted")
	}
	reply[10]++
	if echoes(request, reply) {
		t.Error("a reply to someone else was accepted")
	}
}
