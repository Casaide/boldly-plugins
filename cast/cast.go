// Package cast sends videos to the TVs on this device's local network, as a plugin: it finds
// each TV that plays streams (UPnP AVTransport, the DLNA "media renderer" a Samsung, LG,
// Sony or Panasonic TV has built in, no app needed), sends it a video, and pauses, seeks,
// stops and follows it there.
//
// The TV is sent the video through this device: the video is often somewhere the TV can't
// reach, such as a house far away over the tailnet, so the device fetches it and passes it
// on (see relay). Only sources Options.Allow lets through are relayed.
package cast

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly/plugin"
)

//go:embed manifests/cast.cue
var manifest []byte

// TV is a TV found on the local network.
type TV struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Maker string `json:"maker,omitempty"`
	Model string `json:"model,omitempty"`

	control string // its AVTransport control URL
	host    string // its address
}

// Status is what the TV that was sent a video is doing with it.
type Status struct {
	TV    *TV    `json:"tv,omitempty"`
	Title string `json:"title,omitempty"`
	// State is playing, paused, loading, stopped, or none (nothing sent).
	State string `json:"state"`
	// At is where it is in the video, in seconds from the video's start; Length its length
	// where the TV knows it (a stream made as it goes has none).
	At       int  `json:"at"`
	Length   int  `json:"length,omitempty"`
	Seekable bool `json:"seekable"`
}

// Options are how a Caster reaches TVs and videos.
type Options struct {
	// Allow says which videos may be relayed: nil allows none.
	Allow func(*url.URL) bool
	// Client fetches the videos (no timeout: a film streams for hours); nil is the default.
	Client *http.Client
	// Search finds where TVs describe themselves; nil asks the local network (SSDP).
	Search func(ctx context.Context, wait time.Duration) ([]string, error)
}

// Caster finds TVs and sends them videos.
type Caster struct {
	opts   Options
	client *http.Client // for the TVs themselves: they're near and answer fast
	relay  relay

	mu   sync.Mutex
	tvs  map[string]TV
	sent *sent
}

// sent is the video a TV was last sent.
type sent struct {
	tv       TV
	title    string
	seekable bool
	offset   int // a stream made from a point in the video: where it starts
}

// New is a Caster.
func New(opts Options) *Caster {
	if opts.Client == nil {
		opts.Client = &http.Client{}
	}
	if opts.Search == nil {
		opts.Search = ssdp
	}
	return &Caster{opts: opts, client: &http.Client{Timeout: 8 * time.Second}, relay: relay{client: opts.Client}, tvs: map[string]TV{}}
}

// Close stops relaying.
func (c *Caster) Close() { c.relay.close() }

// Find asks the local network for TVs, waiting up to wait for them to answer.
func (c *Caster) Find(ctx context.Context, wait time.Duration) ([]TV, error) {
	locs, err := c.opts.Search(ctx, wait)
	if err != nil {
		return nil, fmt.Errorf("%w: can't ask the local network: %v", contract.ErrUnavailable, err)
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	found := map[string]TV{}
	for _, loc := range locs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tv, err := describe(ctx, c.client, loc)
			if err != nil || tv.ID == "" {
				return
			}
			mu.Lock()
			found[tv.ID] = tv
			mu.Unlock()
		}()
	}
	wg.Wait()
	c.mu.Lock()
	for id, tv := range found {
		c.tvs[id] = tv
	}
	c.mu.Unlock()
	out := make([]TV, 0, len(found))
	for _, tv := range found {
		out = append(out, tv)
	}
	sortTVs(out)
	return out, nil
}

func sortTVs(tvs []TV) {
	for i := 1; i < len(tvs); i++ {
		for j := i; j > 0 && strings.ToLower(tvs[j].Name) < strings.ToLower(tvs[j-1].Name); j-- {
			tvs[j], tvs[j-1] = tvs[j-1], tvs[j]
		}
	}
}

// PlayParams are what to send, and to which TV.
type PlayParams struct {
	To    string `json:"to"`
	URL   string `json:"url"`
	Title string `json:"title"`
	// Type is "file", the video as it is (the TV seeks by asking for ranges), or "live", a
	// stream made as it goes (no seeking: send it again from another point).
	Type string `json:"type"`
	// Start is where to start, in seconds. A file seeks there once the TV plays; a live
	// stream already starts there, and Start only says so, for At.
	Start int `json:"start"`
}

