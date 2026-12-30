package jellyfin

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly/caller"
)

// validID is Jellyfin's item, user and session id: hex, sometimes with dashes. Ids go into
// URL paths sent with the admin key, so nothing else is let through.
var validID = regexp.MustCompile(`^[0-9a-fA-F-]{8,64}$`)

func checkID(what, id string) error {
	if !validID.MatchString(id) {
		return fmt.Errorf("jellyfin: bad %s id %q", what, id)
	}
	return nil
}

// item is the part of a Jellyfin BaseItemDto Boldly reads.
type item struct {
	Id, Name, Type, SeriesName, DateCreated, Overview string
	PremiereDate, CameraMake, CameraModel, Album      string
	Latitude, Longitude                               *float64
	CollectionType, ParentId, Container, SeriesId     string
	BackdropImageTags, ParentBackdropImageTags        []string
	ParentBackdropItemId                              string
	ProductionYear, ParentIndexNumber, IndexNumber    int
	RunTimeTicks                                      int64
	ImageTags                                         map[string]string
	UserData                                          *struct {
		Played, IsFavorite    bool
		PlaybackPositionTicks int64
		LastPlayedDate        string
	}
	MediaStreams []mediaStream
}

type mediaStream struct {
	Type, DisplayTitle, Language, Codec, AspectRatio string
	Index, Width, Height                             int
	IsDefault                                        bool
}

// aspect is a picture's shape as shown, width over height: Jellyfin's display aspect
// ("16:9", "2.35:1"), which counts a file's non-square pixels, else its stored size.
func aspect(s mediaStream) float64 {
	if w, h, ok := strings.Cut(s.AspectRatio, ":"); ok {
		a, errA := strconv.ParseFloat(strings.TrimSpace(w), 64)
		b, errB := strconv.ParseFloat(strings.TrimSpace(h), 64)
		if errA == nil && errB == nil && a > 0 && b > 0 {
			return math.Round(a/b*1000) / 1000
		}
	}
	if s.Width > 0 && s.Height > 0 {
		return math.Round(float64(s.Width)/float64(s.Height)*1000) / 1000
	}
	return 0
}

func (j *Jellyfin) media(it item) contract.MediaItem {
	m := contract.MediaItem{
		ID: it.Id, Provider: "jellyfin", Title: it.Name, Series: it.SeriesName,
		Type: cmp.Or(mediaTypes[it.Type], contract.MediaOther), Year: it.ProductionYear,
		Overview: it.Overview, Season: it.ParentIndexNumber, Episode: it.IndexNumber,
		Minutes: int(it.RunTimeTicks / 600_000_000),
	}
	if it.Type != "Episode" {
		m.Season, m.Episode = 0, 0
	}
	if it.UserData != nil {
		m.Played, m.Favourite = it.UserData.Played, it.UserData.IsFavorite
		if !m.Played {
			m.Resume = int(it.UserData.PlaybackPositionTicks / ticksPerSecond)
		}
		if t, err := time.Parse(time.RFC3339Nano, it.UserData.LastPlayedDate); err == nil {
			m.LastPlayed = &t
		}
	}
	m.Image = poster(it.Id, it.ImageTags["Primary"])
	m.Wide = wide(it)
	m.Collection, m.Parent, m.SeriesID = it.CollectionType, it.ParentId, it.SeriesId
	if it.Type == "Photo" && m.Image != "" {
		m.Picture = strings.Replace(m.Image, "/"+posterFile, "/"+pictureFile, 1)
	}
	if it.Type == "Photo" {
		if t, err := time.Parse(time.RFC3339, it.PremiereDate); err == nil {
			m.Taken = &t
		}
		m.Camera = strings.TrimSpace(it.CameraMake + " " + strings.TrimPrefix(it.CameraModel, it.CameraMake))
		if it.Latitude != nil && it.Longitude != nil && (*it.Latitude != 0 || *it.Longitude != 0) {
			m.Place = fmt.Sprintf("%.3f, %.3f", *it.Latitude, *it.Longitude)
		}
		m.Album = it.Album
	}
	return m
}

