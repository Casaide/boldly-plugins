// Package contract is the shared vocabulary of the Go plugins here: the kinds of thing
// they know about (media, notes, tasks, alerts, checks...), the verbs on them, and the Go
// types of each verb's params and result, from which kit writes each plugin's manifest.
//
// The model is entity / verb / provider: entities are the things the plugins know
// about, verbs are what can be done to them, and providers (Netdata, Jellyfin,
// SilverBullet) implement some entity verbs each.
package contract

import "time"

// EntityKind is the set of things these plugins know about.
type EntityKind string

const (
	// A checkbox item on a list.
	EntityTask EntityKind = "task"
	// A Markdown page.
	EntityNote EntityKind = "note"
	// A film, series, episode or album in the media library.
	EntityMedia EntityKind = "media"
	// Someone playing media right now.
	EntitySession EntityKind = "session"
	// A server measurement, as a current value or a series.
	EntityMetric EntityKind = "metric"
	// A raised monitoring alert.
	EntityAlert EntityKind = "alert"
	// A process (or group of processes) using the server.
	EntityProcess EntityKind = "process"
	// A mounted filesystem on the server.
	EntityVolume EntityKind = "volume"
	// Something that can play media: a TV, a phone, a browser.
	EntityDevice EntityKind = "device"
	// A physical drive, checked by its SMART counters.
	EntityDisk EntityKind = "disk"
	// A RAID array, checked for missing members.
	EntityArray EntityKind = "array"
	// A network interface, checked for errors.
	EntityLink EntityKind = "link"
	// A service, checked by asking it.
	EntityService EntityKind = "service"
	// A page that holds a list, made new.
	EntityPage EntityKind = "page"
	// One line of a list page: a task or a plain bullet.
	EntityItem EntityKind = "item"
)

// Item is one line of a list page, in page order: a task with its tick, or a plain bullet.
type Item struct {
	// Provider-unique id. SilverBullet uses "<page>:<line>".
	ID string `json:"id"`
	// Page the item is on.
	Page string `json:"page"`
	// Text, without the bullet or tick.
	Text string `json:"text"`
	// A task, with a tick; otherwise a plain bullet.
	Task bool `json:"task"`
	// Whether the task is ticked.
	Done bool `json:"done"`
	// The line as read. A change names it, and is refused when the line is no longer so.
	Was string `json:"was"`
	// First item of the list.
	First bool `json:"first,omitempty"`
	// Last item of the list.
	Last bool `json:"last,omitempty"`
}

// Version is what a page held before one write, kept so it can be put back.
type Version struct {
	// Version id, unique within the page.
	ID string `json:"id"`
	// Page name without .md.
	Page string `json:"page"`
	// When it was replaced.
	At time.Time `json:"at"`
	// Its length in bytes.
	Size int `json:"size"`
	// Its first lines, to recognise it by.
	Preview string `json:"preview"`
	// Fingerprint of what the write replaced it with, for an undo that must not
	// overwrite a later change.
	After string `json:"after,omitempty"`
}

// Task is a checkbox item on a list.
type Task struct {
	// Provider-unique id. SilverBullet uses "<page>:<line>".
	ID string `json:"id"`
	// Provider that returned the task.
	Provider string `json:"provider"`
	// Task text, with tags and due date still in it.
	Title string `json:"title"`
	// Whether the task is ticked.
	Done bool `json:"done"`
	// List the task is on. SilverBullet lists are pages.
	List string `json:"list"`
	// Tags without '#': the task's own and its list's.
	Tags []string `json:"tags,omitempty"`
	// Due date as YYYY-MM-DD.
	Due string `json:"due,omitempty"`
	// Attributes by name: what the task is about, such as media: <id>.
	Attrs map[string]string `json:"attrs,omitempty"`
	// SilverBullet-specific detail.
	SilverBullet *TaskSilverBullet `json:"silverbullet,omitzero"`
}

// TaskSilverBullet is the SilverBullet extension of a task.
type TaskSilverBullet struct {
	// 1-based line of the task on its page.
	Line int `json:"line"`
}

