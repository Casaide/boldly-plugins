package cast

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/casaide/boldly/adapter"
	"github.com/casaide/boldly/plugin"
)

// fakeTV is a DLNA TV: it describes itself, takes AVTransport actions, and plays what it's
// sent by fetching it, as a real one does.
type fakeTV struct {
	srv *httptest.Server

	mu      sync.Mutex
	actions []string
	uri     string
	meta    string
	state   string
	at      int
	got     []byte // what it fetched of the video
	header  http.Header

	// picky refuses metadata sent escaped as UPnP says, as some Samsungs do; checks fetches
	// the video before it says yes, and refuses with 716 if it can't have it.
	picky, checks bool
	sets          []string // each SetAVTransportURI as it came
}

func newTV(t *testing.T) *fakeTV {
	tv := &fakeTV{state: "NO_MEDIA_PRESENT"}
	tv.srv = httptest.NewServer(tv)
	t.Cleanup(tv.srv.Close)
	return tv
}

func (tv *fakeTV) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/desc.xml" {
		io.WriteString(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>
<deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType><friendlyName>[TV] Samsung 7 Series (55)</friendlyName>
<manufacturer>Samsung Electronics</manufacturer><modelName>UE55RU7100</modelName><UDN>uuid:0a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d</UDN>
<serviceList><service><serviceType>urn:schemas-upnp-org:service:RenderingControl:1</serviceType><controlURL>/rc</controlURL></service>
<service><serviceType>urn:schemas-upnp-org:service:AVTransport:1</serviceType><controlURL>/upnp/control/AVTransport1</controlURL></service></serviceList>
</device></root>`)
		return
	}
	var env struct {
		Body struct {
			Inner struct {
				XMLName xml.Name
				URI     string `xml:"CurrentURI"`
				Meta    string `xml:"CurrentURIMetaData"`
				Target  string `xml:"Target"`
			} `xml:",any"`
		} `xml:"Body"`
	}
	b, _ := io.ReadAll(r.Body)
	if strings.Contains(string(b), "SetAVTransportURI") {
		tv.mu.Lock()
		tv.sets = append(tv.sets, string(b))
		picky, checks := tv.picky, tv.checks
		tv.mu.Unlock()
		if picky && strings.Contains(string(b), "&#34;") {
			fault(w, "402", "Invalid Args")
			return
		}
		if checks {
			uri := string(b)[strings.Index(string(b), "<CurrentURI>")+12 : strings.Index(string(b), "</CurrentURI>")]
			if res, err := http.Get(strings.ReplaceAll(uri, "&amp;", "&")); err != nil || res.StatusCode != 200 {
				fault(w, "716", "Resource not found")
				return
			}
		}
	}
	if err := xml.Unmarshal(b, &env); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	action := env.Body.Inner.XMLName.Local
	if want := `"` + avTransport + "#" + action + `"`; r.Header.Get("SOAPAction") != want {
		http.Error(w, "bad SOAPAction "+r.Header.Get("SOAPAction"), 500)
		return
	}
	tv.mu.Lock()
	defer tv.mu.Unlock()
	tv.actions = append(tv.actions, action)
	reply := ""
	switch action {
	case "SetAVTransportURI":
		tv.uri, tv.meta = env.Body.Inner.URI, env.Body.Inner.Meta
		tv.state = "STOPPED"
	case "Play":
		if tv.uri == "" {
			fault(w, "701", "Transition not available")
			return
		}
		tv.state = "PLAYING"
		go tv.fetch(tv.uri)
	case "Pause":
		tv.state = "PAUSED_PLAYBACK"
	case "Stop":
		tv.state = "STOPPED"
	case "Seek":
		tv.at = seconds(env.Body.Inner.Target)
	case "GetTransportInfo":
		reply = "<CurrentTransportState>" + tv.state + "</CurrentTransportState><CurrentTransportStatus>OK</CurrentTransportStatus>"
	case "GetPositionInfo":
		reply = "<Track>1</Track><TrackDuration>1:30:00</TrackDuration><RelTime>" + clock(tv.at) + "</RelTime>"
	}
	fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:%sResponse xmlns:u="%s">%s</u:%sResponse></s:Body></s:Envelope>`,
		action, avTransport, reply, action)
}

func fault(w http.ResponseWriter, code, why string) {
	w.WriteHeader(500)
	fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><detail><UPnPError><errorCode>%s</errorCode><errorDescription>%s</errorDescription></UPnPError></detail></s:Fault></s:Body></s:Envelope>`, code, why)
}