// What every ordinary browser plays from the file as it is: anything else goes through HLS.
var (
	browserContainers = map[string]bool{"mp4": true, "m4v": true, "webm": true}
	browserVideo      = map[string]bool{"h264": true, "vp9": true, "av1": true}
	browserAudio      = map[string]bool{"aac": true, "mp3": true, "opus": true}
)

// browserPlays reports whether a browser plays the file itself: its container (Jellyfin may
// list several names, "mov,mp4,m4a"), its video and its default audio track.
func browserPlays(container string, streams []mediaStream) bool {
	inBox := false
	for _, c := range strings.Split(strings.ToLower(container), ",") {
		inBox = inBox || browserContainers[strings.TrimSpace(c)]
	}
	if !inBox {
		return false
	}
	video, audio, firstAudio := false, "", ""
	for _, s := range streams {
		switch s.Type {
		case "Video":
			if video || !browserVideo[strings.ToLower(s.Codec)] {
				return false // more than one picture, or one a browser can't show
			}
			video = true
		case "Audio":
			if firstAudio == "" {
				firstAudio = strings.ToLower(s.Codec)
			}
			if s.IsDefault {
				audio = strings.ToLower(s.Codec)
			}
		}
	}
	audio = cmp.Or(audio, firstAudio)
	return video && (audio == "" || browserAudio[audio])
}

// poster is where Boldly serves an item's picture, so a screen that can't reach Jellyfin, or
// has no key for it, still shows it; "" when the item has none.
func poster(id, tag string) string {
	if tag == "" {
		return ""
	}
	return StreamPrefix + id + "/" + posterFile + "?tag=" + url.QueryEscape(tag)
}

const fields = "Overview,DateCreated,MediaStreams,ParentId,Container"

// wide is an item's 16:9 picture: an episode's or home video's own still, else its
// backdrop, else its series' backdrop; "" when there is none.
func wide(it item) string {
	switch {
	case (it.Type == "Episode" || it.Type == "Video") && it.ImageTags["Primary"] != "":
		return poster(it.Id, it.ImageTags["Primary"])
	case len(it.BackdropImageTags) > 0:
		return backdrop(it.Id, it.BackdropImageTags[0])
	case it.ParentBackdropItemId != "" && len(it.ParentBackdropImageTags) > 0 && validID.MatchString(it.ParentBackdropItemId):
		return backdrop(it.ParentBackdropItemId, it.ParentBackdropImageTags[0])
	}
	return ""
}

func backdrop(id, tag string) string {
	return StreamPrefix + id + "/" + backdropFile + "?tag=" + url.QueryEscape(tag)
}

// resume is carry on watching, what the person watched last first: films and videos they
// stopped part way through, and each series once, going on from the episode they watched
// last. That is the episode itself while it isn't finished, even one barely begun, else the
// one after it; an earlier episode left half way doesn't hold the series back.
func (j *Jellyfin) resume(ctx context.Context, limit int) ([]contract.MediaItem, error) {
	user, err := j.userID(ctx)
	if err != nil {
		return nil, err
	}
	limit = cmp.Or(limit, 20)
	q := url.Values{"userId": {user}, "Limit": {strconv.Itoa(limit)}, "MediaTypes": {"Video"}, "Fields": {"Overview,ParentId"}}
	var started, next, recent struct{ Items []item }
	if err := j.get(ctx, "/UserItems/Resume?"+q.Encode(), &started); err != nil {
		return nil, err
	}
	q.Del("MediaTypes")
	q.Set("EnableResumable", "false")
	if err := j.get(ctx, "/Shows/NextUp?"+q.Encode(), &next); err != nil {
		return nil, err
	}
	q = url.Values{"Recursive": {"true"}, "IncludeItemTypes": {"Episode"}, "SortBy": {"DatePlayed"}, "SortOrder": {"Descending"},
		"Limit": {"100"}, "EnableTotalRecordCount": {"false"}, "Fields": {"Overview,ParentId"}}
	if err := j.get(ctx, "/Users/"+user+"/Items?"+q.Encode(), &recent); err != nil {
		return nil, err
	}
	last := map[string]contract.MediaItem{} // the episode of each series watched last
	for _, it := range recent.Items {
		m := j.media(it)
		if _, ok := last[m.SeriesID]; !ok && m.SeriesID != "" && m.LastPlayed != nil {
			last[m.SeriesID] = m
		}
	}
	// What comes first for a series is what shows: an unfinished last one, then the next
	// after a finished one, then whatever was left part way.
	var all []contract.MediaItem
	for _, m := range last {
		if !m.Played {
			all = append(all, m)
		}
	}
	for _, it := range next.Items {
		m := j.media(it)
		if l, ok := last[m.SeriesID]; ok {
			m.LastPlayed = l.LastPlayed // as recent as the one that led to it
		}
		all = append(all, m)
	}
	for _, it := range started.Items {
		all = append(all, j.media(it))
	}
	out, series := []contract.MediaItem{}, map[string]bool{}
	for _, m := range all {
		if m.SeriesID != "" {
			if series[m.SeriesID] {
				continue
			}
			series[m.SeriesID] = true
		}
		out = append(out, m)
	}
	slices.SortStableFunc(out, func(a, b contract.MediaItem) int { return when(b).Compare(when(a)) })
	return out[:min(limit, len(out))], nil
}

