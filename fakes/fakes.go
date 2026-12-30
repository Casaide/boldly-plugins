// Package fakes fakes the Netdata, Jellyfin and SilverBullet HTTP APIs with
// documented response shapes, so Boldly runs and tests without real services.
// Netdata series are simulated from the clock; SilverBullet pages live in memory.
package fakes

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed data
var data embed.FS

// Prefixes under which each fake service is mounted.
const (
	Netdata      = "/netdata"
	Jellyfin     = "/jellyfin"
	SilverBullet = "/silverbullet"
	APIKey       = "fixture-key"
)

// Fixtures is the fake server state.
type Fixtures struct {
	mu         sync.Mutex
	alert      bool
	pages      map[string]string
	modified   map[string]time.Time
	Commands   []string // Jellyfin playback commands received
	played     map[string]bool
	tokens     map[string]bool
	issued     int
	tokenUses  int
	favs       map[string]bool
	positions  map[string]int64     // user/item: where each person left off, in ticks
	lastPlayed map[string]time.Time // user/item: when each person last played it
	owners     map[string]string    // access token: whose it is
	// Reports are the playback reports Jellyfin received (/Sessions/Playing...), in order.
	Reports []Report
	// StreamQueries records the query of each /Videos request, to check no key is sent in a URL.
	StreamQueries []string
}

// New returns fixtures; alert makes Netdata report active alerts.
func New(alert bool) *Fixtures {
	f := &Fixtures{alert: alert, pages: map[string]string{}, modified: map[string]time.Time{}, played: map[string]bool{}, favs: map[string]bool{}, tokens: map[string]bool{},
		positions: map[string]int64{}, lastPlayed: map[string]time.Time{}, owners: map[string]string{}}
	fs.WalkDir(data, "data/space", func(path string, d fs.DirEntry, err error) error {
		if !d.IsDir() {
			b, _ := data.ReadFile(path)
			name := strings.TrimPrefix(path, "data/space/")
			f.pages[name] = string(b)
			f.modified[name] = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		}
		return nil
	})
	return f
}

// Alert reports whether simulated Netdata alerts are on.
func (f *Fixtures) Alert() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.alert
}

// SetAlert turns the simulated Netdata alerts on or off.
func (f *Fixtures) SetAlert(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alert = on
}

// Fixture libraries beyond films and TV: home videos in year folders, and a photo album.
const (
	HomeVideos = "70000000000000000000000000000001"
	PhotosLib  = "70000000000000000000000000000002"
	Folder2014 = "70000000000000000000000000000014"
	BeachDay   = "70000000000000000000000000000b01"
	Wedding    = "70000000000000000000000000000a01"
)

// Photo is the id of the wedding album's n-th photo, from 1.
func Photo(n int) string { return fmt.Sprintf("700000000000000000000000000f%04d", n) }

// JellyfinUser is the first fixture Jellyfin user, the one Boldly acts as by default.
const JellyfinUser = "a1b2c3d4e5f60718293a4b5c6d7e8f90"

// KidsUser is the second fixture Jellyfin user.
const KidsUser = "0f9e8d7c6b5a49382716051f2e3d4c5b"

// SamUser and GranUser are the personas' Jellyfin users; Lou has none yet.
const (
	SamUser = "7a6b5c4d3e2f10928374655647382910"
	// LivingRoomUser is the TV's own Jellyfin user.
	LivingRoomUser = "55667788990011223344556677889900"
	GranUser       = "1928374655647382910a6b5c4d3e2f7a"
)

// Favourite reports whether a Jellyfin item is the default user's favourite.
func (f *Fixtures) Favourite(id string) bool { return f.FavouriteOf(JellyfinUser, id) }

// FavouriteOf reports whether a Jellyfin item is user's favourite.
func (f *Fixtures) FavouriteOf(user, id string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.favs[user+"/"+id]
}

// SetPage writes a SilverBullet page, as someone else editing it would.
func (f *Fixtures) SetPage(name, content string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pages[name+".md"] = content
	f.modified[name+".md"] = time.Now()
}

