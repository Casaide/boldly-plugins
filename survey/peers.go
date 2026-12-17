package survey

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Peer is a machine on the tailnet.
type Peer struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	System  string `json:"system"`
	Address string `json:"address"`
	State   string `json:"state"`
	Offline bool   `json:"offline,omitempty"`
	Self    bool   `json:"self,omitempty"`
}

type tsStatus struct {
	Self *tsPeer           `json:"Self"`
	Peer map[string]tsPeer `json:"Peer"`
}

type tsPeer struct {
	HostName     string   `json:"HostName"`
	DNSName      string   `json:"DNSName"`
	OS           string   `json:"OS"`
	TailscaleIPs []string `json:"TailscaleIPs"`
	Online       bool     `json:"Online"`
	Tags         []string `json:"Tags"`
}

// Peers are the machines on this machine's tailnet, from tailscale itself. No tailscale
// leaves the list empty.
func Peers(ctx context.Context) ([]Peer, error) {
	st, err := status(ctx)
	if err != nil {
		return nil, err
	}
	var out []Peer
	add := func(p tsPeer, self bool) {
		if len(p.TailscaleIPs) == 0 {
			return
		}
		name := strings.Split(strings.TrimSuffix(p.DNSName, "."), ".")[0]
		if name == "" {
			name = p.HostName
		}
		state := "online"
		if !p.Online && !self {
			state = "offline"
		}
		out = append(out, Peer{ID: p.TailscaleIPs[0], Name: name, System: p.OS, Address: p.TailscaleIPs[0],
			State: state, Offline: state == "offline", Self: self})
	}
	if st.Self != nil {
		add(*st.Self, true)
	}
	for _, p := range st.Peer {
		add(p, false)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Offline != out[j].Offline {
			return !out[i].Offline
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

func status(ctx context.Context) (tsStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var st tsStatus
	b, err := exec.CommandContext(ctx, "tailscale", "status", "--json").Output()
	if err != nil {
		return st, fmt.Errorf("no tailnet here: %w", err)
	}
	return st, json.Unmarshal(b, &st)
}

// Allowed says whether host may be scanned: only this machine and its tailnet peers, so a
// scan never reaches a network nobody chose.
func Allowed(ctx context.Context, host string) (string, error) {
	if host == "localhost" {
		return "127.0.0.1", nil
	}
	ips, err := net.DefaultResolver.LookupHost(ctx, host)
	if err != nil {
		return "", fmt.Errorf("%s: %w", host, err)
	}
	for _, s := range ips {
		if ip := net.ParseIP(s); ip != nil && ip.IsLoopback() {
			return s, nil
		}
	}
	ps, err := Peers(ctx)
	if err != nil {
		return "", fmt.Errorf("%s isn't on the tailnet: survey only scans this machine and its tailnet", host)
	}
	for _, p := range ps {
		for _, s := range ips {
			if s == p.Address {
				return s, nil
			}
		}
	}
	return "", fmt.Errorf("%s isn't on the tailnet: survey only scans this machine and its tailnet", host)
}

// Scan is what host serves on the ports survey knows (or the thousand most used, deep),
// each asked what it is. It uses nmap to find open ports when nmap is here, and plain
// connections when it isn't.
func Scan(ctx context.Context, host string, deep bool) ([]Server, string, error) {
	ip, err := Allowed(ctx, host)
	if err != nil {
		return nil, "", err
	}
	open, how, err := openPorts(ctx, ip, deep)
	if err != nil {
		return nil, how, err
	}
	out := make([]Server, len(open))
	var wg sync.WaitGroup
	for i, p := range open {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = Identify(ctx, ip, p.port)
			if out[i].Kind == "" && p.service != "" {
				out[i].Name = p.service + " on " + strconv.Itoa(p.port)
				out[i].What = strings.TrimSpace("nmap: " + p.service + " " + p.version)
			}
			out[i].Reach = reach(ip)
		}()
	}
	wg.Wait()
	sortServers(out)
	return out, how, nil
}

type openPort struct {
	port             int
	service, version string
}

func openPorts(ctx context.Context, ip string, deep bool) ([]openPort, string, error) {
	if path, err := exec.LookPath("nmap"); err == nil {
		ps, err := nmap(ctx, path, ip, deep)
		return ps, "nmap", err
	}
	ports := Ports()
	if deep {
		ports = nil
		for p := 1; p <= 1024; p++ {
			ports = append(ports, p)
		}
		ports = append(ports, Ports()...)
	}
	return connect(ctx, ip, ports), "connect", nil
}

// nmap finds open ports with a plain connect scan (no root, no scripts) and its quick guess
// at each service.
func nmap(ctx context.Context, path, ip string, deep bool) ([]openPort, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	args := []string{"-sT", "-sV", "--version-light", "-Pn", "-T4", "--open", "-oX", "-"}
	if deep {
		args = append(args, "--top-ports", "1000")
	} else {
		var ps []string
		for _, p := range Ports() {
			ps = append(ps, strconv.Itoa(p))
		}
		args = append(args, "-p", strings.Join(ps, ","))
	}
	b, err := exec.CommandContext(ctx, path, append(args, ip)...).Output()
	if err != nil {
		return nil, fmt.Errorf("nmap: %w", err)
	}
	return parseNmap(b)
}

type nmapRun struct {
	Hosts []struct {
		Ports []struct {
			ID    int `xml:"portid,attr"`
			State struct {
				State string `xml:"state,attr"`
			} `xml:"state"`
			Service struct {
				Name    string `xml:"name,attr"`
				Product string `xml:"product,attr"`
				Version string `xml:"version,attr"`
			} `xml:"service"`
		} `xml:"ports>port"`
	} `xml:"host"`
}

func parseNmap(b []byte) ([]openPort, error) {
	var r nmapRun
	if err := xml.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("nmap: %w", err)
	}
	var out []openPort
	for _, h := range r.Hosts {
		for _, p := range h.Ports {
			if p.State.State == "open" {
				out = append(out, openPort{p.ID, p.Service.Name, strings.TrimSpace(p.Service.Product + " " + p.Service.Version)})
			}
		}
	}
	return out, nil
}

func connect(ctx context.Context, ip string, ports []int) []openPort {
	var mu sync.Mutex
	var out []openPort
	var wg sync.WaitGroup
	sem := make(chan struct{}, 32)
	seen := map[int]bool{}
	d := net.Dialer{Timeout: 800 * time.Millisecond}
	for _, p := range ports {
		if seen[p] {
			continue
		}
		seen[p] = true
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(p)))
			if err != nil {
				return
			}
			c.Close()
			mu.Lock()
			out = append(out, openPort{port: p})
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Slice(out, func(i, j int) bool { return out[i].port < out[j].port })
	return out
}