// Note is a Markdown page.
type Note struct {
	// Page name without .md, e.g. "Tech/Workshop".
	ID string `json:"id"`
	// Provider that returned the note.
	Provider string `json:"provider"`
	// Display title: the last path segment of the page name.
	Title string `json:"title"`
	// Page tags without '#', from frontmatter.
	Tags []string `json:"tags,omitempty"`
	// Render hint from the frontmatter "panel:" key, e.g. "checklist"; without one, "list" for a
	// page that is a list and "page" for one of prose.
	Hint string `json:"hint,omitempty"`
	// Last modification time, when the provider knows it.
	Modified *time.Time `json:"modified,omitzero"`
	// Markdown body without frontmatter. Only note.get fills it.
	Body string `json:"body,omitempty"`
}

// MediaType is the kind of a media item.
type MediaType string

const (
	// A film.
	MediaMovie MediaType = "movie"
	// A whole series.
	MediaSeries MediaType = "series"
	// A season of a series.
	MediaSeason MediaType = "season"
	// One episode of a series.
	MediaEpisode MediaType = "episode"
	// Music: an album or a track.
	MediaMusic MediaType = "music"
	// A library: films, TV, home videos, photos, music.
	MediaLibrary MediaType = "library"
	// A folder or album in a library.
	MediaFolder MediaType = "folder"
	// A video that is not a film or an episode: a home video.
	MediaVideo MediaType = "video"
	// A photo.
	MediaPhoto MediaType = "photo"
	// Anything else the library holds.
	MediaOther MediaType = "other"
)

// MediaItem is something in the media library.
type MediaItem struct {
	// Provider item id.
	ID string `json:"id"`
	// Provider that returned the item.
	Provider string `json:"provider"`
	// Item name.
	Title string `json:"title"`
	// Series name, for episodes.
	Series string `json:"series,omitempty"`
	// What kind of item this is.
	Type MediaType `json:"type"`
	// Production year.
	Year int `json:"year,omitempty"`
	// Poster image URL.
	Image string `json:"image,omitempty"`
	// A wide picture, 16:9: an episode's still, a film's backdrop. Empty when there is none.
	Wide string `json:"wide,omitempty"`
	// The series an episode belongs to.
	SeriesID string `json:"seriesId,omitempty"`
	// The picture itself, large, for a photo.
	Picture string `json:"picture,omitempty"`
	// What a library holds, as the provider names it: "movies", "tvshows", "homevideos".
	Collection string `json:"collection,omitempty"`
	// The folder, album or library it is in.
	Parent string `json:"parent,omitempty"`
	// When the item was added to the library.
	Added *time.Time `json:"added,omitzero"`
	// Plot summary. Only media.get fills it.
	Overview string `json:"overview,omitempty"`
	// Running time in minutes.
	Minutes int `json:"minutes,omitempty"`
	// Season number, for episodes.
	Season int `json:"season,omitempty"`
	// Episode number in its season, for episodes.
	Episode int `json:"episode,omitempty"`
	// Whether the user has watched it.
	Played bool `json:"played,omitempty"`
	// Seconds in where the user left off; 0 when they haven't started or finished it.
	Resume int `json:"resume,omitempty"`
	// When the user last played it, on any screen.
	LastPlayed *time.Time `json:"lastPlayed,omitzero"`
	// When a photo was taken.
	Taken *time.Time `json:"taken,omitzero"`
	// The camera that took a photo: make and model.
	Camera string `json:"camera,omitempty"`
	// Where a photo was taken, as latitude and longitude: "51.501, -0.142".
	Place string `json:"place,omitempty"`
	// The album a photo is in.
	Album string `json:"album,omitempty"`
	// Whether the user marked it as a favourite.
	Favourite bool `json:"favourite,omitempty"`
	// Audio tracks to choose from when playing here. Only media.get fills it.
	Audio []Track `json:"audio,omitempty"`
	// Subtitle tracks to choose from when playing here. Only media.get fills it.
	Subtitles []Track `json:"subtitles,omitempty"`
	// The picture's shape as shown, width over height (1.778 for 16:9), counting a file's
	// non-square pixels, so a player can show it in shape. Only media.get fills it.
	Aspect float64 `json:"aspect,omitempty"`
	// Path of an HLS stream of it on this Boldly server, for playing here. Only media.get fills it.
	Stream string `json:"stream,omitempty"`
	// Path of the file itself on this Boldly server, when an ordinary browser plays it as it
	// is (MP4 or WebM holding H.264, VP9 or AV1 with AAC, MP3 or Opus): it starts at once and
	// seeks anywhere, with no work for the server. Only media.get fills it.
	Direct string `json:"direct,omitempty"`
}