// Page returns a SilverBullet page's content.
func (f *Fixtures) Page(name string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pages[name+".md"]
}

// DeletePage removes a SilverBullet page, as if it was never written.
func (f *Fixtures) DeletePage(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.pages, name+".md")
}

// Handler serves all three fake services under their prefixes.
func (f *Fixtures) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+Netdata+"/api/v1/info", file("netdata_info.json"))
	mux.HandleFunc("GET "+Netdata+"/api/v1/data", f.netdataData)
	mux.HandleFunc("GET "+Netdata+"/api/v1/charts", func(w http.ResponseWriter, r *http.Request) {
		all := map[string]map[string]string{}
		for id := range charts {
			all[id] = map[string]string{"id": id}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"charts": all})
	})
	mux.HandleFunc("GET "+Netdata+"/api/v1/alarms", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		name := map[bool]string{true: "netdata_alarms_active.json", false: "netdata_alarms_none.json"}[f.alert]
		f.mu.Unlock()
		file(name)(w, r)
	})

	jf := http.NewServeMux()
	jf.HandleFunc("GET /System/Info", file("jellyfin_system_info.json"))
	jf.HandleFunc("GET /Users", file("jellyfin_users.json"))
	jf.HandleFunc("GET /Sessions", file("jellyfin_sessions.json"))
	jf.HandleFunc("GET /Items/Latest", file("jellyfin_latest.json"))
	jf.HandleFunc("POST /Sessions/{id}/Playing/{command}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.Commands = append(f.Commands, r.PathValue("id")+" "+r.PathValue("command"))
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	f.library(jf)
	mux.HandleFunc("POST "+Jellyfin+"/Users/AuthenticateByName", f.authenticate) // the calls without a token
	mux.HandleFunc("GET "+Jellyfin+"/System/Info/Public", file("jellyfin_system_info.json"))
	mux.Handle(Jellyfin+"/", http.StripPrefix(Jellyfin, f.requireKey(jf)))

	mux.HandleFunc("GET "+SilverBullet+"/.fs", f.sbList)
	mux.HandleFunc("GET "+SilverBullet+"/.fs/{path...}", f.sbGet)
	mux.HandleFunc("PUT "+SilverBullet+"/.fs/{path...}", f.sbPut)
	return mux
}

func file(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		b, _ := data.ReadFile("data/" + name)
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	}
}

// JellyfinPassword is every fixture Jellyfin user's password.
const JellyfinPassword = "fixture-Pa55word!"

// authenticate fakes Jellyfin's login: the right password gets a new access token.
func (f *Fixtures) authenticate(w http.ResponseWriter, r *http.Request) {
	var in struct{ Username, Pw string }
	json.NewDecoder(r.Body).Decode(&in)
	ids := map[string]string{"ana": JellyfinUser, "kids": KidsUser, "sam": SamUser, "gran": GranUser}
	if ids[in.Username] == "" || in.Pw != JellyfinPassword {
		http.Error(w, "Invalid username or password entered.", http.StatusUnauthorized)
		return
	}
	f.mu.Lock()
	f.issued++
	tok := fmt.Sprintf("user-token-%s-%d", in.Username, f.issued)
	f.tokens[tok] = true
	f.owners[tok] = ids[in.Username]
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"User": map[string]string{"Id": ids[in.Username], "Name": in.Username}, "AccessToken": tok})
}

// Revoke turns every access token issued by the fake login away from now on.
func (f *Fixtures) Revoke() {
	f.mu.Lock()
	defer f.mu.Unlock()
	clear(f.tokens)
}

// Logins are the access tokens the fake login handed out and Jellyfin was later called
// with: proof that Boldly acted as the person.
func (f *Fixtures) TokenUses() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenUses
}

func (f *Fixtures) requireKey(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := r.Header.Get("Authorization")
		if i := strings.Index(a, `Token="`); i >= 0 {
			tok := strings.TrimSuffix(a[i+len(`Token="`):], `"`)
			f.mu.Lock()
			ok := f.tokens[tok]
			if ok {
				f.tokenUses++
			}
			f.mu.Unlock()
			if ok {
				h.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ownerKey{}, f.owner(tok))))
				return
			}
		}
		if !strings.Contains(a, `Token="`+APIKey+`"`) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	})
}

