package survey

import (
	"context"
	"crypto/tls"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Server is one thing listening on a port.
type Server struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Address string `json:"address"`
	Port    int    `json:"port"`
	// Reach says who can get to it: "this machine", "network" or "tailnet".
	Reach string `json:"reach,omitempty"`
	// Bound are the addresses it listens on, when it is on this machine.
	Bound   []string `json:"bound,omitempty"`
	Process string   `json:"process,omitempty"`
	What    string   `json:"what,omitempty"`
	// Fits says how Boldly can use it: the plugin, and the address to give it.
	Fits   string `json:"fits,omitempty"`
	Plugin string `json:"plugin,omitempty"`
	URL    string `json:"url,omitempty"`
	// Use is "plugin <name>" when a plugin handles it, else "not yet".
	Use   string `json:"use"`
	State string `json:"state"`
}

var titleRE = regexp.MustCompile(`(?is)<title[^>]*>\s*(.*?)\s*</title>`)

// client asks local and tailnet servers, whose certificates are often their own.
var client = &http.Client{
	Timeout: 3 * time.Second,
	Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // naming it, not trusting it
		Proxy:           nil,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Identify asks what is on host:port: its banner, or its pages when it speaks HTTP. It only
// reads, a few small pages at most.
func Identify(ctx context.Context, host string, port int) Server {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	s := Server{ID: addr, Address: addr, Port: port, State: "ok", Use: "not yet", Name: fmt.Sprintf("Port %d", port)}
	banner := readBanner(ctx, addr)
	paths := map[string]string{}
	var base, server string
	if banner == "" {
		for _, scheme := range []string{"http", "https"} {
			body, hdr, ok := get(ctx, scheme+"://"+addr+"/")
			if ok {
				base, server = scheme+"://"+addr, hdr
				paths["/"] = body + "\n" + hdr
				break
			}
		}
		if base != "" {
			for _, k := range byPort(port) {
				if k.Path != "" && k.Path != "/" {
					if _, done := paths[k.Path]; !done {
						body, hdr, _ := get(ctx, base+k.Path)
						paths[k.Path] = body + "\n" + hdr
					}
				}
			}
		}
	}
	if k, ok := recognise(port, banner, paths); ok {
		s.Name, s.Kind, s.What = k.Name, k.Kind, k.What
		if k.Plugin != "" {
			s.Plugin = k.Plugin
			s.Use = "plugin " + k.Plugin
			s.URL = base
			if s.URL == "" {
				s.URL = "http://" + addr
			}
			s.Fits = fmt.Sprintf("The %s plugin can use it: %s=%s", k.Plugin, k.Env, s.URL)
		}
		return s
	}
	switch {
	case base != "":
		s.Kind = "web"
		if m := titleRE.FindStringSubmatch(paths["/"]); m != nil && strings.TrimSpace(m[1]) != "" {
			s.Name = strings.Join(strings.Fields(html.UnescapeString(m[1])), " ")
		} else if server != "" {
			s.Name = server
		} else {
			s.Name = fmt.Sprintf("Web page on %d", port)
		}
		s.URL = base
		s.What = "A web page: " + base
	case banner != "":
		s.Kind = "other"
		s.What = "Says: " + firstLine(banner)
	}
	if s.Kind == "" && readBannerOK(ctx, addr) {
		s.Kind = "other" // open, but says nothing we know
	}
	return s
}

// readBannerOK says whether anything accepts a connection at addr.
func readBannerOK(ctx context.Context, addr string) bool {
	d := net.Dialer{Timeout: 2 * time.Second}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// readBanner is what a server says first, for those that speak before being asked (SSH, VNC).
func readBanner(ctx context.Context, addr string) string {
	d := net.Dialer{Timeout: 2 * time.Second}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return ""
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(700 * time.Millisecond))
	b := make([]byte, 256)
	n, _ := c.Read(b)
	return strings.ToValidUTF8(string(b[:n]), "")
}

// get is a small page and its Server and X-Powered-By headers; ok when anything answered HTTP.
func get(ctx context.Context, url string) (body, hdr string, ok bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", false
	}
	req.Header.Set("User-Agent", "survey")
	res, err := client.Do(req)
	if err != nil {
		return "", "", false
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	hdr = strings.TrimSpace(res.Header.Get("Server") + " " + res.Header.Get("X-Powered-By"))
	if loc := res.Header.Get("Location"); loc != "" {
		hdr += " " + loc
	}
	return string(b), hdr, true
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}