// when is when an item was last played, the zero time when nobody knows.
func when(m contract.MediaItem) time.Time {
	if m.LastPlayed == nil {
		return time.Time{}
	}
	return *m.LastPlayed
}

// list reads movies or series, or what one item holds: a series' seasons, a season's episodes.
// total is how many match in all, when the page holds fewer.
func (j *Jellyfin) list(ctx context.Context, p contract.MediaListParams) (items []contract.MediaItem, total int, err error) {
	user, err := j.userID(ctx)
	if err != nil {
		return nil, 0, err
	}
	var path string
	q := url.Values{"Fields": {"Overview,ParentId"}, "Limit": {strconv.Itoa(cmp.Or(p.Limit, 200))}}
	if p.Type == contract.MediaLibrary {
		var res struct{ Items []item }
		if err := j.get(ctx, "/Users/"+user+"/Views", &res); err != nil {
			return nil, 0, err
		}
		out := make([]contract.MediaItem, len(res.Items))
		for i, it := range res.Items {
			out[i] = j.media(it)
		}
		return out, len(out), nil
	}
	if p.Parent != "" {
		if err := checkID("parent", p.Parent); err != nil {
			return nil, 0, err
		}
		path = "/Users/" + user + "/Items"
		q.Set("ParentId", p.Parent)
		if p.Limit == 0 {
			q.Set("Limit", "2000") // an album or folder shows whole: 669 photos in one trip
		}
		q.Set("SortBy", "ParentIndexNumber,IndexNumber,SortName")
	} else {
		types := map[contract.MediaType]string{contract.MediaMovie: "Movie", contract.MediaSeries: "Series", contract.MediaEpisode: "Episode", contract.MediaMusic: "MusicAlbum"}
		kind, ok := types[cmp.Or(p.Type, contract.MediaMovie)]
		if !ok {
			return nil, 0, fmt.Errorf("jellyfin: cannot list %q", p.Type)
		}
		path = "/Users/" + user + "/Items"
		q.Set("IncludeItemTypes", kind)
		q.Set("Recursive", "true")
		q.Set("SortBy", "SortName")
		if p.From != "" {
			q.Set("NameStartsWithOrGreater", p.From)
		}
		if p.Before != "" {
			q.Set("NameLessThan", p.Before)
		}
		if p.Search != "" {
			q.Set("SearchTerm", p.Search)
		}
		if p.Start > 0 {
			q.Set("StartIndex", strconv.Itoa(p.Start))
		}
		if len(p.IDs) > 0 {
			for _, id := range p.IDs {
				if err := checkID("ids", id); err != nil {
					return nil, 0, err
				}
			}
			q.Set("Ids", strings.Join(p.IDs, ","))
		}
	}
	var res struct {
		Items            []item
		TotalRecordCount int
	}
	if err := j.get(ctx, path+"?"+q.Encode(), &res); err != nil {
		return nil, 0, err
	}
	out := make([]contract.MediaItem, len(res.Items))
	for i, it := range res.Items {
		out[i] = j.media(it)
	}
	return out, max(res.TotalRecordCount, len(out)), nil
}