type ownerKey struct{}

func (f *Fixtures) owner(tok string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.owners[tok]
}

// Report is one playback report: start, progress or stop of an item, at a second, by the
// user whose token sent it ("" for the server key, which Jellyfin keeps no position for).
type Report struct {
	Event, Item, Session, User string
	At                         int
	Paused                     bool
}

// Severance is a series of two seasons: Good News About Hell, Half Loop, then Hello, Ms. Cobel.
const Severance = "5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e5e"

// HalfLoop is a Severance episode everyone stopped 12 minutes into: something to continue.
const HalfLoop = "5e5e000000000000000000000000000c"

// LeftOff is the default resume point of every user's HalfLoop, in seconds.
const LeftOff = 720

// LeftOffAt is when every user last played HalfLoop, until they play it again.
var LeftOffAt = time.Date(2026, 12, 1, 20, 0, 0, 0, time.UTC)

// Position is where user left off in item, in seconds: 0 when they haven't, or finished it.
func (f *Fixtures) Position(user, item string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return int(f.position(user, item) / 10_000_000)
}

// position needs f.mu held.
func (f *Fixtures) position(user, item string) int64 {
	if t, ok := f.positions[user+"/"+item]; ok {
		return t
	}
	if item == HalfLoop {
		return LeftOff * 10_000_000
	}
	return 0
}

// Played reports whether user has watched item.
func (f *Fixtures) Played(user, item string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.played[user+"/"+item]
}

// userData is an item's user data as Jellyfin gives it; needs f.mu held.
func (f *Fixtures) userData(user, id string) map[string]any {
	d := map[string]any{"Played": f.played[user+"/"+id], "IsFavorite": f.favs[user+"/"+id], "PlaybackPositionTicks": f.position(user, id)}
	if t, ok := f.lastPlayed[user+"/"+id]; ok {
		d["LastPlayedDate"] = t.Format(time.RFC3339Nano)
	} else if id == HalfLoop {
		d["LastPlayedDate"] = LeftOffAt.Format(time.RFC3339Nano)
	}
	return d
}

// stopped keeps where user stopped as Jellyfin does: past 90% it is watched and starts over
// next time, under 5% it was never really started. Needs f.mu held.
func (f *Fixtures) stopped(user, item string, ticks, runtime int64) {
	key := user + "/" + item
	switch {
	case runtime > 0 && ticks*10 >= runtime*9:
		f.played[key], f.positions[key] = true, 0
	case runtime > 0 && ticks*20 < runtime:
		f.positions[key] = 0
	default:
		f.positions[key] = ticks
	}
}

// Fake drive ids as smartd names them.
const (
	DiskBad  = "WDC_WD30EFRX_68EUZN0-WD_WCC4N1234567"
	DiskGood = "ST2000DM008_2UB102-ZK30AB12"
)

