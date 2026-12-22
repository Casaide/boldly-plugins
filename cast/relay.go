package cast

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
)

// relay hands a TV the stream it was sent. The TV is on the local network and the stream is
// often somewhere it can't reach (another house, over the tailnet), so this device fetches
// it and passes it on, a range at a time as the TV asks. It serves one stream, to the one TV
// it was sent to, under a fresh unguessable path.
type relay struct {
	client *http.Client

	mu   sync.Mutex
	ln   net.Listener
	feed *feed
}

// feed is the stream now relayed.
type feed struct {
	token, src, mime string
	seekable         bool
	tv               string // the TV's address: nobody else is served

	mu      sync.Mutex
	trouble string // what went wrong fetching it last, if anything
}

func (f *feed) fail(why string) {
	f.mu.Lock()
	f.trouble = why
	f.mu.Unlock()
}

// problem is what went wrong passing the video on, if anything.
func (r *relay) problem() string {
	r.mu.Lock()
	f := r.feed
	r.mu.Unlock()
	if f == nil {
		return ""
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.trouble
}

// listen starts the relay, once, on every interface: the TV comes in on the local network's.
func (r *relay) listen() (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ln == nil {
		ln, err := net.Listen("tcp4", ":0")
		if err != nil {
			return 0, err
		}
		r.ln = ln
		go http.Serve(ln, r)
	}
	return r.ln.Addr().(*net.TCPAddr).Port, nil
}

// set relays src to the TV at tv from now on, and returns its path.
func (r *relay) set(src, mime string, seekable bool, tv string) string {
	b := make([]byte, 16)
	rand.Read(b)
	f := &feed{token: hex.EncodeToString(b), src: src, mime: mime, seekable: seekable, tv: tv}
	r.mu.Lock()
	r.feed = f
	r.mu.Unlock()
	ext := ".mp4"
	if !seekable {
		ext = ".ts"
	}
	return "/v/" + f.token + "/video" + ext
}

// clear stops relaying.
func (r *relay) clear() {
	r.mu.Lock()
	r.feed = nil
	r.mu.Unlock()
}

func (r *relay) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ln != nil {
		r.ln.Close()
		r.ln = nil
	}
}

func (r *relay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	f := r.feed
	r.mu.Unlock()
	token, _, _ := strings.Cut(strings.TrimPrefix(req.URL.Path, "/v/"), "/")
	host, _, _ := net.SplitHostPort(req.RemoteAddr)
	if f == nil || token != f.token || host != f.tv || (req.Method != http.MethodGet && req.Method != http.MethodHead) {
		http.NotFound(w, req)
		return
	}
	// DLNA's own questions about the stream are answered whatever is asked.
	w.Header().Set("transferMode.dlna.org", "Streaming")
	w.Header().Set("contentFeatures.dlna.org", features(f.seekable))
	up, err := http.NewRequestWithContext(req.Context(), req.Method, f.src, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	if rg := req.Header.Get("Range"); rg != "" && f.seekable {
		up.Header.Set("Range", rg)
	}
	res, err := r.client.Do(up)
	if err != nil {
		f.fail("this phone can't reach the video: " + err.Error())
		http.Error(w, "the video can't be reached", http.StatusBadGateway)
		return
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		f.fail("home answered " + res.Status + " for the video")
	} else {
		f.fail("")
	}
	for _, h := range []string{"Content-Length", "Content-Range", "Accept-Ranges", "Last-Modified", "ETag"} {
		if v := res.Header.Get(h); v != "" && (f.seekable || h != "Accept-Ranges") {
			w.Header().Set(h, v)
		}
	}
	// The TV goes by the type it was told, whatever the source calls it.
	w.Header().Set("Content-Type", f.mime)
	if !f.seekable {
		w.Header().Del("Content-Length") // made as it goes: its length isn't known
	}
	w.WriteHeader(res.StatusCode)
	if req.Method == http.MethodHead {
		return
	}
	io.Copy(w, res.Body)
}

// features is how the stream is served, as DLNA says it: DLNA.ORG_OP=01 says the file can
// be asked for by range (seeking); a stream made as it goes can't (OP=00), and is converted (CI=1).
// FLAGS are left out: they claim more than is known of the bytes, and a TV may refuse them.
func features(seekable bool) string {
	if seekable {
		return "DLNA.ORG_OP=01;DLNA.ORG_CI=0"
	}
	return "DLNA.ORG_OP=00;DLNA.ORG_CI=1"
}