// StreamPrefix is where Boldly serves Jellyfin streams; see Stream.
const StreamPrefix = "/stream/jellyfin/"

func (j *Jellyfin) item(ctx context.Context, id string) (*contract.MediaItem, error) {
	if err := checkID("item", id); err != nil {
		return nil, err
	}
	user, err := j.userID(ctx)
	if err != nil {
		return nil, err
	}
	var it item
	if err := j.get(ctx, "/Users/"+user+"/Items/"+id+"?Fields="+fields, &it); err != nil {
		return nil, err
	}
	m := j.media(it)
	for _, s := range it.MediaStreams {
		t := contract.Track{Index: s.Index, Title: cmp.Or(s.DisplayTitle, s.Language, "Track "+strconv.Itoa(s.Index)), Default: s.IsDefault}
		switch s.Type {
		case "Video":
			if m.Aspect == 0 {
				m.Aspect = aspect(s)
			}
		case "Audio":
			m.Audio = append(m.Audio, t)
		case "Subtitle":
			m.Subtitles = append(m.Subtitles, t)
		}
	}
	if it.Type == "Movie" || it.Type == "Episode" || it.Type == "Video" {
		m.Stream = StreamPrefix + it.Id + "/master.m3u8"
		if browserPlays(it.Container, it.MediaStreams) {
			m.Direct = StreamPrefix + it.Id + "/" + directFile
		}
	}
	return &m, nil
}

func (j *Jellyfin) update(ctx context.Context, p contract.MediaUpdateParams) error {
	if err := checkID("item", p.ID); err != nil {
		return err
	}
	user, err := j.userID(ctx)
	if err != nil {
		return err
	}
	set := func(path string, on bool) error {
		method := http.MethodPost
		if !on {
			method = http.MethodDelete
		}
		return j.send(ctx, method, "/Users/"+user+path+p.ID)
	}
	if p.Played != nil {
		if err := set("/PlayedItems/", *p.Played); err != nil {
			return err
		}
	}
	if p.Favourite != nil {
		return set("/FavoriteItems/", *p.Favourite)
	}
	return nil
}

func (j *Jellyfin) play(ctx context.Context, p contract.MediaPlayParams) error {
	if err := checkID("item", p.ID); err != nil {
		return err
	}
	if err := checkID("device", p.Device); err != nil {
		return err
	}
	q := url.Values{"ItemIds": {p.ID}, "PlayCommand": {"PlayNow"}}
	start := p.Start
	if start == nil { // where this person left off, said outright: a TV's app may not look
		m, err := j.item(ctx, p.ID)
		if err != nil {
			return err
		}
		if m.Resume > 0 {
			start = &m.Resume
		}
	}
	if start != nil {
		q.Set("StartPositionTicks", strconv.FormatInt(int64(max(*start, 0))*ticksPerSecond, 10))
	}
	return j.send(ctx, http.MethodPost, "/Sessions/"+p.Device+"/Playing?"+q.Encode())
}

// ticksPerSecond: Jellyfin counts time in 100 ns ticks.
const ticksPerSecond = 10_000_000

// reports are where each playback event goes: /Sessions/Playing and the rest.
var reports = map[contract.PlayEvent]string{
	contract.PlayStart: "/Sessions/Playing", contract.PlayProgress: "/Sessions/Playing/Progress", contract.PlayStop: "/Sessions/Playing/Stopped",
}

