package jellyfin

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/casaide/boldly-plugins/fakes"
)

func TestStripKeys(t *testing.T) {
	for in, want := range map[string]string{
		"main.m3u8?a=1&api_key=k&b=2":            "main.m3u8?a=1&b=2",
		"main.m3u8?api_key=k&b=2":                "main.m3u8?b=2",
		"main.m3u8?a=1&ApiKey=k":                 "main.m3u8?a=1",
		"main.m3u8?api_key=k":                    "main.m3u8",
		`#EXT-X-MEDIA:URI="subs.m3u8?api_key=k"`: `#EXT-X-MEDIA:URI="subs.m3u8"`,
		"#EXTINF:6.0,":                           "#EXTINF:6.0,",
	} {
		if got := string(StripKeys([]byte(in))); got != want {
			t.Errorf("StripKeys(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStream(t *testing.T) {
	fx := fakes.New(false)
	fake := httptest.NewServer(fx.Handler())
	defer fake.Close()
	j := New(Config{URL: fake.URL + fakes.Jellyfin, APIKey: fakes.APIKey})
	srv := httptest.NewServer(j.Stream())
	defer srv.Close()
	get := func(path string) (int, string) {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	id := "d1d2d3d4d5d6d7d8d9d0e1e2e3e4e5e6"
	code, body := get(StreamPrefix + id + "/master.m3u8?audio=2&sub=3&api_key=mine")
	if code != 200 || strings.Contains(body, "leaked") || !strings.Contains(body, "main.m3u8?MediaSourceId="+id+"&PlaySessionId=p1") {
		t.Errorf("master = %d %q", code, body)
	}
	if q := fx.StreamQueries[0]; !strings.Contains(q, "AudioStreamIndex=2") || !strings.Contains(q, "SubtitleStreamIndex=3") ||
		!strings.Contains(q, "SubtitleMethod=Encode") || strings.Contains(strings.ToLower(q), "api") {
		t.Errorf("master query sent = %q", q)
	}
	// The player's play session goes on to Jellyfin, so the transcode ends when it reports stop.
	ps := "0123456789abcdef0123456789abcdef"
	get(StreamPrefix + id + "/master.m3u8?ps=" + ps)
	get(StreamPrefix + id + "/master.m3u8?ps=../x")
	if q := fx.StreamQueries[1]; !strings.Contains(q, "PlaySessionId="+ps) {
		t.Errorf("play session not sent on: %q", q)
	}
	if q := fx.StreamQueries[2]; strings.Contains(q, "PlaySessionId") {
		t.Errorf("a bad play session was sent on: %q", q)
	}
	// A copy kept on the device is smaller (720p), and its transcode is its own, apart from
	// anything playing on this device meanwhile.
	get(StreamPrefix + id + "/master.m3u8?keep=1&ps=" + ps)
	if q := fx.StreamQueries[3]; !strings.Contains(q, "DeviceId=boldly-keep") || !strings.Contains(q, "MaxWidth=1280") ||
		!strings.Contains(q, "VideoBitrate=2500000") || !strings.Contains(q, "PlaySessionId="+ps) {
		t.Errorf("kept copy query = %q", q)
	}
	code, body = get(StreamPrefix + id + "/main.m3u8?PlaySessionId=p1&ApiKey=x")
	if code != 200 || strings.Contains(body, "leaked") || !strings.Contains(body, "hls1/main/0.ts\n") {
		t.Errorf("main = %d %q", code, body)
	}
	if code, body = get(StreamPrefix + id + "/hls1/main/0.ts"); code != 200 || body != "segment" {
		t.Errorf("segment = %d %q", code, body)
	}
	// The file itself comes as it is, a range at a time: a browser starts it at once and seeks
	// anywhere, and Jellyfin converts nothing.
	req, _ := http.NewRequest("GET", srv.URL+StreamPrefix+id+"/file", nil)
	req.Header.Set("Range", "bytes=4-8")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusPartialContent || string(b) != "whole" || res.Header.Get("Content-Range") == "" || res.Header.Get("Content-Type") != "video/mp4" {
		t.Errorf("file = %d %q %v", res.StatusCode, b, res.Header)
	}
	if q := fx.StreamQueries[len(fx.StreamQueries)-1]; !strings.Contains(q, "static=true") {
		t.Errorf("file query = %q", q)
	}
	// A TV gets one stream it plays, made from where it was asked to start, with the
	// player's session, so stopping ends the transcode.
	if code, body = get(StreamPrefix + id + "/tv?start=754&ps=" + ps + "&audio=1"); code != 200 || body != "segment" {
		t.Errorf("tv = %d %q", code, body)
	}
	if q := fx.StreamQueries[len(fx.StreamQueries)-1]; !strings.Contains(q, "StartTimeTicks=7540000000") || !strings.Contains(q, "DeviceId=boldly-tv") ||
		!strings.Contains(q, "VideoCodec=h264") || !strings.Contains(q, "PlaySessionId="+ps) || !strings.Contains(q, "AudioStreamIndex=1") || strings.Contains(q, "static") {
		t.Errorf("tv query = %q", q)
	}
	// The picture comes through Boldly with the key as a header, cacheable by its tag.
	res, err = http.Get(srv.URL + StreamPrefix + id + "/poster.jpg?tag=3f1a9c")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || res.Header.Get("Cache-Control") != "max-age=86400" {
		t.Errorf("poster = %d %q %q", res.StatusCode, res.Header.Get("Content-Type"), res.Header.Get("Cache-Control"))
	}
	// So does a film's wide backdrop, for carry on watching.
	res, err = http.Get(srv.URL + StreamPrefix + id + "/backdrop.jpg?tag=bd1")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if q := fx.StreamQueries[len(fx.StreamQueries)-1]; res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" || !strings.Contains(q, "maxWidth=960") {
		t.Errorf("backdrop = %d %q, query %q", res.StatusCode, res.Header.Get("Content-Type"), q)
	}
	for _, bad := range []string{"nothex/master.m3u8", id + "/../../System/Info", id + "/a/b/c/d/e.ts", id + "/x?y"} {
		if code, _ := get(StreamPrefix + bad); code != 404 {
			t.Errorf("%s = %d", bad, code)
		}
	}
	for _, q := range fx.StreamQueries {
		if strings.Contains(strings.ToLower(q), "api") {
			t.Errorf("key in a URL to Jellyfin: %q", q)
		}
	}
}

// A browser plays the file itself only when it can show the picture and hear the sound it
// would start with; anything else goes through HLS.
func TestBrowserPlays(t *testing.T) {
	v := func(codec string) mediaStream { return mediaStream{Type: "Video", Codec: codec} }
	a := func(codec string, def bool) mediaStream {
		return mediaStream{Type: "Audio", Codec: codec, IsDefault: def}
	}
	for _, c := range []struct {
		container string
		streams   []mediaStream
		want      bool
	}{
		{"mov,mp4,m4a,3gp,3g2,mj2", []mediaStream{v("h264"), a("aac", true)}, true},
		{"mp4", []mediaStream{v("h264"), a("ac3", false), a("aac", true)}, true},
		{"mp4", []mediaStream{v("h264"), a("ac3", true), a("aac", false)}, false},
		{"mp4", []mediaStream{v("hevc"), a("aac", true)}, false},
		{"webm", []mediaStream{v("vp9"), a("opus", false)}, true},
		{"mkv", []mediaStream{v("h264"), a("aac", true)}, false},
		{"mpeg", []mediaStream{v("mpeg2video"), a("ac3", true)}, false},
		{"mp4", []mediaStream{a("aac", true)}, false},
	} {
		if got := browserPlays(c.container, c.streams); got != c.want {
			t.Errorf("browserPlays(%q, %v) = %v", c.container, c.streams, got)
		}
	}
}
