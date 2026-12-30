package jellyfin

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/casaide/boldly-plugins/fakes"
	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly/caller"
)

func setup(t *testing.T) (*Jellyfin, *fakes.Fixtures) {
	f := fakes.New(false)
	srv := httptest.NewServer(f.Handler())
	t.Cleanup(srv.Close)
	return New(Config{URL: srv.URL + fakes.Jellyfin, APIKey: fakes.APIKey}), f
}

func do(t *testing.T, j *Jellyfin, id contract.CapabilityID, p contract.Params) contract.Value {
	t.Helper()
	v, err := j.Do(context.Background(), id, p)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestUnconfigured(t *testing.T) {
	j := New(Config{})
	if j.Configured() || j.Status(context.Background()).State != contract.ProviderUnconfigured {
		t.Error("no address should be unconfigured")
	}
}

func TestStatus(t *testing.T) {
	j, _ := setup(t)
	if st := j.Status(context.Background()); st.State != contract.ProviderOK || st.Detail != "nas 10.10.3" {
		t.Errorf("status = %+v", st)
	}
}

func TestSessions(t *testing.T) {
	j, _ := setup(t)
	s := do(t, j, contract.SessionList, contract.SessionListParams{}).Sessions
	if len(s) != 2 {
		t.Fatalf("sessions = %+v", s)
	}
	if s[0].Series != "The Expanse" || s[0].Title != "The Long Night" || s[0].State != contract.SessionPlaying || *s[0].Progress != 0.36 {
		t.Errorf("first session = %+v", s[0])
	}
	if tc := s[0].Transcode; tc == nil || tc.VideoCodec != "h264" || tc.Bitrate != 8200000 || tc.Hardware != "vaapi" || len(tc.Reasons) != 2 {
		t.Errorf("transcode = %+v", tc)
	}
	if s[1].State != contract.SessionPaused || s[1].Transcode != nil {
		t.Errorf("second session = %+v", s[1])
	}
}

func TestTranscodingOnly(t *testing.T) {
	j, _ := setup(t)
	s := do(t, j, contract.SessionList, contract.SessionListParams{Transcoding: true}).Sessions
	if len(s) != 1 || s[0].ID != "5e2c9f1a7b3d4e6f8a0b1c2d3e4f5a6b" {
		t.Errorf("transcodes = %+v", s)
	}
}

func TestLatest(t *testing.T) {
	j, _ := setup(t)
	m := do(t, j, contract.MediaLatest, contract.LimitParams{}).Media
	if len(m) != 4 || m[0].Title != "Dune: Part Two" || m[0].Year != 2024 || m[0].Type != contract.MediaMovie || m[1].Type != contract.MediaSeries {
		t.Fatalf("latest = %+v", m)
	}
	if m[0].Added == nil || m[0].Added.Day() != 9 {
		t.Errorf("added = %v", m[0].Added)
	}
	if m[0].Image != "/stream/jellyfin/d1d2d3d4d5d6d7d8d9d0e1e2e3e4e5e6/poster.jpg?tag=3f1a9c" || m[3].Image != "" {
		t.Errorf("images = %q, %q", m[0].Image, m[3].Image)
	}
}

func TestPlayback(t *testing.T) {
	j, f := setup(t)
	if v := do(t, j, contract.SessionPause, contract.IDParams{ID: "abc"}); v.Kind != contract.ValueNone {
		t.Errorf("value = %+v", v)
	}
	do(t, j, contract.SessionStop, contract.IDParams{ID: "abc"})
	if strings.Join(f.Commands, ",") != "abc Pause,abc Stop" {
		t.Errorf("commands = %v", f.Commands)
	}
}

// A page of a library says how many there are in all, not just how many it holds.
// A list can be just some items, by id: what is on a watch list.
func TestListIDs(t *testing.T) {
	j, _ := setup(t)
	id := map[string]string{}
	for _, f := range fakes.Films() {
		id[f.Name] = f.ID
	}
	v := do(t, j, contract.MediaList, contract.MediaListParams{Type: contract.MediaMovie, IDs: []string{id["Brazil"], id["Alien"]}})
	var got []string
	for _, m := range v.Media {
		got = append(got, m.Title)
	}
	if strings.Join(got, ",") != "Alien,Brazil" || v.Total != 2 {
		t.Fatalf("got %v, total %d", got, v.Total)
	}
	if _, err := j.Do(context.Background(), contract.MediaList, contract.MediaListParams{IDs: []string{"x/../y"}}); err == nil {
		t.Error("a bad id was sent on")
	}
}

func TestListTotal(t *testing.T) {
	j, _ := setup(t)
	v := do(t, j, contract.MediaList, contract.MediaListParams{Type: contract.MediaMovie, Limit: 1})
	if len(v.Media) != 1 || v.Total < 2 {
		t.Fatalf("page of %d, total %d", len(v.Media), v.Total)
	}
}

// A Jellyfin added by its address alone (a phone, which has no server key) is set up: its
// status asks the public info, which needs no key, and each person works as their linked
// account. Someone who hasn't linked one is told to.
func TestAddressOnly(t *testing.T) {
	f := fakes.New(false)
	srv := httptest.NewServer(f.Handler())
	t.Cleanup(srv.Close)
	j := New(Config{URL: srv.URL + fakes.Jellyfin})
	ctx := context.Background()
	if st := j.Status(ctx); !j.Configured() || st.State != contract.ProviderOK || st.Detail != "nas 10.10.3" {
		t.Fatalf("address only: configured %v, %+v", j.Configured(), st)
	}
	if _, err := j.Do(ctx, contract.MediaLatest, contract.LimitParams{Limit: 3}); !errors.Is(err, caller.ErrNotLinked) {
		t.Errorf("nobody linked: %v", err)
	}
	link, err := j.Link(ctx, "ana", fakes.JellyfinPassword)
	if err != nil {
		t.Fatal(err)
	}
	ana := caller.With(ctx, caller.Caller{ID: "ana", Linked: map[string]caller.Link{"jellyfin": link}})
	if v, err := j.Do(ana, contract.MediaLatest, contract.LimitParams{Limit: 3}); err != nil || len(v.Media) == 0 {
		t.Errorf("as Ana: %v %+v", err, v)
	}
	if _, err := j.Do(ana, contract.SessionPause, contract.IDParams{ID: "s1"}); err != nil {
		t.Errorf("pause as Ana: %v", err)
	}
}

// Someone of the household with no Jellyfin account of their own is never Jellyfin as someone
// else: what they'd watch or favourite would land on another person's account. They are
// asked to link theirs. Boldly with no household (the owner alone) uses the server's user.
func TestNoAccountIsNotSomeoneElse(t *testing.T) {
	j, f := setup(t)
	yes := true
	lou := caller.With(context.Background(), caller.Caller{ID: "lou", Name: "Lou", Role: "member"})
	film := brazil(t)
	if _, err := j.Do(lou, contract.MediaUpdate, contract.MediaUpdateParams{ID: film, Favourite: &yes}); !errors.Is(err, caller.ErrNotLinked) {
		t.Errorf("favourite without an account: %v", err)
	}
	if f.FavouriteOf(fakes.JellyfinUser, film) {
		t.Fatal("Lou's favourite went on the server user's account")
	}
	if _, err := j.Do(lou, contract.MediaLatest, contract.LimitParams{}); !errors.Is(err, caller.ErrNotLinked) {
		t.Errorf("reading without an account: %v", err)
	}
	owner := caller.With(context.Background(), caller.Caller{ID: caller.DefaultID, Name: "Owner", Role: "admin"})
	if _, err := j.Do(owner, contract.MediaLatest, contract.LimitParams{}); err != nil {
		t.Errorf("the owner alone: %v", err)
	}
}

func brazil(t *testing.T) string {
	for _, f := range fakes.Films() {
		if f.Name == "Brazil" {
			return f.ID
		}
	}
	t.Fatal("no Brazil")
	return ""
}

// Where each person left off comes with the item, in seconds; a watched item has none.
func TestResume(t *testing.T) {
	j, _ := setup(t)
	m := do(t, j, contract.MediaGet, contract.IDParams{ID: fakes.HalfLoop}).MediaItem
	if m.Resume != fakes.LeftOff {
		t.Errorf("resume = %d, want %d", m.Resume, fakes.LeftOff)
	}
	// Shown 16:9 although stored 1440 by 1080: its pixels are wide.
	if m.Aspect != 1.778 {
		t.Errorf("aspect = %v, want 1.778", m.Aspect)
	}
	// When they last watched it, so a place kept offline never undoes a later one.
	if m.LastPlayed == nil || !m.LastPlayed.Equal(fakes.LeftOffAt) {
		t.Errorf("last played = %v, want %v", m.LastPlayed, fakes.LeftOffAt)
	}
	if m := do(t, j, contract.MediaGet, contract.IDParams{ID: brazil(t)}).MediaItem; m.Resume != 0 {
		t.Errorf("never started: resume = %d", m.Resume)
	}
}

// Played on a device, an item continues where the person left off unless a start is given:
// 0 is from the beginning.
func TestPlayFrom(t *testing.T) {
	j, f := setup(t)
	dev := "5e2c9f1a7b3d4e6f8a0b1c2d3e4f5a6b"
	zero := 0
	do(t, j, contract.MediaPlay, contract.MediaPlayParams{ID: fakes.HalfLoop, Device: dev})
	do(t, j, contract.MediaPlay, contract.MediaPlayParams{ID: fakes.HalfLoop, Device: dev, Start: &zero})
	do(t, j, contract.MediaPlay, contract.MediaPlayParams{ID: brazil(t), Device: dev})
	want := dev + " PlayNow " + fakes.HalfLoop + " from 7200000000," + dev + " PlayNow " + fakes.HalfLoop + " from 0," + dev + " PlayNow " + brazil(t)
	if got := strings.Join(f.Commands, ","); got != want {
		t.Errorf("commands =\n%s\nwant\n%s", got, want)
	}
}

// Boldly's own player reports start, progress and stop as the person watching, so Jellyfin
// keeps their place and marks it watched near the end, for every other screen too.
func TestReportProgress(t *testing.T) {
	f := fakes.New(false)
	srv := httptest.NewServer(f.Handler())
	t.Cleanup(srv.Close)
	j := New(Config{URL: srv.URL + fakes.Jellyfin, APIKey: fakes.APIKey})
	link, err := j.Link(context.Background(), "sam", fakes.JellyfinPassword)
	if err != nil {
		t.Fatal(err)
	}
	sam := caller.With(context.Background(), caller.Caller{ID: "sam", Role: "member", Linked: map[string]caller.Link{"jellyfin": link}})
	ps := "0123456789abcdef0123456789abcdef"
	report := func(ev contract.PlayEvent, at int, paused bool) {
		t.Helper()
		if _, err := j.Do(sam, contract.MediaProgress, contract.MediaProgressParams{ID: fakes.HalfLoop, Event: ev, At: at, Paused: paused, Session: ps}); err != nil {
			t.Fatal(err)
		}
	}
	report(contract.PlayStart, 0, false)
	report(contract.PlayProgress, 600, true)
	report(contract.PlayStop, 1500, false)
	var got []string
	for _, r := range f.Reports {
		got = append(got, fmt.Sprintf("%s %d %v %v", r.Event, r.At, r.Paused, r.Session == ps && r.User == fakes.SamUser))
	}
	if s := strings.Join(got, ","); s != "start 0 false true,progress 600 true true,stop 1500 false true" {
		t.Errorf("reports = %s", s)
	}
	if p := f.Position(fakes.SamUser, fakes.HalfLoop); p != 1500 {
		t.Errorf("Sam's place = %d", p)
	}
	if p := f.Position(fakes.JellyfinUser, fakes.HalfLoop); p != fakes.LeftOff {
		t.Errorf("Ana's place moved to %d", p)
	}
	report(contract.PlayStop, 3200, false) // of 3300 s
	if !f.Played(fakes.SamUser, fakes.HalfLoop) || f.Position(fakes.SamUser, fakes.HalfLoop) != 0 {
		t.Error("stopped at the credits: not watched")
	}
	if _, err := j.Do(sam, contract.MediaProgress, contract.MediaProgressParams{ID: "../x", Event: contract.PlayStart}); err == nil {
		t.Error("a bad id was sent on")
	}
	if _, err := j.Do(sam, contract.MediaProgress, contract.MediaProgressParams{ID: fakes.HalfLoop, Event: "rewind"}); err == nil {
		t.Error("an unknown event was sent on")
	}
}

// Boldly acting with its server key (the owner alone, no account linked) has no Jellyfin
// person behind its reports, so Jellyfin would keep nothing: the place is written to the
// user Boldly acts as instead.
func TestReportWithServerKey(t *testing.T) {
	j, f := setup(t)
	ctx := context.Background()
	for _, ev := range []contract.PlayEvent{contract.PlayStart, contract.PlayProgress, contract.PlayStop} {
		if _, err := j.Do(ctx, contract.MediaProgress, contract.MediaProgressParams{ID: fakes.HalfLoop, Event: ev, At: 900}); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.Reports) != 3 {
		t.Errorf("reports = %+v", f.Reports)
	}
	if p := f.Position(fakes.JellyfinUser, fakes.HalfLoop); p != 900 {
		t.Errorf("place = %d", p)
	}
	j.Do(ctx, contract.MediaProgress, contract.MediaProgressParams{ID: fakes.HalfLoop, Event: contract.PlayStop, At: 3250})
	if !f.Played(fakes.JellyfinUser, fakes.HalfLoop) || f.Position(fakes.JellyfinUser, fakes.HalfLoop) != 0 {
		t.Error("stopped at the credits: not watched")
	}
}

// A film a browser plays as it is says where its file is, beside its HLS stream.
func TestDirect(t *testing.T) {
	j, _ := setup(t)
	v := do(t, j, contract.MediaGet, contract.IDParams{ID: fakes.HalfLoop})
	if v.MediaItem == nil || v.MediaItem.Direct != StreamPrefix+fakes.HalfLoop+"/file" || v.MediaItem.Stream == "" {
		t.Errorf("item = %+v", v.MediaItem)
	}
}

// An episode left half way doesn't hold its series back: once they go on to another, that is
// the one to carry on with, however little of it they've seen, then the one after it.
func TestCarryOnFollowsTheLastWatched(t *testing.T) {
	j, _ := setup(t)
	says := func(want string) {
		t.Helper()
		v := do(t, j, contract.MediaResume, contract.LimitParams{})
		if len(v.Media) != 1 {
			t.Fatalf("want %s alone: %+v", want, v.Media)
		}
		if got := fmt.Sprintf("%s@%d", v.Media[0].Title, v.Media[0].Resume); got != want {
			t.Errorf("carries on with %s, want %s", got, want)
		}
	}
	at := func(id string, ev contract.PlayEvent, sec int) {
		t.Helper()
		if _, err := j.Do(context.Background(), contract.MediaProgress, contract.MediaProgressParams{ID: id, Event: ev, At: sec}); err != nil {
			t.Fatal(err)
		}
	}
	says("Half Loop@720") // season 1, episode 2, left part way
	const cobel, first = "5e5e0000000000000000000000000015", "5e5e000000000000000000000000000b"
	at(cobel, contract.PlayStart, 0) // on to the next
	says("Hello, Ms. Cobel@0")
	at(cobel, contract.PlayStop, 1500)
	says("Hello, Ms. Cobel@1500")
	at(fakes.HalfLoop, contract.PlayStart, 720) // back to the one they left: its place is still there
	says("Half Loop@720")
	at(first, contract.PlayStart, 0)
	at(first, contract.PlayStop, 3290) // the first one, to its end: nothing new follows, so what's part way does
	says("Half Loop@720")
}

// Carry on watching is what someone stopped part way through, latest first, then the next
// episode of a series they finished one of; one card a series, each with a wide picture.
func TestCarryOn(t *testing.T) {
	j, _ := setup(t)
	ctx := context.Background()
	names := func() []string {
		t.Helper()
		v := do(t, j, contract.MediaResume, contract.LimitParams{})
		var out []string
		for _, m := range v.Media {
			out = append(out, fmt.Sprintf("%s@%d", m.Title, m.Resume))
		}
		return out
	}
	v := do(t, j, contract.MediaResume, contract.LimitParams{})
	if len(v.Media) != 1 || v.Media[0].ID != fakes.HalfLoop {
		t.Fatalf("at first: %+v", v.Media)
	}
	m := v.Media[0]
	if m.Resume != fakes.LeftOff || m.Minutes != 55 || m.Series != "Severance" || m.SeriesID != fakes.Severance || m.Season != 1 || m.Episode != 2 {
		t.Errorf("half loop: %+v", m)
	}
	if m.Wide == "" || !strings.HasPrefix(m.Wide, StreamPrefix+fakes.HalfLoop+"/") {
		t.Errorf("an episode's wide picture is its still: %q", m.Wide)
	}

	// Brazil stopped half way, later: it comes first.
	film := brazil(t)
	for _, ev := range []contract.PlayEvent{contract.PlayStart, contract.PlayStop} {
		if _, err := j.Do(ctx, contract.MediaProgress, contract.MediaProgressParams{ID: film, Event: ev, At: 3600}); err != nil {
			t.Fatal(err)
		}
	}
	if got := names(); len(got) != 2 || got[0] != "Brazil@3600" || got[1] != "Half Loop@720" {
		t.Errorf("after Brazil: %v", got)
	}
	// Half Loop watched to the end: the next one, the start of season 2, takes its place,
	// not started yet; Severance shows once.
	yes := true
	if _, err := j.Do(ctx, contract.MediaUpdate, contract.MediaUpdateParams{ID: fakes.HalfLoop, Played: &yes}); err != nil {
		t.Fatal(err)
	}
	if got := names(); len(got) != 2 || got[0] != "Brazil@3600" || got[1] != "Hello, Ms. Cobel@0" {
		t.Errorf("after Half Loop: %v", got)
	}
	// A film's wide picture is its backdrop, served here.
	v = do(t, j, contract.MediaResume, contract.LimitParams{Limit: 1})
	if len(v.Media) != 1 || !strings.HasPrefix(v.Media[0].Wide, StreamPrefix+film+"/backdrop.jpg?tag=") {
		t.Errorf("limit 1, film backdrop: %+v", v.Media)
	}
}