// charts maps chart ids to dimension labels and a simulated value per dimension at time t.
var charts = map[string]struct {
	labels []string
	value  func(dim int, t float64) float64
}{
	"system.cpu": {
		[]string{"time", "guest_nice", "guest", "steal", "softirq", "irq", "user", "system", "nice", "iowait"},
		func(d int, t float64) float64 {
			return []float64{0, 0, 0, 1.2, 0.3, 38 + 22*math.Sin(t/30), 9 + 4*math.Sin(t/11), 0.5, 2 + math.Sin(t/7)}[d]
		},
	},
	"system.load": {
		[]string{"time", "load1", "load5", "load15"},
		func(d int, t float64) float64 { return []float64{5.1 + 1.5*math.Sin(t/40), 4.6, 3.9}[d] },
	},
	"system.ram": {
		[]string{"time", "free", "used", "cached", "buffers"},
		func(d int, t float64) float64 { return []float64{6100, 14800 + 400*math.Sin(t/60), 10200, 900}[d] },
	},
	// Two drives: one with pending sectors, one healthy.
	"smartd_log.current_pending_sector_count": {[]string{"time", DiskBad, DiskGood}, func(d int, t float64) float64 { return []float64{8, 0}[d] }},
	"smartd_log.reallocated_sectors_count":    {[]string{"time", DiskBad, DiskGood}, func(d int, t float64) float64 { return 0 }},
	"smartd_log.temperature_celsius":          {[]string{"time", DiskBad, DiskGood}, func(d int, t float64) float64 { return []float64{41, 36}[d] }},
	// Two mirrors, one degraded.
	"mdstat.md125_disks":     {[]string{"time", "inuse", "down"}, func(d int, t float64) float64 { return []float64{2, 0}[d] }},
	"mdstat.md126_disks":     {[]string{"time", "inuse", "down"}, func(d int, t float64) float64 { return []float64{1, 1}[d] }},
	"mdstat.md126_operation": {[]string{"time", "check", "resync", "recovery", "reshape"}, func(d int, t float64) float64 { return 0 }},
	// One wired link with FIFO overflows.
	"net.eth0":        {[]string{"time", "received", "sent"}, func(d int, t float64) float64 { return []float64{1200, -340}[d] }},
	"net_errors.eth0": {[]string{"time", "inbound", "outbound"}, func(d int, t float64) float64 { return 0 }},
	"net_fifo.eth0":   {[]string{"time", "receive", "transmit"}, func(d int, t float64) float64 { return []float64{3, 0}[d] }},
	"apps.cpu": {
		[]string{"time", "jellyfin", "ffmpeg", "netdata", "dockerd", "qbittorrent", "silverbullet", "sshd", "kernel"},
		func(d int, t float64) float64 {
			return []float64{12 + 3*math.Sin(t/9), 210 + 40*math.Sin(t/30), 2.1, 3.4, 18 + 6*math.Sin(t/13), 0.4, 0.1, 5.5}[d]
		},
	},
}

// netdataData serves /api/v1/data?chart=..&after=-N&points=P&format=json: {"labels": [...], "data": [[t, v...], ...]}, newest first.
func (f *Fixtures) netdataData(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	c, ok := charts[q.Get("chart")]
	if !ok {
		http.Error(w, "chart not found", http.StatusNotFound)
		return
	}
	after, _ := strconv.Atoi(q.Get("after"))
	points, _ := strconv.Atoi(q.Get("points"))
	now := time.Now().Unix()
	step := max(1, -after/max(points, 1))
	rows := [][]float64{}
	for i := 0; i < points; i++ {
		t := now - int64(i*step)
		row := []float64{float64(t)}
		for d := range c.labels[1:] {
			row = append(row, math.Round(c.value(d, float64(t))*1000)/1000)
		}
		rows = append(rows, row)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"labels": c.labels, "data": rows})
}

func (f *Fixtures) sbList(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	list := []map[string]any{}
	for name, content := range f.pages {
		ms := f.modified[name].UnixMilli()
		list = append(list, map[string]any{
			"name": name, "created": ms, "lastModified": ms,
			"contentType": "text/markdown", "size": len(content), "perm": "rw",
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i]["name"].(string) < list[j]["name"].(string) })
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(list)
}

func sbPath(r *http.Request) string { return r.PathValue("path") }

func (f *Fixtures) sbGet(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	content, ok := f.pages[sbPath(r)]
	f.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/markdown")
	io.WriteString(w, content)
}

