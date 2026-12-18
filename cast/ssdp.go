package cast

import (
	"bufio"
	"bytes"
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ssdpAddr is where UPnP devices listen for a search, on every local network.
var ssdpAddr = &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900}

// ssdp asks the local network for TVs that play streams, and returns where each describes
// itself. Answers come straight back to the asking socket, so no multicast listening (and no
// Android multicast lock) is needed. It asks twice, as UDP can drop one.
func ssdp(ctx context.Context, wait time.Duration) ([]string, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{})
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	mx := int(wait / time.Second)
	if mx < 1 {
		mx = 1
	}
	for _, st := range []string{avTransport, "urn:schemas-upnp-org:device:MediaRenderer:1"} {
		msg := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\n" +
			"MX: " + strconv.Itoa(mx) + "\r\nST: " + st + "\r\nUSER-AGENT: Boldly/1 UPnP/1.1 cast/1\r\n\r\n"
		for range 2 {
			if _, err := conn.WriteToUDP([]byte(msg), ssdpAddr); err != nil {
				return nil, err
			}
		}
	}
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	conn.SetReadDeadline(deadline)
	seen := map[string]bool{}
	var out []string
	buf := make([]byte, 8192)
	for {
		n, _, err := conn.ReadFromUDP(buf)
		if err != nil {
			break // the wait is over
		}
		if loc := location(buf[:n]); loc != "" && !seen[loc] {
			seen[loc] = true
			out = append(out, loc)
		}
	}
	return out, nil
}

// location is the LOCATION of an SSDP answer, if it is one.
func location(msg []byte) string {
	res, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(msg)), nil)
	if err != nil {
		return ""
	}
	res.Body.Close()
	return strings.TrimSpace(res.Header.Get("Location"))
}
