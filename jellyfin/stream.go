package jellyfin

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// validFile is a path under /Videos/{id}/ that Jellyfin's HLS playlists point at,
// e.g. "main.m3u8" or "hls1/main/0.ts".
var validFile = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9]+)?(/[A-Za-z0-9_-]+(\.[A-Za-z0-9]+)?){0,3}$`)

// streamClient has no overall timeout: a segment may take a while to stream. It speaks
// HTTP/1.1, so each request gets a connection of its own: over HTTP/2 every request
// shares one, and a poster waits behind the megabytes of a film that's playing.
var streamClient = &http.Client{Transport: &http.Transport{
	Proxy: nil, TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}, MaxIdleConnsPerHost: 8,
}}

// posterFile is an item's picture, served beside its stream: StreamPrefix{id}/poster.jpg?tag=T.
const posterFile = "poster.jpg"

// pictureFile is a photo, large: StreamPrefix{id}/picture.jpg?tag=T.
const pictureFile = "picture.jpg"

// backdropFile is an item's wide backdrop: StreamPrefix{id}/backdrop.jpg?tag=T.
const backdropFile = "backdrop.jpg"

// tvFile is where Stream serves a video as one stream a TV plays: StreamPrefix{id}/tv.
const tvFile = "tv"

// directFile is where Stream serves a video's file itself, for a browser that plays it as it is.
const directFile = "file"

// Stream serves an item's picture at StreamPrefix{id}/poster.jpg, the file itself at
// StreamPrefix{id}/file (with ranges, for MediaItem.Direct), one stream for a TV at
// StreamPrefix{id}/tv (?start=S), and its HLS stream at StreamPrefix{id}/master.m3u8 (and the playlists and
// segments it points to), adding the API key on the way to Jellyfin. The key is sent as a
// header, never in a URL, and any key a playlist carries is stripped, so the browser never
// sees it. master.m3u8 takes ?audio=N and ?sub=N to pick tracks; subtitles are burnt in so
// every player shows them; ?ps= is the player's play session, which it reports progress with;
// ?keep=1 asks for the smaller copy a device keeps to play offline.
func (j *Jellyfin) Stream() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !j.Configured() {
			http.Error(w, "jellyfin is unconfigured", http.StatusServiceUnavailable)
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, StreamPrefix)
		id, file, _ := strings.Cut(rest, "/")
		if !validID.MatchString(id) || !validFile.MatchString(file) {
			http.NotFound(w, r)
			return
		}
		upstream := j.cfg.URL + "/Videos/" + id + "/" + file
		q := url.Values{}
		cache := "no-store"
		switch {
		case file == posterFile, file == pictureFile:
			upstream = j.cfg.URL + "/Items/" + id + "/Images/Primary"
			q = url.Values{"tag": {r.URL.Query().Get("tag")}, "maxHeight": {"360"}}
			if file == pictureFile {
				q.Set("maxHeight", "2160")
			}
			cache = "max-age=86400" // the tag changes when the picture does
		case file == backdropFile:
			upstream = j.cfg.URL + "/Items/" + id + "/Images/Backdrop/0"
			q = url.Values{"tag": {r.URL.Query().Get("tag")}, "maxWidth": {"960"}}
			cache = "max-age=86400"
		case file == directFile:
			// The file itself, a range at a time, as the browser asks: nothing is converted.
			upstream = j.cfg.URL + "/Videos/" + id + "/stream"
			q = url.Values{"static": {"true"}, "MediaSourceId": {id}}
		case file == tvFile:
			// One stream made as it goes, MPEG-TS with H.264 and AAC, as every TV that's sent
			// a video (DLNA) plays it. Jellyfin copies a picture or sound that already fits,
			// so most films only change box. It can't seek: ?start=S makes it from S seconds.
			upstream = j.cfg.URL + "/Videos/" + id + "/stream.ts"
			q = url.Values{
				"MediaSourceId": {id}, "DeviceId": {"boldly-tv"}, "Container": {"ts"}, "VideoCodec": {"h264"},
				"AudioCodec": {"aac"}, "TranscodingMaxAudioChannels": {"2"}, "BreakOnNonKeyFrames": {"true"},
				"VideoBitrate": {"7808000"}, "AudioBitrate": {"192000"}, "MaxStreamingBitrate": {"8000000"},
			}
			if s, err := strconv.Atoi(r.URL.Query().Get("start")); err == nil && s > 0 {
				q.Set("StartTimeTicks", strconv.FormatInt(int64(s)*10_000_000, 10))
			}
			if ps := r.URL.Query().Get("ps"); validID.MatchString(ps) {
				q.Set("PlaySessionId", ps)
			}
			if n, err := strconv.Atoi(r.URL.Query().Get("audio")); err == nil && n >= 0 {
				q.Set("AudioStreamIndex", strconv.Itoa(n))
			}
		case file == "master.m3u8":
			q = url.Values{
				"MediaSourceId": {id}, "DeviceId": {"boldly-ui"}, "VideoCodec": {"h264"}, "AudioCodec": {"aac"},
				"TranscodingMaxAudioChannels": {"2"}, "SegmentContainer": {"ts"},
				// Without a bitrate Jellyfin picks its lowest rung (416 px wide); 8 Mbit/s fits 1080p over the tailnet.
				"VideoBitrate": {"7808000"}, "AudioBitrate": {"192000"}, "MaxStreamingBitrate": {"8000000"},
			}
			if r.URL.Query().Get("keep") == "1" {
				// A copy kept on the device: 720p at 2.5 Mbit/s, about 1.1 GB an hour, as its own
				// device, so it never ends what this device is playing meanwhile.
				q.Set("DeviceId", "boldly-keep")
				q.Set("MaxWidth", "1280")
				q.Set("VideoBitrate", "2500000")
				q.Set("AudioBitrate", "160000")
				q.Set("MaxStreamingBitrate", "2700000")
			}
			if ps := r.URL.Query().Get("ps"); validID.MatchString(ps) {
				q.Set("PlaySessionId", ps) // the player reports with it: stopping ends this transcode
			}
			if n, err := strconv.Atoi(r.URL.Query().Get("audio")); err == nil && n >= 0 {
				q.Set("AudioStreamIndex", strconv.Itoa(n))
			}
			if n, err := strconv.Atoi(r.URL.Query().Get("sub")); err == nil && n >= 0 {
				q.Set("SubtitleStreamIndex", strconv.Itoa(n))
				q.Set("SubtitleMethod", "Encode")
			}
		default:
			for k, vs := range r.URL.Query() {
				if !isKeyParam(k) {
					q[k] = vs
				}
			}
		}
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, upstream+"?"+q.Encode(), nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		h, err := j.as(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		req.Header = h
		req.Header.Del("Accept")
		if rg := r.Header.Get("Range"); rg != "" {
			req.Header.Set("Range", rg)
		}
		res, err := streamClient.Do(req)
		if err != nil {
			http.Error(w, "jellyfin: "+err.Error(), http.StatusBadGateway)
			return
		}
		defer res.Body.Close()
		for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
			if v := res.Header.Get(h); v != "" {
				w.Header().Set(h, v)
			}
		}
		w.Header().Set("Cache-Control", cache)
		if strings.HasSuffix(file, ".m3u8") && res.StatusCode == http.StatusOK {
			body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
			body = StripKeys(body)
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
			w.WriteHeader(res.StatusCode)
			w.Write(body)
			return
		}
		w.WriteHeader(res.StatusCode)
		io.Copy(w, res.Body)
	})
}

func isKeyParam(k string) bool {
	k = strings.ToLower(k)
	return k == "api_key" || k == "apikey"
}

// keyParam matches an api_key or ApiKey query param with its separator and any "&" after it.
var keyParam = regexp.MustCompile(`(?i)([?&])api_?key=[^&"\s]*(&?)`)

// StripKeys removes api_key/ApiKey query params from every URI in an HLS playlist, plain lines
// and URI="..." attributes alike.
func StripKeys(playlist []byte) []byte {
	return keyParam.ReplaceAllFunc(playlist, func(m []byte) []byte {
		sub := keyParam.FindSubmatch(m)
		sep, amp := string(sub[1]), len(sub[2]) > 0
		switch {
		case sep == "?" && amp:
			return []byte("?")
		case sep == "&" && amp:
			return []byte("&")
		}
		return nil
	})
}