func (f *Fixtures) sbPut(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.pages[sbPath(r)] = string(b)
	f.modified[sbPath(r)] = time.Now()
	f.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

// library fakes browsing, item detail, user data, devices, remote play, library scan and HLS.
func (f *Fixtures) library(jf *http.ServeMux) {
	latest := func(user string) []map[string]any {
		var items []map[string]any
		b, _ := data.ReadFile("data/jellyfin_latest.json")
		json.Unmarshal(b, &items)
		f.mu.Lock()
		defer f.mu.Unlock()
		for _, it := range items {
			id, _ := it["Id"].(string)
			it["UserData"] = f.userData(user, id)
			it["Overview"] = "Fixture overview of " + it["Name"].(string) + "."
			it["RunTimeTicks"] = 99_000_000_000
		}
		return items
	}
	// children is what each series and season holds: Severance has two seasons of episodes.
	children := func(user string) map[string][]map[string]any {
		const severance = Severance
		id := func(n int) string { return fmt.Sprintf("5e5e0000000000000000000000%06x", n) }
		f.mu.Lock()
		defer f.mu.Unlock()
		episode := func(n, season, ep int, name string) map[string]any {
			return map[string]any{"Name": name, "Id": id(n), "Type": "Episode", "SeriesName": "Severance", "SeriesId": severance, "ParentIndexNumber": season, "ParentId": id(season),
				"ImageTags":   map[string]string{"Primary": "still" + strconv.Itoa(n)},
				"IndexNumber": ep, "Overview": "Fixture episode " + name + ".", "RunTimeTicks": 33_000_000_000,
				"UserData": f.userData(user, id(n))}
		}
		photos := []map[string]any{}
		for n := 1; n <= 3; n++ {
			photos = append(photos, map[string]any{"Name": fmt.Sprintf("IMG_%04d", n), "Id": Photo(n), "Type": "Photo", "ParentId": Wedding,
				"ImageTags": map[string]string{"Primary": "p" + strconv.Itoa(n)}, "ProductionYear": 2024,
				"PremiereDate": fmt.Sprintf("2024-06-15T14:%02d:00.0000000Z", 10+n), "CameraMake": "Google", "CameraModel": "Pixel 8",
				"Latitude": 51.501, "Longitude": -0.142, "Album": "Wedding"})
		}
		return map[string][]map[string]any{
			HomeVideos: {{"Name": "2014", "Id": Folder2014, "Type": "Folder", "ParentId": HomeVideos}},
			Folder2014: {{"Name": "Beach day", "Id": BeachDay, "Type": "Video", "ParentId": Folder2014, "RunTimeTicks": 3_000_000_000}},
			PhotosLib:  {{"Name": "Wedding", "Id": Wedding, "Type": "PhotoAlbum", "ParentId": PhotosLib}},
			Wedding:    photos,
			severance: {
				{"Name": "Season 1", "Id": id(1), "Type": "Season", "SeriesName": "Severance", "IndexNumber": 1, "UserData": map[string]bool{}},
				{"Name": "Season 2", "Id": id(2), "Type": "Season", "SeriesName": "Severance", "IndexNumber": 2, "UserData": map[string]bool{}},
			},
			id(1): {episode(11, 1, 1, "Good News About Hell"), episode(12, 1, 2, "Half Loop")},
			id(2): {episode(21, 2, 1, "Hello, Ms. Cobel")},
		}
	}
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(v)
	}
	// all is the whole library: the latest items and the generated films, by sort name.
	all := func(user string) []map[string]any {
		items := latest(user)
		for _, film := range Films() {
			items = append(items, map[string]any{"Name": film.Name, "Id": film.ID, "Type": "Movie", "ProductionYear": 2000, "BackdropImageTags": []string{"bd" + film.ID[:6]},
				"UserData": f.userData(user, film.ID), "Overview": "Fixture film " + film.Name + ".", "RunTimeTicks": 72_000_000_000})
		}
		sort.SliceStable(items, func(i, j int) bool {
			return SortName(items[i]["Name"].(string)) < SortName(items[j]["Name"].(string))
		})
		return items
	}
	// Items filters like Jellyfin: what a parent holds, or type, sort-name range, a search
	// term, ids, and a limit.
	jf.HandleFunc("GET /Users/{user}/Items", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if parent := q.Get("ParentId"); parent != "" {
			kids := children(r.PathValue("user"))[parent]
			if kids == nil {
				kids = []map[string]any{}
			}
			writeJSON(w, map[string]any{"Items": kids})
			return
		}
		if q.Get("IncludeItemTypes") == "Episode" && q.Get("SortBy") == "DatePlayed" { // what was watched last, first
			eps := []map[string]any{}
			for _, kids := range children(r.PathValue("user")) {
				for _, it := range kids {
					if it["Type"] == "Episode" {
						eps = append(eps, it)
					}
				}
			}
			last := func(it map[string]any) string {
				s, _ := it["UserData"].(map[string]any)["LastPlayedDate"].(string)
				return s
			}
			sort.SliceStable(eps, func(i, j int) bool { return last(eps[i]) > last(eps[j]) })
			writeJSON(w, map[string]any{"Items": eps})
			return
		}
		from, before := strings.ToLower(q.Get("NameStartsWithOrGreater")), strings.ToLower(q.Get("NameLessThan"))
		term := strings.ToLower(q.Get("SearchTerm"))
		var ids []string
		if s := q.Get("Ids"); s != "" {
			ids = strings.Split(s, ",")
		}
		limit, _ := strconv.Atoi(q.Get("Limit"))
		start, _ := strconv.Atoi(q.Get("StartIndex"))
		out, total := []map[string]any{}, 0
		for _, it := range all(r.PathValue("user")) {
			name := it["Name"].(string)
			sn := SortName(name)
			switch {
			case it["Type"] != q.Get("IncludeItemTypes"), from != "" && sn < from, before != "" && sn >= before,
				term != "" && !strings.Contains(strings.ToLower(name), term), ids != nil && !slices.Contains(ids, it["Id"].(string)):
				continue
			}
			total++
			if total <= start || limit > 0 && len(out) == limit {
				continue // counted, as Jellyfin's TotalRecordCount counts past the page
			}
			out = append(out, it)
		}
		writeJSON(w, map[string]any{"Items": out, "TotalRecordCount": total})
	})
	// Resume is what a person stopped part way through, latest first, as Jellyfin lists it.
	jf.HandleFunc("GET /UserItems/Resume", func(w http.ResponseWriter, r *http.Request) {
		user := r.URL.Query().Get("userId")
		items := all(user)
		for _, kids := range children(user) {
			items = append(items, kids...)
		}
		f.mu.Lock()
		out := []map[string]any{}
		for _, it := range items {
			id := it["Id"].(string)
			if !f.played[user+"/"+id] && f.position(user, id) > 0 {
				out = append(out, it)
			}
		}
		last := func(it map[string]any) string {
			s, _ := it["UserData"].(map[string]any)["LastPlayedDate"].(string)
			return s
		}
		f.mu.Unlock()
		sort.SliceStable(out, func(i, j int) bool { return last(out[i]) > last(out[j]) })
		if n, _ := strconv.Atoi(r.URL.Query().Get("Limit")); n > 0 && len(out) > n {
			out = out[:n]
		}
		writeJSON(w, map[string]any{"Items": out, "TotalRecordCount": len(out)})
	})
	// NextUp is the episode after the last one a person watched of each series; with
	// EnableResumable=false, not one they are part way through.
	jf.HandleFunc("GET /Shows/NextUp", func(w http.ResponseWriter, r *http.Request) {
		user := r.URL.Query().Get("userId")
		kids := children(user)
		var eps []map[string]any
		for _, season := range kids[Severance] {
			eps = append(eps, kids[season["Id"].(string)]...)
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		out, seen := []map[string]any{}, -1
		for i, ep := range eps {
			if f.played[user+"/"+ep["Id"].(string)] {
				seen = i
			}
		}
		if seen >= 0 && seen+1 < len(eps) {
			next := eps[seen+1]
			if r.URL.Query().Get("EnableResumable") != "false" || f.position(user, next["Id"].(string)) == 0 {
				out = append(out, next)
			}
		}
		writeJSON(w, map[string]any{"Items": out, "TotalRecordCount": len(out)})
	})
	views := []map[string]any{
		{"Name": "Films", "Id": "70000000000000000000000000000003", "Type": "CollectionFolder", "CollectionType": "movies"},
		{"Name": "Home videos", "Id": HomeVideos, "Type": "CollectionFolder", "CollectionType": "homevideos"},
		{"Name": "Photos", "Id": PhotosLib, "Type": "CollectionFolder", "CollectionType": "homevideos"},
	}
	jf.HandleFunc("GET /Users/{user}/Views", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"Items": views})
	})
	jf.HandleFunc("GET /Users/{user}/Items/{id}", func(w http.ResponseWriter, r *http.Request) {
		items := append(all(r.PathValue("user")), views...)
		for _, kids := range children(r.PathValue("user")) {
			items = append(items, kids...)
		}
		for _, it := range items {
			if it["Id"] == r.PathValue("id") {
				it["Container"] = "mov,mp4,m4a,3gp,3g2,mj2"
				it["MediaStreams"] = []map[string]any{
					{"Type": "Video", "Index": 0, "DisplayTitle": "1080p H264", "Codec": "h264", "Width": 1440, "Height": 1080, "AspectRatio": "16:9"},
					{"Type": "Audio", "Index": 1, "DisplayTitle": "English - AAC - Stereo", "Codec": "aac", "IsDefault": true},
					{"Type": "Audio", "Index": 2, "DisplayTitle": "French - AC3 - 5.1", "Codec": "ac3"},
					{"Type": "Subtitle", "Index": 3, "DisplayTitle": "English - SRT", "Codec": "srt"},
				}
				writeJSON(w, it)
				return
			}
		}
		http.NotFound(w, r)
	})
	userData := func(m map[string]bool, on bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			f.mu.Lock()
			m[r.PathValue("user")+"/"+r.PathValue("id")] = on
			f.mu.Unlock()
			w.WriteHeader(http.StatusOK)
		}
	}
	jf.HandleFunc("POST /Users/{user}/PlayedItems/{id}", userData(f.played, true))
	jf.HandleFunc("DELETE /Users/{user}/PlayedItems/{id}", userData(f.played, false))
	jf.HandleFunc("POST /Users/{user}/FavoriteItems/{id}", userData(f.favs, true))
	jf.HandleFunc("DELETE /Users/{user}/FavoriteItems/{id}", userData(f.favs, false))
	jf.HandleFunc("GET /Devices", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"Items": []map[string]string{
			{"Name": "Living Room TV", "AppName": "Jellyfin Android TV", "LastUserName": "ana"},
			{"Name": "Bedroom TV", "AppName": "Jellyfin for Android TV", "LastUserName": "ana"},
			{"Name": "Firefox", "AppName": "Jellyfin Web", "LastUserName": "ana"},
		}})
	})
	record := func(cmd string) {
		f.mu.Lock()
		f.Commands = append(f.Commands, cmd)
		f.mu.Unlock()
	}
	jf.HandleFunc("POST /Sessions/{id}/Playing", func(w http.ResponseWriter, r *http.Request) {
		cmd := r.PathValue("id") + " " + r.URL.Query().Get("PlayCommand") + " " + r.URL.Query().Get("ItemIds")
		if t := r.URL.Query().Get("StartPositionTicks"); t != "" {
			cmd += " from " + t
		}
		record(cmd)
		w.WriteHeader(http.StatusNoContent)
	})
	// runtime is an item's length in ticks, from anywhere in the library.
	runtime := func(user, id string) int64 {
		items := all(user)
		for _, kids := range children(user) {
			items = append(items, kids...)
		}
		for _, it := range items {
			if it["Id"] == id {
				n, _ := it["RunTimeTicks"].(int)
				return int64(n)
			}
		}
		return 0
	}
	// Playback reports, as Jellyfin keeps them: the person whose token sent them gets the
	// position; the server key has no person, so nothing is kept for it.
	report := func(event string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var in struct {
				ItemId, PlaySessionId, MediaSourceId string
				PositionTicks                        int64
				IsPaused                             bool
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.ItemId == "" {
				http.Error(w, "bad report", http.StatusBadRequest)
				return
			}
			user, _ := r.Context().Value(ownerKey{}).(string)
			rt := runtime(user, in.ItemId)
			f.mu.Lock()
			f.Reports = append(f.Reports, Report{Event: event, Item: in.ItemId, Session: in.PlaySessionId, User: user, At: int(in.PositionTicks / 10_000_000), Paused: in.IsPaused})
			if user != "" {
				f.lastPlayed[user+"/"+in.ItemId] = time.Now().UTC()
			}
			if user != "" && event == "stop" {
				f.stopped(user, in.ItemId, in.PositionTicks, rt)
			} else if user != "" {
				f.positions[user+"/"+in.ItemId] = in.PositionTicks
			}
			f.mu.Unlock()
			w.WriteHeader(http.StatusNoContent)
		}
	}
	jf.HandleFunc("POST /Sessions/Playing/Progress", report("progress"))
	jf.HandleFunc("POST /Sessions/Playing/Stopped", report("stop"))
	jf.HandleFunc("POST /Sessions/Playing", report("start"))
	// Setting a person's user data directly, which the server key may do for anyone.
	jf.HandleFunc("POST /UserItems/{id}/UserData", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			PlaybackPositionTicks *int64
			Played                *bool
			LastPlayedDate        *time.Time
		}
		user := r.URL.Query().Get("userId")
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || user == "" {
			http.Error(w, "bad user data", http.StatusBadRequest)
			return
		}
		f.mu.Lock()
		key := user + "/" + r.PathValue("id")
		if in.LastPlayedDate != nil { // as Jellyfin: only what's said is changed
			f.lastPlayed[key] = *in.LastPlayedDate
		}
		if in.PlaybackPositionTicks != nil {
			f.positions[key] = *in.PlaybackPositionTicks
		}
		if in.Played != nil {
			f.played[key] = *in.Played
		}
		f.mu.Unlock()
		w.WriteHeader(http.StatusOK)
	})
	jf.HandleFunc("POST /Library/Refresh", func(w http.ResponseWriter, r *http.Request) {
		record("Library/Refresh")
		w.WriteHeader(http.StatusNoContent)
	})
	// Pictures: a coloured PNG for any item with a tag, and the key must come as a header.
	jf.HandleFunc("GET /Items/{id}/Images/{kind...}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.StreamQueries = append(f.StreamQueries, r.URL.RawQuery)
		f.mu.Unlock()
		if r.URL.Query().Get("tag") == "" || !strings.Contains(r.Header.Get("Authorization"), APIKey) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(poster(r.PathValue("id")))
	})
	jf.HandleFunc("GET /Videos/{id}/{file...}", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.StreamQueries = append(f.StreamQueries, r.URL.RawQuery)
		f.mu.Unlock()
		switch file := r.PathValue("file"); {
		case file == "master.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			io.WriteString(w, "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=4000000\nmain.m3u8?MediaSourceId="+r.PathValue("id")+"&api_key=leaked&PlaySessionId=p1\n")
		case file == "main.m3u8":
			w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
			io.WriteString(w, "#EXTM3U\n#EXTINF:6.0,\nhls1/main/0.ts?ApiKey=leaked\n#EXT-X-ENDLIST\n")
		case strings.HasSuffix(file, ".ts"):
			w.Header().Set("Content-Type", "video/mp2t")
			io.WriteString(w, "segment")
		case file == "stream" && r.URL.Query().Get("static") == "true":
			w.Header().Set("Content-Type", "video/mp4")
			http.ServeContent(w, r, "film.mp4", time.Time{}, strings.NewReader("the whole film, as it is on disk"))
		default:
			http.NotFound(w, r)
		}
	})
}

// poster is a small solid picture, coloured by the item's id, so screens show where pictures go.
func poster(id string) []byte {
	h := fnv.New32a()
	h.Write([]byte(id))
	n := h.Sum32()
	img := image.NewRGBA(image.Rect(0, 0, 40, 60))
	draw.Draw(img, img.Bounds(), &image.Uniform{color.RGBA{uint8(n), uint8(n >> 8), uint8(n >> 16), 255}}, image.Point{}, draw.Src)
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}