// Track is an audio or subtitle track of a media item.
type Track struct {
	// Stream index to pass back when choosing it.
	Index int `json:"index"`
	// Display name, e.g. "English - AAC - Stereo".
	Title string `json:"title"`
	// Whether the file marks it as the default.
	Default bool `json:"default,omitempty"`
}

// SessionState is whether a session is playing or paused.
type SessionState string

const (
	// Media is playing.
	SessionPlaying SessionState = "playing"
	// Playback is paused.
	SessionPaused SessionState = "paused"
)

// Session is someone playing media right now.
type Session struct {
	// Provider session id; session.pause, unpause and stop take it.
	ID string `json:"id"`
	// Provider that returned the session.
	Provider string `json:"provider"`
	// What is playing; for an episode the episode name.
	Title string `json:"title"`
	// Series name, for episodes.
	Series string `json:"series,omitempty"`
	// Who is watching.
	User string `json:"user"`
	// Device name, e.g. "Living Room TV".
	Device string `json:"device"`
	// Playing or paused.
	State SessionState `json:"state"`
	// Position as a fraction of the runtime, 0..1.
	Progress *float64 `json:"progress,omitzero"`
	// Set when the server is transcoding this session.
	Transcode *Transcode `json:"transcode,omitzero"`
}

// Transcode describes the work a server does to stream a session.
type Transcode struct {
	// Output video codec, e.g. "h264".
	VideoCodec string `json:"videoCodec,omitempty"`
	// Output audio codec, e.g. "aac".
	AudioCodec string `json:"audioCodec,omitempty"`
	// Output bitrate in bits per second.
	Bitrate int64 `json:"bitrate,omitempty"`
	// Hardware acceleration in use, e.g. "vaapi"; empty for software.
	Hardware string `json:"hardware,omitempty"`
	// Why the server transcodes, e.g. "VideoCodecNotSupported".
	Reasons []string `json:"reasons,omitempty"`
}

// MetricName is the closed set of server metrics.
type MetricName string

const (
	// CPU use. Value: % busy. Series: % per CPU state.
	MetricCPU MetricName = "cpu"
	// Load average. Value: 1-minute load. Series: load1, load5, load15.
	MetricLoad MetricName = "load"
	// Memory. Value: % used. Series: MiB per memory state.
	MetricRAM MetricName = "ram"
)

// Metric is the current value of a server metric.
type Metric struct {
	// Which metric.
	Name MetricName `json:"name"`
	// Provider that measured it.
	Provider string `json:"provider"`
	// Unit of Value, e.g. "%" or "load".
	Unit string `json:"unit"`
	// The current value.
	Value float64 `json:"value"`
	// When it was measured.
	At time.Time `json:"at"`
}

// Series is a server metric over time, column-wise, oldest first.
type Series struct {
	// Which metric.
	Name MetricName `json:"name"`
	// Provider that measured it.
	Provider string `json:"provider"`
	// Unit of every value.
	Unit string `json:"unit"`
	// Sample times as Unix seconds, oldest first.
	Times []int64 `json:"times"`
	// One column of values per dimension, aligned with Times.
	Dimensions []Dimension `json:"dimensions"`
	// The dimensions are parts of a whole (CPU by kind), so their sum is worth a line.
	Stacked bool `json:"stacked,omitempty"`
}

// Dimension is one column of a series.
type Dimension struct {
	// Dimension name, e.g. "user" or "load1".
	Name string `json:"name"`
	// Values aligned with Series.times.
	Values []float64 `json:"values"`
}

// AlertStatus is the severity of a raised alert.
type AlertStatus string

const (
	// Worth a look.
	AlertWarning AlertStatus = "warning"
	// Needs action now.
	AlertCritical AlertStatus = "critical"
)