// A Samsung that refuses the metadata as UPnP escapes it (402 Invalid Args) takes it the
// way it wants, and plays.
func TestASamsungThatRefusesEscapedMetadataStillPlays(t *testing.T) {
	tv, home := newTV(t), video(t)
	tv.picky = true
	c := caster(t, tv, home)
	ctx := context.Background()
	c.Find(ctx, time.Second)
	if _, err := c.Play(ctx, PlayParams{To: "0a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d", URL: home.URL + "/stream/jellyfin/abc/file", Title: "Eragon (2006)"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := tv.fetched(t); string(got) != "moov-and-the-rest" {
		t.Fatalf("TV got %q", got)
	}
	tv.mu.Lock()
	defer tv.mu.Unlock()
	if len(tv.sets) != 2 || !strings.Contains(tv.sets[1], `&lt;DIDL-Lite xmlns="urn:schemas-upnp-org:metadata-1-0/DIDL-Lite/"`) || !strings.Contains(tv.meta, "Eragon (2006)") {
		t.Fatalf("sets %q, meta %s", tv.sets, tv.meta)
	}
}

// A TV that can't get the video says so, and why: here home doesn't have it.
func TestATVThatCantGetTheVideoSaysWhy(t *testing.T) {
	tv, home := newTV(t), video(t)
	tv.checks = true
	c := caster(t, tv, home)
	ctx := context.Background()
	c.Find(ctx, time.Second)
	_, err := c.Play(ctx, PlayParams{To: "0a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d", URL: home.URL + "/stream/jellyfin/nope/file"})
	if err == nil || !strings.Contains(err.Error(), "716") || !strings.Contains(err.Error(), "home answered 404") {
		t.Fatalf("err = %v", err)
	}
}

func (tv *fakeTV) fetch(u string) {
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Range", "bytes=6-")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	tv.mu.Lock()
	tv.got, tv.header = b, res.Header
	tv.mu.Unlock()
}

func (tv *fakeTV) fetched(t *testing.T) ([]byte, http.Header) {
	t.Helper()
	for range 100 {
		tv.mu.Lock()
		got, h := tv.got, tv.header
		tv.mu.Unlock()
		if got != nil {
			return got, h
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the TV never got the video")
	return nil, nil
}

// video is the far house's video: a file served by range.
func video(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stream/jellyfin/abc/file" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		http.ServeContent(w, r, "film.mp4", time.Time{}, strings.NewReader("HEADERmoov-and-the-rest"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func caster(t *testing.T, tv *fakeTV, home *httptest.Server) *Caster {
	h, _ := url.Parse(home.URL)
	c := New(Options{
		Allow:  func(u *url.URL) bool { return u.Host == h.Host },
		Search: func(context.Context, time.Duration) ([]string, error) { return []string{tv.srv.URL + "/desc.xml"}, nil },
	})
	t.Cleanup(c.Close)
	return c
}

func host(t *testing.T, c *Caster) *adapter.Host {
	t.Helper()
	h, err := adapter.New(context.Background(), &plugin.Runner{Funcs: map[string]plugin.Func{"cast": c.Plugin()}})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Problems) > 0 {
		t.Fatalf("problems: %v", h.Problems)
	}
	return h
}

// A Samsung TV on the network is found by its own name, and plays a film from the far house
// through this device, which hands it the bytes it asks for.
func TestATVIsFoundAndPlaysTheFilmThroughThisDevice(t *testing.T) {
	tv, home := newTV(t), video(t)
	h := host(t, caster(t, tv, home))
	ctx := context.Background()

	found, err := h.Call(ctx, "cast.find", map[string]any{"seconds": 1})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := jsonOf(found)
	if !strings.Contains(b, `"name":"[TV] Samsung 7 Series (55)"`) || !strings.Contains(b, `"id":"0a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d"`) {
		t.Fatalf("found %s", b)
	}

	if _, err := h.Call(ctx, "cast.play", map[string]any{"to": "0a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d",
		"url": home.URL + "/stream/jellyfin/abc/file", "title": "Brief Encounter & co"}); err != nil {
		t.Fatal(err)
	}
	got, hdr := tv.fetched(t)
	if string(got) != "moov-and-the-rest" {
		t.Fatalf("TV got %q", got)
	}
	if hdr.Get("Content-Type") != "video/mp4" || hdr.Get("Content-Range") == "" || hdr.Get("transferMode.dlna.org") != "Streaming" {
		t.Fatalf("headers %v", hdr)
	}
	tv.mu.Lock()
	meta, uri := tv.meta, tv.uri
	tv.mu.Unlock()
	if !strings.Contains(meta, "<dc:title>Brief Encounter &amp; co</dc:title>") || !strings.Contains(meta, "http-get:*:video/mp4:DLNA.ORG_OP=01") {
		t.Fatalf("metadata %s", meta)
	}
	if strings.Contains(uri, "abc") || !strings.HasPrefix(uri, "http://127.0.0.1:") {
		t.Fatalf("the TV was sent %s: it should be this device's relay, telling nothing of the source", uri)
	}

	if _, err := h.Call(ctx, "cast.seek", map[string]any{"at": 754}); err != nil {
		t.Fatal(err)
	}
	st, err := h.Call(ctx, "cast.pause", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := jsonOf(st); !strings.Contains(b, `"state":"paused"`) || !strings.Contains(b, `"at":754`) || !strings.Contains(b, `"length":5400`) {
		t.Fatalf("status %s", b)
	}
	if _, err := h.Call(ctx, "cast.stop", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	// Once stopped, the relay is gone.
	res, err := http.Get(uri)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("after stop the relay says %s", res.Status)
	}
}

// Only the TV it was sent to gets the video, and only from a source allowed.
func TestTheRelayServesOnlyItsTVAndAllowedSources(t *testing.T) {
	tv, home := newTV(t), video(t)
	c := caster(t, tv, home)
	ctx := context.Background()
	if _, err := c.Find(ctx, time.Second); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Play(ctx, PlayParams{To: "0a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d", URL: "http://example.com/x"}); err == nil {
		t.Fatal("a source not allowed was sent")
	}
	path := c.relay.set(home.URL+"/stream/jellyfin/abc/file", "video/mp4", true, "192.0.2.9")
	port, _ := c.relay.listen()
	res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d%s", port, path))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("someone other than the TV got %s", res.Status)
	}
}

// A stream made as it goes says so to the TV, and counts from where it was made.
func TestALiveStreamCountsFromItsStart(t *testing.T) {
	tv, home := newTV(t), video(t)
	c := caster(t, tv, home)
	ctx := context.Background()
	if _, err := c.Play(ctx, PlayParams{To: "0a1b2c3d-4e5f-6a7b-8c9d-0e1f2a3b4c5d", URL: home.URL + "/stream/jellyfin/abc/file", Type: "live", Start: 600}); err != nil {
		t.Fatal(err)
	}
	tv.mu.Lock()
	tv.at = 30
	meta := tv.meta
	tv.mu.Unlock()
	if !strings.Contains(meta, "video/mpeg:DLNA.ORG_OP=00") {
		t.Fatalf("metadata %s", meta)
	}
	st, err := c.Status(ctx)
	if err != nil || st.At != 630 || st.Seekable || st.Length != 0 {
		t.Fatalf("status %+v %v", st, err)
	}
	if _, err := c.Seek(ctx, 10); err == nil {
		t.Fatal("a live stream seeked")
	}
	_, hdr := tv.fetched(t)
	if hdr.Get("Accept-Ranges") != "" || hdr.Get("Content-Type") != "video/mpeg" {
		t.Fatalf("headers %v", hdr)
	}
}

func TestClock(t *testing.T) {
	for s, c := range map[int]string{0: "0:00:00", 754: "0:12:34", 5400: "1:30:00"} {
		if clock(s) != c || seconds(c) != s {
			t.Fatalf("%d %s", s, c)
		}
	}
	if seconds("NOT_IMPLEMENTED") != 0 || seconds("0:01:02.500") != 62 {
		t.Fatal("seconds")
	}
	var buf bytes.Buffer
	buf.WriteString(`HTTP/1.1 200 OK` + "\r\n" + `LOCATION: http://192.168.1.20:9197/dmr` + "\r\nST: x\r\n\r\n")
	if location(buf.Bytes()) != "http://192.168.1.20:9197/dmr" {
		t.Fatal("location")
	}
}

func jsonOf(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