var validID = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// Play sends a video to a TV and starts it.
func (c *Caster) Play(ctx context.Context, p PlayParams) (Status, error) {
	if !validID.MatchString(p.To) {
		return Status{}, errors.New("cast: no such TV")
	}
	src, err := url.Parse(p.URL)
	if err != nil || (src.Scheme != "http" && src.Scheme != "https") || src.Host == "" {
		return Status{}, errors.New("cast: that isn't a video's address")
	}
	if c.opts.Allow == nil || !c.opts.Allow(src) {
		return Status{}, errors.New("cast: that video can't be sent from here")
	}
	tv, ok := c.tv(p.To)
	if !ok {
		c.Find(ctx, 2*time.Second)
		if tv, ok = c.tv(p.To); !ok {
			return Status{}, fmt.Errorf("%w: that TV isn't on this network now. Is it on?", contract.ErrUnavailable)
		}
	}
	seekable := p.Type != "live"
	mime := "video/mp4"
	if !seekable {
		mime = "video/mpeg" // MPEG-TS, as Samsung's and LG's TVs want it named
	}
	here, err := localFor(tv.host)
	if err != nil {
		return Status{}, fmt.Errorf("%w: this device isn't on the TV's network: %v", contract.ErrUnavailable, err)
	}
	port, err := c.relay.listen()
	if err != nil {
		return Status{}, err
	}
	link := "http://" + net.JoinHostPort(here, strconv.Itoa(port)) + c.relay.set(src.String(), mime, seekable, tv.host)
	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = "Video"
	}
	act(ctx, c.client, tv.control, "Stop") // whatever it was playing; a TV with nothing says no
	if err := setURI(ctx, c.client, tv.control, link, didl(title, link, mime, seekable)); err != nil {
		if why := c.relay.problem(); why != "" {
			err = fmt.Errorf("%w (%s)", err, why) // the TV tried the video and couldn't get it
		}
		c.relay.clear()
		return Status{}, err
	}
	if _, err := act(ctx, c.client, tv.control, "Play", [2]string{"Speed", "1"}); err != nil {
		c.relay.clear()
		return Status{}, err
	}
	s := &sent{tv: tv, title: title, seekable: seekable}
	if !seekable {
		s.offset = max(p.Start, 0)
	}
	c.mu.Lock()
	c.sent = s
	c.mu.Unlock()
	if seekable && p.Start > 0 {
		// A TV seeks only once it plays: wait for it, away from the page's call.
		go c.seekWhenPlaying(tv, p.Start)
	}
	return Status{TV: &tv, Title: title, State: "loading", At: max(p.Start, 0), Seekable: seekable}, nil
}

func (c *Caster) seekWhenPlaying(tv TV, at int) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		if b, err := act(ctx, c.client, tv.control, "GetTransportInfo"); err == nil && field(b, "CurrentTransportState") == "PLAYING" {
			act(ctx, c.client, tv.control, "Seek", [2]string{"Unit", "REL_TIME"}, [2]string{"Target", clock(at)})
			return
		}
		time.Sleep(time.Second)
	}
}

func (c *Caster) tv(id string) (TV, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	tv, ok := c.tvs[id]
	return tv, ok
}

func (c *Caster) current() (*sent, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.sent == nil {
		return nil, errors.New("cast: no TV was sent a video")
	}
	return c.sent, nil
}

// Pause pauses the TV.
func (c *Caster) Pause(ctx context.Context) (Status, error) { return c.do(ctx, "Pause") }

// Resume plays on.
func (c *Caster) Resume(ctx context.Context) (Status, error) {
	return c.do(ctx, "Play", [2]string{"Speed", "1"})
}

// Seek moves the TV to at seconds into the video (a file only).
func (c *Caster) Seek(ctx context.Context, at int) (Status, error) {
	s, err := c.current()
	if err != nil {
		return Status{}, err
	}
	if !s.seekable {
		return Status{}, errors.New("cast: this stream can't seek: send it again from there")
	}
	return c.do(ctx, "Seek", [2]string{"Unit", "REL_TIME"}, [2]string{"Target", clock(at)})
}