// progress reports a player's place to Jellyfin as the person watching, who then finds it
// on every screen; Jellyfin marks the item watched when it stops near the end. Boldly acting
// with its server key is no Jellyfin person, and Jellyfin keeps nothing for it, so the place
// is then also written to the user Boldly acts as, the way Jellyfin would keep it: with when
// it was, or Jellyfin wouldn't know which of two episodes they watched last.
func (j *Jellyfin) progress(ctx context.Context, p contract.MediaProgressParams) error {
	if err := checkID("item", p.ID); err != nil {
		return err
	}
	if p.Session != "" {
		if err := checkID("play session", p.Session); err != nil {
			return err
		}
	}
	path, ok := reports[p.Event]
	if !ok {
		return fmt.Errorf("jellyfin: no such playback event %q", p.Event)
	}
	ticks := int64(max(p.At, 0)) * ticksPerSecond
	body := map[string]any{"ItemId": p.ID, "MediaSourceId": p.ID, "PositionTicks": ticks, "IsPaused": p.Paused,
		"CanSeek": true, "PlayMethod": "Transcode"}
	if p.Session != "" {
		body["PlaySessionId"] = p.Session
	}
	if p.Event == contract.PlayProgress {
		body["EventName"] = map[bool]string{true: "pause", false: "timeupdate"}[p.Paused]
	}
	if err := j.sendJSON(ctx, http.MethodPost, path, body); err != nil {
		return err
	}
	if caller.Token(ctx, "jellyfin") != "" {
		return nil
	}
	user, err := j.userID(ctx)
	if err != nil {
		return err
	}
	data := map[string]any{"LastPlayedDate": time.Now().UTC().Format("2006-01-02T15:04:05.0000000Z")}
	if p.Event != contract.PlayStart { // a start says when, not where: their place is kept
		data["PlaybackPositionTicks"] = ticks
	}
	if p.Event == contract.PlayStop {
		m, err := j.item(ctx, p.ID)
		if err != nil {
			return err
		}
		runtime := int64(m.Minutes) * 60 * ticksPerSecond
		switch {
		case runtime > 0 && ticks*10 >= runtime*9: // Jellyfin's 90%: watched, from the start next time
			data["Played"], data["PlaybackPositionTicks"] = true, 0
		case runtime > 0 && ticks*20 < runtime: // under 5%: never really started
			data["PlaybackPositionTicks"] = 0
		}
	}
	return j.sendJSON(ctx, http.MethodPost, "/UserItems/"+p.ID+"/UserData?"+url.Values{"userId": {user}}.Encode(), data)
}

func (j *Jellyfin) scan(ctx context.Context) error {
	err := j.send(ctx, http.MethodPost, "/Library/Refresh")
	return err
}

// devices lists sessions that take remote control (online), then devices seen before whose
// Jellyfin app is closed (offline: they cannot be reached until it is opened). Boldly's own
// device and web browsers are left out: they cannot be sent anything.
func (j *Jellyfin) devices(ctx context.Context) ([]contract.Device, error) {
	var sessions []struct {
		Id, DeviceName, Client, UserName            string
		SupportsRemoteControl, SupportsMediaControl bool
		NowPlayingItem                              *struct{ Name, SeriesName string }
	}
	if err := j.get(ctx, "/Sessions?activeWithinSeconds=960", &sessions); err != nil {
		return nil, err
	}
	out := []contract.Device{}
	seen := map[string]bool{}
	for _, s := range sessions {
		if !s.SupportsRemoteControl || ownDevice(s.DeviceName, s.Client) {
			continue
		}
		d := contract.Device{ID: s.Id, Provider: "jellyfin", Name: s.DeviceName, Client: s.Client, User: s.UserName, Online: true}
		if n := s.NowPlayingItem; n != nil {
			d.Playing = strings.TrimPrefix(n.SeriesName+" · "+n.Name, " · ")
		}
		seen[s.DeviceName] = true
		out = append(out, d)
	}
	var all struct {
		Items []struct{ Name, AppName, LastUserName string }
	}
	if err := j.get(ctx, "/Devices", &all); err == nil {
		for _, d := range all.Items {
			if seen[d.Name] || ownDevice(d.Name, d.AppName) {
				continue
			}
			seen[d.Name] = true
			out = append(out, contract.Device{Provider: "jellyfin", Name: d.Name, Client: d.AppName, User: d.LastUserName})
		}
	}
	return out, nil
}

func ownDevice(name, client string) bool {
	return strings.Contains(strings.ToLower(name), "boldly") || strings.HasPrefix(strings.ToLower(client), "jellyfin web")
}
