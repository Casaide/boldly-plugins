package survey

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// listener is a port something on this machine listens on.
type listener struct {
	addr    string // the address it's bound to
	port    int
	process string
}

// Listening are the TCP ports open on this machine, with the program behind each where the
// system says (only for the person's own programs, unless run as root).
func Listening(ctx context.Context) []listener {
	switch runtime.GOOS {
	case "linux":
		return procNet()
	case "darwin":
		return lsof(ctx)
	}
	return nil
}

func procNet() []listener {
	owners := inodes()
	seen := map[string]bool{}
	var out []listener
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		fh, err := os.Open(f)
		if err != nil {
			continue
		}
		s := bufio.NewScanner(fh)
		s.Scan()
		for s.Scan() {
			x := strings.Fields(s.Text())
			if len(x) < 10 || x[3] != "0A" { // LISTEN
				continue
			}
			ip, port := hexAddr(x[1])
			if ip == nil {
				continue
			}
			key := ip.String() + ":" + strconv.Itoa(port)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, listener{ip.String(), port, owners[x[9]]})
		}
		fh.Close()
	}
	return out
}

func hexAddr(s string) (net.IP, int) {
	h, p, ok := strings.Cut(s, ":")
	if !ok {
		return nil, 0
	}
	b, err := hex.DecodeString(h)
	if err != nil {
		return nil, 0
	}
	// /proc writes each 32-bit word little-endian.
	for i := 0; i+4 <= len(b); i += 4 {
		b[i], b[i+1], b[i+2], b[i+3] = b[i+3], b[i+2], b[i+1], b[i]
	}
	port, _ := strconv.ParseInt(p, 16, 32)
	return net.IP(b), int(port)
}

// inodes maps socket inodes to the name of the program holding them.
func inodes() map[string]string {
	m := map[string]string{}
	procs, _ := filepath.Glob("/proc/[0-9]*")
	for _, p := range procs {
		fds, err := os.ReadDir(p + "/fd")
		if err != nil {
			continue
		}
		name := strings.TrimSpace(readFile(p + "/comm"))
		for _, fd := range fds {
			l, err := os.Readlink(p + "/fd/" + fd.Name())
			if err == nil && strings.HasPrefix(l, "socket:[") {
				m[strings.Trim(l[7:], "[]")] = name
			}
		}
	}
	return m
}

func lsof(ctx context.Context) []listener {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b, _ := exec.CommandContext(ctx, "lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "cn").Output()
	seen := map[string]bool{}
	var out []listener
	var proc string
	for _, l := range strings.Split(string(b), "\n") {
		if len(l) < 2 {
			continue
		}
		switch l[0] {
		case 'c':
			proc = l[1:]
		case 'n':
			h, p, err := net.SplitHostPort(l[1:])
			if err != nil {
				continue
			}
			port, _ := strconv.Atoi(p)
			if h == "*" {
				h = "0.0.0.0"
			}
			key := h + ":" + p
			if !seen[key] {
				seen[key] = true
				out = append(out, listener{h, port, proc})
			}
		}
	}
	return out
}

// reach says who can get to a server bound to addr.
func reach(addr string) string {
	ip := net.ParseIP(addr)
	switch {
	case ip == nil:
		return "network"
	case ip.IsLoopback():
		return "this machine"
	case ip.IsUnspecified():
		return "network"
	case tailnet.Contains(ip):
		return "tailnet"
	}
	return "network"
}

var tailnet = &net.IPNet{IP: net.IPv4(100, 64, 0, 0), Mask: net.CIDRMask(10, 32)}

// Servers are this machine's listening ports, each asked what it is. A port bound to several
// addresses is listed once: asked on loopback first (where most servers answer), then on its
// other addresses, keeping the best answer; reach is the widest of its bindings.
func Servers(ctx context.Context) []Server {
	byPort := map[int][]listener{}
	for _, l := range Listening(ctx) {
		byPort[l.port] = append(byPort[l.port], l)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var out []Server
	sem := make(chan struct{}, 16)
	for port, ls := range byPort {
		process, widest := "", ""
		for _, l := range ls {
			if process == "" {
				process = l.process
			}
			if widest == "" || rank(reach(l.addr)) > rank(widest) {
				widest = reach(l.addr)
			}
		}
		if port >= 32768 && port != 32400 && process == "" { // ephemeral, nobody's
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var best Server
			for i, host := range askAt(ls) {
				s := Identify(ctx, host, port)
				if i == 0 || score(s) < score(best) {
					best = s
				}
				if score(best) <= 1 {
					break
				}
			}
			best.Reach = widest
			best.Process = process
			for _, l := range ls {
				best.Bound = append(best.Bound, l.addr)
				if gone(l.addr) {
					best.State = "warn"
					best.What = strings.TrimSpace(best.What + fmt.Sprintf(" · Listens on %s, which this machine no longer has: devices looking for it there can't reach it.", l.addr))
				}
			}
			if best.Kind == "" {
				best.Kind = "other"
				if process != "" {
					best.Name = process + " on " + strconv.Itoa(port)
				}
			}
			mu.Lock()
			out = append(out, best)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sortServers(out)
	return out
}

// gone says addr is a specific address this machine doesn't have any more (a DHCP lease that
// moved on while a server stayed bound to the old one).
func gone(addr string) bool {
	ip := net.ParseIP(addr)
	if ip == nil || ip.IsUnspecified() || ip.IsLoopback() {
		return false
	}
	have, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range have {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
			return false
		}
	}
	return true
}

// askAt are the addresses to ask a port on, loopback first.
func askAt(ls []listener) []string {
	var loop, other []string
	seen := map[string]bool{}
	add := func(to *[]string, h string) {
		if !seen[h] {
			seen[h] = true
			*to = append(*to, h)
		}
	}
	for _, l := range ls {
		ip := net.ParseIP(l.addr)
		switch {
		case ip == nil:
			add(&other, l.addr)
		case ip.IsUnspecified() && ip.To4() != nil:
			add(&loop, "127.0.0.1")
		case ip.IsUnspecified():
			add(&loop, "::1")
			add(&loop, "127.0.0.1") // dual-stack sockets
		case ip.IsLoopback():
			add(&loop, l.addr)
		default:
			add(&other, l.addr)
		}
	}
	return append(loop, other...)
}

func rank(r string) int {
	switch r {
	case "network":
		return 2
	case "tailnet":
		return 1
	}
	return 0
}

// score ranks an answer: a server a plugin uses, a known one, a web page, anything else.
func score(x Server) int {
	switch {
	case x.Plugin != "":
		return 0
	case x.Kind != "" && x.Kind != "web" && x.Kind != "other":
		return 1
	case x.Kind == "web":
		return 2
	case x.Kind == "other":
		return 3
	}
	return 4
}

// sortServers puts known servers first, those a plugin uses first of all, then by port.
func sortServers(s []Server) {
	sort.Slice(s, func(i, j int) bool {
		if a, b := score(s[i]), score(s[j]); a != b {
			return a < b
		}
		return s[i].Port < s[j].Port
	})
}