// Stop stops the TV, and the relay.
func (c *Caster) Stop(ctx context.Context) (Status, error) {
	s, err := c.current()
	if err != nil {
		return Status{State: "none"}, nil
	}
	_, err = act(ctx, c.client, s.tv.control, "Stop")
	c.relay.clear()
	c.mu.Lock()
	if c.sent == s {
		c.sent = nil
	}
	c.mu.Unlock()
	tv := s.tv
	return Status{TV: &tv, Title: s.title, State: "stopped", Seekable: s.seekable}, err
}

func (c *Caster) do(ctx context.Context, action string, args ...[2]string) (Status, error) {
	s, err := c.current()
	if err != nil {
		return Status{}, err
	}
	if _, err := act(ctx, c.client, s.tv.control, action, args...); err != nil {
		return Status{}, err
	}
	return c.Status(ctx)
}

// Status is what the TV last sent a video is doing.
func (c *Caster) Status(ctx context.Context) (Status, error) {
	s, err := c.current()
	if err != nil {
		return Status{State: "none"}, nil
	}
	tv := s.tv
	out := Status{TV: &tv, Title: s.title, Seekable: s.seekable}
	b, err := act(ctx, c.client, tv.control, "GetTransportInfo")
	if err != nil {
		return Status{}, fmt.Errorf("%w: %v", contract.ErrUnavailable, err)
	}
	switch field(b, "CurrentTransportState") {
	case "PLAYING":
		out.State = "playing"
	case "PAUSED_PLAYBACK", "PAUSED_RECORDING":
		out.State = "paused"
	case "TRANSITIONING":
		out.State = "loading"
	default:
		out.State = "stopped"
	}
	if b, err := act(ctx, c.client, tv.control, "GetPositionInfo"); err == nil {
		out.At = seconds(field(b, "RelTime")) + s.offset
		if s.seekable {
			out.Length = seconds(field(b, "TrackDuration"))
		}
	}
	return out, nil
}

// field is the text of the first element named name in a SOAP answer.
func field(b []byte, name string) string {
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, err := d.Token()
		if err != nil {
			return ""
		}
		if se, ok := t.(xml.StartElement); ok && se.Name.Local == name {
			var v string
			if d.DecodeElement(&v, &se) != nil {
				return ""
			}
			return strings.TrimSpace(v)
		}
	}
}

// localFor is this device's address on the way to host: the one the TV can come back to.
func localFor(host string) (string, error) {
	conn, err := net.Dial("udp4", net.JoinHostPort(host, "1900"))
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String(), nil
}

// Plugin is the Caster as a Boldly plugin, "cast".
func (c *Caster) Plugin() plugin.Func {
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return manifest, nil
		}
		var job struct {
			Verb   string          `json:"verb"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(stdin, &job); err != nil {
			return nil, err
		}
		if len(job.Params) == 0 {
			job.Params = json.RawMessage("{}")
		}
		var out any
		var err error
		switch job.Verb {
		case "cast.check":
			out = map[string]any{}
		case "cast.find":
			var p struct {
				Seconds int `json:"seconds"`
			}
			json.Unmarshal(job.Params, &p)
			var tvs []TV
			tvs, err = c.Find(ctx, time.Duration(min(max(p.Seconds, 1), 10))*time.Second)
			out = map[string]any{"tvs": tvs}
		case "cast.play":
			var p PlayParams
			if err = json.Unmarshal(job.Params, &p); err == nil {
				out, err = c.Play(ctx, p)
			}
		case "cast.pause":
			out, err = c.Pause(ctx)
		case "cast.resume":
			out, err = c.Resume(ctx)
		case "cast.seek":
			var p struct {
				At int `json:"at"`
			}
			if err = json.Unmarshal(job.Params, &p); err == nil {
				out, err = c.Seek(ctx, p.At)
			}
		case "cast.stop":
			out, err = c.Stop(ctx)
		case "cast.status":
			out, err = c.Status(ctx)
		default:
			return nil, fmt.Errorf("cast: no verb %s", job.Verb)
		}
		if err != nil {
			return nil, err
		}
		return json.Marshal(out)
	}
}