// Alert is a raised monitoring alert.
type Alert struct {
	// Provider-unique alert id.
	ID string `json:"id"`
	// Provider that raised it.
	Provider string `json:"provider"`
	// Alert name, e.g. "disk_space_usage".
	Name string `json:"name"`
	// What it is about, e.g. the Netdata chart "disk_space._mnt_media".
	Subject string `json:"subject"`
	// Severity.
	Status AlertStatus `json:"status"`
	// The value that raised it.
	Value float64 `json:"value"`
	// Unit of Value.
	Unit string `json:"unit,omitempty"`
	// Human explanation of the alert.
	Info string `json:"info,omitempty"`
	// When the alert reached its status.
	Since time.Time `json:"since"`
	// Someone has seen it; it stays until it clears.
	Acked bool `json:"acked,omitempty"`
	// Hidden until this time, then shown again if still raised.
	SilencedUntil *time.Time `json:"silencedUntil,omitzero"`
}

// Process is a process, or a group of them, using the server.
type Process struct {
	// Process or group name, e.g. "ffmpeg".
	ID string `json:"id"`
	// Provider that measured it.
	Provider string `json:"provider"`
	// CPU use in % of one core; can exceed 100.
	CPU float64 `json:"cpu"`
}

// Volume is a mounted filesystem on the server.
type Volume struct {
	// Mount point, e.g. "/mnt/ro/films".
	ID string `json:"id"`
	// Provider that measured it.
	Provider string `json:"provider"`
	// Display name, e.g. "Films".
	Label string `json:"label"`
	// Block device, e.g. "md125p1".
	Device string `json:"device"`
	// Filesystem type, e.g. "ext4".
	FSType string `json:"fsType,omitempty"`
	// Size in bytes.
	Size int64 `json:"size"`
	// Bytes used.
	Used int64 `json:"used"`
	// Bytes free for ordinary users.
	Avail int64 `json:"avail"`
	// Used as a percentage of used + available, as df reports it.
	Percent float64 `json:"percent"`
	// Set when the device is a RAID array.
	Array bool `json:"array,omitempty"`
}

// Device is something that can play media.
type Device struct {
	// Provider session id to send playback to; empty when the device is offline.
	ID string `json:"id"`
	// Provider that knows it.
	Provider string `json:"provider"`
	// Device name, e.g. "Living Room TV".
	Name string `json:"name"`
	// App on it, e.g. "Jellyfin Android TV".
	Client string `json:"client,omitempty"`
	// Last user on it.
	User string `json:"user,omitempty"`
	// Whether it can be told to play right now.
	Online bool `json:"online"`
	// What it is playing, if anything.
	Playing string `json:"playing,omitempty"`
}

// CheckStatus is how a checked thing is doing.
type CheckStatus string

const (
	// Nothing above normal.
	CheckOK CheckStatus = "ok"
	// Worth a look.
	CheckWarning CheckStatus = "warning"
	// Failing or not answering.
	CheckCritical CheckStatus = "critical"
)

// Check is the health of one thing Boldly watches: a drive, a RAID array, a network link or a service.
type Check struct {
	// Provider-unique id, e.g. the drive's model and serial.
	ID string `json:"id"`
	// Provider that checked it.
	Provider string `json:"provider"`
	// Short display name, e.g. "ST2000DM008 AB12".
	Name string `json:"name"`
	// How it is doing.
	Status CheckStatus `json:"status"`
	// The reading that matters most, leading with what any warning is about, e.g. "8 pending".
	Summary string `json:"summary"`
	// What the status means and what to do, in a sentence or two.
	Info string `json:"info,omitempty"`
	// Every reading, worst first.
	Readings []Reading `json:"readings,omitempty"`
}

// Reading is one measured value of a check.
type Reading struct {
	// What was measured, e.g. "Pending sectors".
	Label string `json:"label"`
	// The value with its unit, e.g. "8" or "41 °C".
	Value string `json:"value"`
	// What normal looks like, e.g. "normal 0".
	Normal string `json:"normal,omitempty"`
	// Set when the value is outside normal.
	Bad bool `json:"bad,omitempty"`
}
