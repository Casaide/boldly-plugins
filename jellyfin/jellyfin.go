// Package jellyfin provides the MediaItem and Session entities from a Jellyfin
// server, and controls playback.
package jellyfin

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/casaide/boldly/caller"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly/fetch"
)

// Config locates the server. UserID picks whose "recently added" to show; empty means the first user.
type Config struct {
	URL    string `json:"url"`
	APIKey string `json:"apiKey"`
	UserID string `json:"userId"`
}

// Jellyfin is the adapter.
type Jellyfin struct{ cfg Config }

// New returns a Jellyfin adapter.
func New(cfg Config) *Jellyfin { return &Jellyfin{cfg} }

func (j *Jellyfin) Name() string        { return "jellyfin" }
func (j *Jellyfin) Configured() bool    { return j.cfg.URL != "" }
func (j *Jellyfin) Poll() time.Duration { return 5 * time.Second }
func (j *Jellyfin) Provides() []contract.CapabilityID {
	return []contract.CapabilityID{contract.MediaLatest, contract.MediaResume, contract.SessionList, contract.SessionPause, contract.SessionUnpause, contract.SessionStop,
		contract.MediaList, contract.MediaGet, contract.MediaUpdate, contract.MediaPlay, contract.MediaProgress, contract.MediaScan, contract.DeviceList}
}

// as authorizes as the person asking when they linked their own account, else as Boldly with
// its server key. A Boldly with no server key (the phone's) works only as people's own
// accounts: someone who hasn't linked one is told to.
func (j *Jellyfin) as(ctx context.Context) (http.Header, error) {
	if t := caller.Token(ctx, "jellyfin"); t != "" {
		return j.auth(t), nil
	}
	if j.cfg.APIKey == "" {
		return nil, fmt.Errorf("jellyfin: %w", caller.ErrNotLinked)
	}
	return j.auth(j.cfg.APIKey), nil
}

// send is a call that changes something, authorized as as says.
func (j *Jellyfin) send(ctx context.Context, method, path string) error {
	return j.sendJSON(ctx, method, path, nil)
}

// sendJSON is send with a JSON body; nil sends none.
func (j *Jellyfin) sendJSON(ctx context.Context, method, path string, body any) error {
	h, err := j.as(ctx)
	if err != nil {
		return err
	}
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	_, err = fetch.Do(ctx, method, j.cfg.URL+path, h, r)
	return relink(ctx, err)
}

func (j *Jellyfin) auth(token string) http.Header {
	// Jellyfin 10.11 turns off the legacy X-Emby-Token header by default.
	v := `MediaBrowser Client="Boldly", Device="boldly", DeviceId="boldly", Version="0.1"`
	if token != "" {
		v += `, Token="` + token + `"`
	}
	return http.Header{"Authorization": {v}, "Accept": {"application/json"}, "Content-Type": {"application/json"}}
}

// relink turns a refused person's token into caller.ErrRelink.
func relink(ctx context.Context, err error) error {
	var se *fetch.StatusError
	if caller.Token(ctx, "jellyfin") != "" && errors.As(err, &se) && se.Code == http.StatusUnauthorized {
		return fmt.Errorf("jellyfin: %w", caller.ErrRelink)
	}
	return err
}

func (j *Jellyfin) get(ctx context.Context, path string, v any) error {
	h, err := j.as(ctx)
	if err != nil {
		return err
	}
	return relink(ctx, fetch.JSON(ctx, j.cfg.URL+path, h, v))
}

// Link trades a person's Jellyfin login for their user id and an access token, once.
// Only the token is kept, by the caller; the password goes no further than this request.
func (j *Jellyfin) Link(ctx context.Context, username, password string) (caller.Link, error) {
	body, err := json.Marshal(map[string]string{"Username": username, "Pw": password})
	if err != nil {
		return caller.Link{}, err
	}
	out, err := fetch.Do(ctx, http.MethodPost, j.cfg.URL+"/Users/AuthenticateByName", j.auth(""), bytes.NewReader(body))
	clear(body)
	var se *fetch.StatusError
	if errors.As(err, &se) && (se.Code == http.StatusUnauthorized || se.Code == http.StatusBadRequest) {
		return caller.Link{}, caller.ErrLogin
	}
	if err != nil {
		return caller.Link{}, err
	}
	var res struct {
		User        struct{ Id, Name string }
		AccessToken string
	}
	if err := json.Unmarshal(out, &res); err != nil || res.AccessToken == "" || checkID("user", res.User.Id) != nil {
		return caller.Link{}, fmt.Errorf("jellyfin: unexpected answer to the login")
	}
	return caller.Link{ID: res.User.Id, Name: res.User.Name, Token: res.AccessToken}, nil
}

