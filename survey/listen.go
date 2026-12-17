package survey

import (
	"bufio"
	"context"
	"encoding/hex"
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

// Servers are this machine's listening ports, each asked what it is. Ports held by the same
// program on several addresses are listed once.
func Servers(ctx context.Context) []Server {
	ls := Listening(ctx)
	byPort := map[int]listener{}
	for _, l := range ls {
		cur, ok := byPort[l.port]
		// The widest binding says who can reach it.
		if !ok || rank(reach(l.addr)) > rank(reach(cur.addr)) {
			if l.process == "" {
				l.process = cur.process
			}
			byPort[l.port] = l
		}
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var out []Server
	sem := make(chan struct{}, 16)
	for _, l := range byPort {
		if l.port >= 32768 && l.port != 32400 && l.process == "" { // ephemeral, nobody's
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			host := l.addr
			if ip := net.ParseIP(host); ip == nil || ip.IsUnspecified() {
				host = "127.0.0.1"
				if ip != nil && ip.To4() == nil {
					host = "::1"
				}
			}
			s := Identify(ctx, host, l.port)
			s.Reach = reach(l.addr)
			s.Process = l.process
			if s.Kind == "" && l.process != "" {
				s.Name = l.process + " on " + strconv.Itoa(l.port)
			}
			mu.Lock()
			out = append(out, s)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sortServers(out)
	return out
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

// sortServers puts known servers first, those a plugin uses first of all, then by port.
func sortServers(s []Server) {
	score := func(x Server) int {
		switch {
		case x.Plugin != "":
			return 0
		case x.Kind != "" && x.Kind != "web" && x.Kind != "other":
			return 1
		case x.Kind == "web":
			return 2
		}
		return 3
	}
	sort.Slice(s, func(i, j int) bool {
		if a, b := score(s[i]), score(s[j]); a != b {
			return a < b
		}
		return s[i].Port < s[j].Port
	})
}
