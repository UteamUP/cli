package itnetwork

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"syscall"
	"time"
)

const (
	certificateSoon = 14 * 24 * time.Hour
	maxReply        = 64 << 10
)

func check(ctx context.Context, d Device) string {
	if d.EdgeBridgeOnly {
		return Unknown // Only EdgeBridge reaches a closed network.
	}
	switch d.Protocol {
	case "ping":
		return ping(ctx, d.Host)
	case "http", "https", "tls":
		port := 443
		if d.Protocol == "http" {
			port = 80
		}
		if d.Port != nil {
			port = *d.Port
		}
		return checkService(ctx, d.Protocol, net.JoinHostPort(d.Host, strconv.Itoa(port)))
	}
	// SNMP needs a secret that an administrator keeps on this server. The agent has no place for
	// one yet, and guessing a common community is not an option.
	return Unknown
}

// checkService opens one connection to address. It reads the certificate dates and the status
// line of one GET, and nothing else.
func checkService(ctx context.Context, protocol, address string) string {
	checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(checkCtx, "tcp", address)
	if err != nil {
		return notReached(ctx, err)
	}
	defer conn.Close()
	deadline, _ := checkCtx.Deadline()
	if conn.SetDeadline(deadline) != nil {
		return Unknown
	}
	status := Healthy
	if protocol != "http" {
		// Devices on a local network sign their own certificates. The connection carries no
		// secret and no result is trusted beyond "it answers", so only the dates matter.
		secure := tls.Client(conn, &tls.Config{InsecureSkipVerify: true}) // #nosec G402
		if secure.HandshakeContext(checkCtx) != nil {
			return Unknown // It answers, but perhaps only with TLS versions this agent refuses.
		}
		status = certificateStatus(secure.ConnectionState().PeerCertificates[0].NotAfter, time.Now())
		conn = secure
	}
	if protocol == "tls" {
		return status
	}
	request, err := http.NewRequestWithContext(checkCtx, http.MethodGet, protocol+"://"+address+"/", nil)
	if err != nil {
		return Unknown
	}
	request.Close = true
	request.Header.Set("User-Agent", "uteamup-agent")
	if request.Write(conn) != nil {
		return Critical
	}
	reply, err := http.ReadResponse(bufio.NewReader(io.LimitReader(conn, maxReply)), request)
	if err != nil {
		return Critical // The port is open but the service behind it does not answer.
	}
	defer reply.Body.Close()
	if reply.StatusCode >= 500 {
		return Critical
	}
	return status
}

func certificateStatus(expires, now time.Time) string {
	switch {
	case !expires.After(now):
		return Critical
	case expires.Before(now.Add(certificateSoon)):
		return Warning
	}
	return Healthy
}

// notReached tells a silent device from a problem on this server.
func notReached(ctx context.Context, err error) string {
	if ctx.Err() != nil || errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.ENETUNREACH) ||
		errors.Is(err, syscall.ENETDOWN) || errors.Is(err, syscall.EADDRNOTAVAIL) {
		return Unknown
	}
	return Unreachable
}