func (j *Jellyfin) Status(ctx context.Context) contract.ProviderStatus {
	if !j.Configured() {
		return provider.Unconfigured(j, "add it in Settings › Sources, or set jellyfin.url")
	}
	// The public info needs no key, so a Boldly that only has people's own accounts checks too.
	var info struct{ ServerName, Version string }
	err := fetch.JSON(ctx, j.cfg.URL+"/System/Info/Public", j.auth(""), &info)
	return provider.Status(j, err, info.ServerName+" "+info.Version)
}

// commands maps playback actions to Jellyfin's /Sessions/{id}/Playing/{command}.
var commands = map[contract.CapabilityID]string{
	contract.SessionPause: "Pause", contract.SessionUnpause: "Unpause", contract.SessionStop: "Stop",
}

func (j *Jellyfin) Do(ctx context.Context, id contract.CapabilityID, params contract.Params) (contract.Value, error) {
	switch id {
	case contract.MediaLatest:
		m, err := j.latest(ctx, params.(contract.LimitParams).Limit)
		return contract.Value{Kind: contract.ValueMedia, Media: m}, err
	case contract.MediaResume:
		m, err := j.resume(ctx, params.(contract.LimitParams).Limit)
		return contract.Value{Kind: contract.ValueMedia, Media: m}, err
	case contract.SessionList:
		s, err := j.sessions(ctx, params.(contract.SessionListParams).Transcoding)
		return contract.Value{Kind: contract.ValueSessions, Sessions: s}, err
	case contract.SessionPause, contract.SessionUnpause, contract.SessionStop:
		path := fmt.Sprintf("/Sessions/%s/Playing/%s", url.PathEscape(params.(contract.IDParams).ID), commands[id])
		return contract.Value{Kind: contract.ValueNone}, j.send(ctx, http.MethodPost, path)
	case contract.MediaList:
		m, total, err := j.list(ctx, params.(contract.MediaListParams))
		return contract.Value{Kind: contract.ValueMedia, Media: m, Total: total}, err
	case contract.MediaGet:
		m, err := j.item(ctx, params.(contract.IDParams).ID)
		return contract.Value{Kind: contract.ValueMediaItem, MediaItem: m}, err
	case contract.MediaUpdate:
		return contract.Value{Kind: contract.ValueNone}, j.update(ctx, params.(contract.MediaUpdateParams))
	case contract.MediaPlay:
		return contract.Value{Kind: contract.ValueNone}, j.play(ctx, params.(contract.MediaPlayParams))
	case contract.MediaProgress:
		return contract.Value{Kind: contract.ValueNone}, j.progress(ctx, params.(contract.MediaProgressParams))
	case contract.MediaScan:
		return contract.Value{Kind: contract.ValueNone}, j.scan(ctx)
	case contract.DeviceList:
		d, err := j.devices(ctx)
		return contract.Value{Kind: contract.ValueDevices, Devices: d}, err
	}
	return contract.Value{}, provider.ErrUnknown
}

type session struct {
	ID             string `json:"Id"`
	UserName       string
	Client         string
	DeviceName     string
	NowPlayingItem *struct {
		Name         string
		SeriesName   string
		Type         string
		RunTimeTicks int64
	}
	PlayState struct {
		IsPaused      bool
		PositionTicks int64
		PlayMethod    string
	}
	TranscodingInfo *struct {
		IsVideoDirect            bool
		IsAudioDirect            bool
		VideoCodec               string
		AudioCodec               string
		Container                string
		Bitrate                  int64
		Width, Height            int
		HardwareAccelerationType string
		TranscodeReasons         []string
	}
}

