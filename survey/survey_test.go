package survey

import (
	"context"
	"encoding/json"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/casaide/subroutine/plugin/plugintest"
	"github.com/casaide/subroutine/routine"
)

func TestContract(t *testing.T) {
	plugintest.Contract(t, "survey", New(Config{}))
}

func TestRoutinesLoad(t *testing.T) {
	c, err := routine.NewCatalog(routine.Facts{}, Manifest())
	if err != nil {
		t.Fatalf("%v\n%s", err, Manifest())
	}
	names, _ := fs.Glob(Routines(), "*.cue")
	for _, n := range names {
		src, ok := c.Brought()["survey/"+n]
		if !ok {
			t.Errorf("%s isn't in the manifest", n)
			continue
		}
		if _, err := c.Load(src); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
}

func TestRecognise(t *testing.T) {
	for _, c := range []struct {
		port   int
		banner string
		paths  map[string]string
		want   string
	}{
		{8096, "", map[string]string{"/": "<html>", "/System/Info/Public": `{"ProductName":"Jellyfin Server"}`}, "Jellyfin"},
		{19999, "", map[string]string{"/": "", "/api/v1/info": `{"version":"v2","netdata"}`}, "Netdata"},
		{22, "SSH-2.0-OpenSSH_9.6\r\n", nil, "SSH"},
		{2222, "SSH-2.0-OpenSSH_9.6\r\n", nil, "SSH"},
		{4040, "", map[string]string{"/": "<title>SilverBullet</title>"}, "SilverBullet"},
	} {
		k, ok := recognise(c.port, c.banner, c.paths)
		if !ok || k.Name != c.want {
			t.Errorf("port %d: got %q %v, want %s", c.port, k.Name, ok, c.want)
		}
	}
	if k, ok := recognise(4041, "", map[string]string{"/": "<title>My page</title>"}); ok {
		t.Errorf("an unknown page was named %s", k.Name)
	}
}

func TestIdentify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html><head><title> Family\n  pictures </title></head></html>"))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	host, p, _ := net.SplitHostPort(u.Host)
	port, _ := strconv.Atoi(p)
	s := Identify(context.Background(), host, port)
	if s.Name != "Family pictures" || s.Kind != "web" || s.URL != srv.URL || s.Use != "not yet" {
		t.Fatalf("%+v", s)
	}

	sb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<title>SilverBullet</title>"))
	}))
	defer sb.Close()
	u, _ = url.Parse(sb.URL)
	host, p, _ = net.SplitHostPort(u.Host)
	port, _ = strconv.Atoi(p)
	s = Identify(context.Background(), host, port)
	if s.Plugin != "silverbullet" || !strings.Contains(s.Fits, "SILVERBULLET_URL="+sb.URL) {
		t.Fatalf("%+v", s)
	}
}

func TestParseNmap(t *testing.T) {
	ps, err := parseNmap([]byte(`<?xml version="1.0"?><nmaprun><host><ports>
<port protocol="tcp" portid="22"><state state="open"/><service name="ssh" product="OpenSSH" version="9.6"/></port>
<port protocol="tcp" portid="8096"><state state="open"/><service name="http"/></port>
<port protocol="tcp" portid="81"><state state="closed"/></port>
</ports></host></nmaprun>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 2 || ps[0].port != 22 || ps[0].version != "OpenSSH 9.6" || ps[1].service != "http" {
		t.Fatalf("%+v", ps)
	}
}

func TestRunTool(t *testing.T) {
	r, err := RunTool(context.Background(), RunParams{Tool: "printf", Args: []string{"22/tcp open ssh\n8096/tcp open http\nnoise\n"},
		Match: `^(?P<port>[0-9]+)/tcp +(?P<state>\S+) +(?P<service>\S+)`}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 3 || len(r.Items) != 2 || r.Items[1]["port"] != "8096" || r.Items[1]["service"] != "http" {
		t.Fatalf("%+v", r)
	}
	if _, err := RunTool(context.Background(), RunParams{Tool: "printf"}, true); err == nil {
		t.Error("tool.read ran a tool not known to only read")
	}
	if _, err := RunTool(context.Background(), RunParams{Tool: "sh -c ls"}, false); err == nil {
		t.Error("ran a command line")
	}
	if _, err := RunTool(context.Background(), RunParams{Tool: "/bin/ls"}, false); err == nil {
		t.Error("ran a path")
	}
}

func TestUsedBy(t *testing.T) {
	u := UsedBy(nil, Routines())
	if got := u.Tool("nmap", "survey"); got != "plugin survey; routines nmap-ports" {
		t.Fatal(got)
	}
	if got := u.Tool("ffmpeg", ""); got != "not yet" {
		t.Fatal(got)
	}
}

func TestAllowedRefusesTheWorld(t *testing.T) {
	if _, err := Allowed(context.Background(), "192.0.2.10"); err == nil {
		t.Fatal("a scan of a machine off the tailnet was allowed")
	}
	if ip, err := Allowed(context.Background(), "localhost"); err != nil || ip != "127.0.0.1" {
		t.Fatal(ip, err)
	}
}

func TestPlugin(t *testing.T) {
	f := New(Config{})
	for _, verb := range []string{"machine.look", "tool.list", "server.list", "app.list", "peer.list"} {
		out, err := f(context.Background(), []byte(`{"verb":"`+verb+`"}`))
		if err != nil {
			t.Fatalf("%s: %v", verb, err)
		}
		var v map[string]any
		if err := json.Unmarshal(out, &v); err != nil {
			t.Fatalf("%s: %v", verb, err)
		}
	}
}

func TestAskAtLoopbackFirst(t *testing.T) {
	got := askAt([]listener{{addr: "192.168.0.102"}, {addr: "fd7a:115c:a1e0::1"}, {addr: "127.0.0.1"}, {addr: "::"}})
	want := []string{"127.0.0.1", "::1", "192.168.0.102", "fd7a:115c:a1e0::1"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestVersionLine(t *testing.T) {
	for in, want := range map[string]string{
		"Warning: could not connect to a running Ollama instance\nWarning: client version is 0.13.1\nollama version is 0.13.1": "ollama version is 0.13.1",
		"WARNING: The convert command is deprecated in IMv7\nVersion: ImageMagick 7.1.2-8 Q16":                                 "Version: ImageMagick 7.1.2-8 Q16",
		"Warning: could not connect to a running Ollama instance":                                                              "",
		"Warning: could not connect to a running Ollama instance\nWarning: client version is 0.13.1":                           "client version is 0.13.1",
	} {
		if got := versionLine(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestTitleEntities(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<title>&nbsp;/home</title>"))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	host, p, _ := net.SplitHostPort(u.Host)
	port, _ := strconv.Atoi(p)
	if s := Identify(context.Background(), host, port); s.Name != "/home" {
		t.Fatalf("%q", s.Name)
	}
}

func TestGone(t *testing.T) {
	if gone("127.0.0.1") || gone("0.0.0.0") {
		t.Error("loopback or any address counted as gone")
	}
	if !gone("192.0.2.77") {
		t.Error("an address this machine doesn't have wasn't gone")
	}
}