// sessions lists sessions that are playing something; with transcodingOnly, only those being transcoded.
func (j *Jellyfin) sessions(ctx context.Context, transcodingOnly bool) ([]contract.Session, error) {
	var all []session
	if err := j.get(ctx, "/Sessions?activeWithinSeconds=960", &all); err != nil {
		return nil, err
	}
	out := []contract.Session{}
	for _, s := range all {
		if s.NowPlayingItem == nil {
			continue
		}
		t := s.TranscodingInfo
		transcoding := t != nil && !(t.IsVideoDirect && t.IsAudioDirect)
		if transcodingOnly && !transcoding {
			continue
		}
		out = append(out, contract.Session{
			ID: s.ID, Provider: "jellyfin", Title: s.NowPlayingItem.Name, Series: s.NowPlayingItem.SeriesName,
			User: s.UserName, Device: s.DeviceName, State: contract.SessionPlaying,
		})
		c := &out[len(out)-1]
		if s.PlayState.IsPaused {
			c.State = contract.SessionPaused
		}
		if s.NowPlayingItem.RunTimeTicks > 0 {
			p := float64(s.PlayState.PositionTicks) / float64(s.NowPlayingItem.RunTimeTicks)
			c.Progress = &p
		}
		if transcoding {
			c.Transcode = &contract.Transcode{
				VideoCodec: t.VideoCodec, AudioCodec: t.AudioCodec, Bitrate: t.Bitrate,
				Hardware: t.HardwareAccelerationType, Reasons: t.TranscodeReasons,
			}
		}
	}
	return out, nil
}

// userID is the Jellyfin user Boldly acts as: the asking person's own account when they have
// one, so watched, favourites and resume are theirs. Someone of the household without one is
// asked to link theirs, never made someone else. A Boldly with no household (its owner alone)
// acts as the configured user, else the first.
func (j *Jellyfin) userID(ctx context.Context) (string, error) {
	if id := caller.Account(ctx, "jellyfin"); id != "" {
		if err := checkID("user", id); err != nil {
			return "", err
		}
		return id, nil
	}
	if p, ok := caller.From(ctx); ok && p.ID != caller.DefaultID {
		return "", fmt.Errorf("jellyfin: %w", caller.ErrNotLinked)
	}
	if j.cfg.UserID != "" {
		return j.cfg.UserID, nil
	}
	var users []struct{ Id string }
	if err := j.get(ctx, "/Users", &users); err != nil {
		return "", err
	}
	if len(users) == 0 {
		return "", fmt.Errorf("jellyfin: no users")
	}
	return users[0].Id, nil
}

// mediaTypes maps Jellyfin item types to media types; anything else is "other".
var mediaTypes = map[string]contract.MediaType{
	"Movie": contract.MediaMovie, "Series": contract.MediaSeries, "Season": contract.MediaSeason, "Episode": contract.MediaEpisode,
	"CollectionFolder": contract.MediaLibrary, "UserView": contract.MediaLibrary,
	"Folder": contract.MediaFolder, "PhotoAlbum": contract.MediaFolder, "BoxSet": contract.MediaFolder,
	"Video": contract.MediaVideo, "Photo": contract.MediaPhoto,
	"MusicAlbum": contract.MediaMusic, "Audio": contract.MediaMusic,
}

func (j *Jellyfin) latest(ctx context.Context, limit int) ([]contract.MediaItem, error) {
	user, err := j.userID(ctx)
	if err != nil {
		return nil, err
	}
	q := url.Values{"userId": {user}, "limit": {strconv.Itoa(cmp.Or(limit, 16))}, "fields": {"DateCreated"}}
	var items []struct {
		Id, Name, Type, SeriesName, DateCreated string
		ProductionYear                          int
		ImageTags                               map[string]string
	}
	if err := j.get(ctx, "/Items/Latest?"+q.Encode(), &items); err != nil {
		return nil, err
	}
	out := make([]contract.MediaItem, len(items))
	for i, it := range items {
		m := contract.MediaItem{
			ID: it.Id, Provider: "jellyfin", Title: it.Name, Series: it.SeriesName,
			Type: cmp.Or(mediaTypes[it.Type], contract.MediaOther), Year: it.ProductionYear,
		}
		if added, err := time.Parse(time.RFC3339, it.DateCreated); err == nil {
			m.Added = &added
		}
		m.Image = poster(it.Id, it.ImageTags["Primary"])
		out[i] = m
	}
	return out, nil
}
