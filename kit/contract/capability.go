package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/casaide/boldly/plugin"
)

// Verb is what a capability does to its entity.
type Verb string

const (
	// List entities matching the params.
	VerbList Verb = "list"
	// Read one entity.
	VerbGet Verb = "get"
	// Make a new entity.
	VerbCreate Verb = "create"
	// Change an entity.
	VerbUpdate Verb = "update"
	// Tick a task.
	VerbComplete Verb = "complete"
	// The newest entities.
	VerbLatest Verb = "latest"
	// A metric over time.
	VerbSeries Verb = "series"
	// Pause playback.
	VerbPause Verb = "pause"
	// Resume playback.
	VerbUnpause Verb = "unpause"
	// Stop playback.
	VerbStop Verb = "stop"
	// Forget every mark: acks and silences.
	VerbClear Verb = "clear"
	// Start playback.
	VerbPlay Verb = "play"
	// Rescan.
	VerbScan Verb = "scan"
	// Say how far playback has got.
	VerbProgress Verb = "progress"
	// Add to a list.
	VerbAdd Verb = "add"
	// Take out of a list.
	VerbDelete Verb = "delete"
	// Move up or down a list.
	VerbMove Verb = "move"
	// Earlier versions.
	VerbVersions Verb = "versions"
	// Put back as an earlier version held it.
	VerbRestore Verb = "restore"
)

// CapabilityID names an entity verb as "<entity>.<verb>".
type CapabilityID string

const (
	// Tasks matching any of the filters; open only unless done is set.
	TaskList CapabilityID = "task.list"
	// Add a task to a list.
	TaskCreate CapabilityID = "task.create"
	// Change a task's text or tick.
	TaskUpdate CapabilityID = "task.update"
	// Tick a task.
	TaskComplete CapabilityID = "task.complete"
	// Notes, without bodies.
	NoteList CapabilityID = "note.list"
	// One note with its body.
	NoteGet CapabilityID = "note.get"
	// Write a new note, replacing any with the same id.
	NoteCreate CapabilityID = "note.create"
	// Append to or replace a note's body; appending creates it if missing.
	NoteUpdate CapabilityID = "note.update"
	// Start a new page for a list; never replaces one.
	PageCreate CapabilityID = "page.create"
	// The items of a list page, tasks and bullets, in page order.
	ItemList CapabilityID = "item.list"
	// Add an item at the end of a list page.
	ItemAdd CapabilityID = "item.add"
	// Change an item's text or tick.
	ItemUpdate CapabilityID = "item.update"
	// Take an item out of its list.
	ItemDelete CapabilityID = "item.delete"
	// Move an item one place up or down its list.
	ItemMove CapabilityID = "item.move"
	// A page's earlier versions, newest first: what it held before each write.
	PageVersions CapabilityID = "page.versions"
	// Put a page back as an earlier version held it.
	PageRestore CapabilityID = "page.restore"
	// Recently added media.
	MediaLatest CapabilityID = "media.latest"
	// What someone is part way through, then the next episode of series they are watching,
	// latest first: one of each series.
	MediaResume CapabilityID = "media.resume"
	// The library, by type.
	MediaList CapabilityID = "media.list"
	// One media item with its tracks and stream.
	MediaGet CapabilityID = "media.get"
	// Mark an item watched or unwatched, favourite or not.
	MediaUpdate CapabilityID = "media.update"
	// Play an item on a device.
	MediaPlay CapabilityID = "media.play"
	// Tell the source how far into an item someone is: started, still going, stopped.
	MediaProgress CapabilityID = "media.progress"
	// Rescan the media library for new files.
	MediaScan CapabilityID = "media.scan"
	// Devices that can play media, online first.
	DeviceList CapabilityID = "device.list"
	// Mounted filesystems with their space.
	VolumeList CapabilityID = "volume.list"
	// Sessions that are playing something.
	SessionList CapabilityID = "session.list"
	// Pause a session.
	SessionPause CapabilityID = "session.pause"
	// Resume a paused session.
	SessionUnpause CapabilityID = "session.unpause"
	// Stop a session.
	SessionStop CapabilityID = "session.stop"
	// A metric's current value.
	MetricGet CapabilityID = "metric.get"
	// A metric over a recent window.
	MetricSeries CapabilityID = "metric.series"
	// Raised alerts, critical first, with their acks and silences.
	AlertList CapabilityID = "alert.list"
	// Ack or silence an alert.
	AlertUpdate CapabilityID = "alert.update"
	// Clear every ack and silence: every raised alert shows again.
	AlertClear CapabilityID = "alert.clear"
	// Drives with their SMART counters, warnings first.
	DiskList CapabilityID = "disk.list"
	// RAID arrays, degraded first.
	ArrayList CapabilityID = "array.list"
	// Network interfaces, ones with errors first.
	LinkList CapabilityID = "link.list"
	// Services, each asked just now.
	ServiceList CapabilityID = "service.list"
	// The processes using the most CPU.
	ProcessList CapabilityID = "process.list"
)

// Entity is the entity part of the id.
func (id CapabilityID) Entity() EntityKind {
	e, _, _ := strings.Cut(string(id), ".")
	return EntityKind(e)
}

// Verb is the verb part of the id.
func (id CapabilityID) Verb() Verb {
	_, v, _ := strings.Cut(string(id), ".")
	return Verb(v)
}

// Params is the params of one capability: one of the *Params structs below.
// Go marks them with a method; JSON carries them as plain objects.
//
//gents:skip
type Params interface{ params() }

// TaskListParams filters task.list. A task matches when no filter is set, or
// when it matches any of lists, prefixes and tags.
type TaskListParams struct {
	// Exact list names, e.g. "House".
	Lists []string `json:"lists,omitempty"`
	// List name prefixes, e.g. "Tech/".
	Prefixes []string `json:"prefixes,omitempty"`
	// Tags without '#'.
	Tags []string `json:"tags,omitempty"`
	// Include ticked tasks.
	Done bool `json:"done,omitempty"`
}

// TaskCreateParams is a new task.
type TaskCreateParams struct {
	// Task text.
	Title string `json:"title"`
	// List to add it to; the provider's default list when empty. SilverBullet maps it to a page.
	List string `json:"list,omitempty"`
	// Due date as YYYY-MM-DD.
	Due string `json:"due,omitempty"`
	// Tags without '#'.
	Tags []string `json:"tags,omitempty"`
	// Attributes by name, kept on the task: what it is about, such as media: <id>.
	Attrs map[string]string `json:"attrs,omitempty"`
}

// TaskUpdateParams changes a task. Fields left out stay as they are.
type TaskUpdateParams struct {
	// Task id.
	ID string `json:"id"`
	// New text.
	Title *string `json:"title,omitzero"`
	// New tick state.
	Done *bool `json:"done,omitzero"`
}

// IDParams names one entity by id.
type IDParams struct {
	// Entity id.
	ID string `json:"id"`
}

// ErrUnavailable is a source that can't be reached now: the host or service is away, not
// broken. Boldly keeps working without it, and tries again by itself.
var ErrUnavailable = plugin.ErrUnavailable

// ErrChanged is a write refused because the page changed since it was read.
var ErrChanged = plugin.ErrChanged

// NoteListParams filters note.list. A note matches when no filter is set, or
// when it matches the prefix or any of the tags.
type NoteListParams struct {
	// Page name prefix, e.g. "Tech/".
	Prefix string `json:"prefix,omitempty"`
	// Most recently changed first.
	Recent bool `json:"recent,omitempty"`
	// Tags without '#'.
	Tags []string `json:"tags,omitempty"`
}

// PageCreateParams starts a new list page.
type PageCreateParams struct {
	// Title of the list, e.g. "Christmas".
	Title string `json:"title"`
	// Folder it goes in; the provider's lists folder when empty.
	Folder string `json:"folder,omitempty"`
}

// PageParams names one page.
type PageParams struct {
	// Page name without .md.
	Page string `json:"page"`
}

// ItemAddParams adds an item at the end of a list page.
type ItemAddParams struct {
	// Page name without .md.
	Page string `json:"page"`
	// Text of the item.
	Text string `json:"text"`
	// A plain bullet rather than a task.
	Bullet bool `json:"bullet,omitempty"`
}

// ItemUpdateParams changes an item. Fields left out stay as they are.
type ItemUpdateParams struct {
	// Item id.
	ID string `json:"id"`
	// The line as read; refused when it has changed since.
	Was string `json:"was"`
	// New text.
	Text *string `json:"text,omitzero"`
	// Tick or untick a task.
	Done *bool `json:"done,omitzero"`
}

// ItemRefParams names an item as it was read.
type ItemRefParams struct {
	// Item id.
	ID string `json:"id"`
	// The line as read; refused when it has changed since.
	Was string `json:"was"`
}

// PageRestoreParams puts a page back as an earlier version held it.
type PageRestoreParams struct {
	// Page name without .md.
	Page string `json:"page"`
	// Version id from page.versions.
	Version string `json:"version"`
	// When set, the page must still hold what has this fingerprint (a version's after),
	// or nothing is written: an undo never overwrites a later change.
	Expect string `json:"expect,omitempty"`
}

// ItemMoveParams moves an item one place.
type ItemMoveParams struct {
	// Item id.
	ID string `json:"id"`
	// The line as read; refused when it has changed since.
	Was string `json:"was"`
	// "up" or "down".
	Dir string `json:"dir"`
}

// NoteWriteParams writes a note.
type NoteWriteParams struct {
	// Page name without .md.
	ID string `json:"id"`
	// Text to add at the end of the page.
	Append string `json:"append,omitempty"`
	// Whole new body; replaces the page. Ignored when append is set.
	Body string `json:"body,omitempty"`
}

// LimitParams caps how many entities come back; 0 means the provider default.
type LimitParams struct {
	// Maximum number of entities.
	Limit int `json:"limit,omitempty"`
}

// SessionListParams filters session.list.
type SessionListParams struct {
	// Only sessions being transcoded.
	Transcoding bool `json:"transcoding,omitempty"`
}

// MetricParams picks a metric.
type MetricParams struct {
	// Which metric.
	Name MetricName `json:"name"`
	// History window in seconds for metric.series; default 120.
	Seconds int `json:"seconds,omitempty"`
}

// MediaListParams picks part of the library.
type MediaListParams struct {
	// Which kind of item; movie when empty. "library" lists the libraries.
	Type MediaType `json:"type,omitempty"`
	// A series' id to list its seasons, or a season's id to list its episodes.
	Parent string `json:"parent,omitempty"`
	// Maximum number of items; 0 means the provider default.
	Limit int `json:"limit,omitempty"`
	// Only items whose sort name (leading "The", "A" dropped) is at or after this, e.g. "d".
	From string `json:"from,omitempty"`
	// Only items whose sort name is before this, e.g. "g".
	Before string `json:"before,omitempty"`
	// Only items whose name contains this, any case.
	Search string `json:"search,omitempty"`
	// Skip this many first: a later page, with limit.
	Start int `json:"start,omitempty"`
	// Only these items, by id: those a filter keeps.
	IDs []string `json:"ids,omitempty"`
}

// MediaUpdateParams changes the user's data on an item. Fields left out stay as they are.
type MediaUpdateParams struct {
	// Item id.
	ID string `json:"id"`
	// Watched or not.
	Played *bool `json:"played,omitzero"`
	// Favourite or not.
	Favourite *bool `json:"favourite,omitzero"`
}

// MediaPlayParams plays an item on a device.
type MediaPlayParams struct {
	// Item id.
	ID string `json:"id"`
	// Device id from device.list.
	Device string `json:"device"`
	// Second to start at: 0 is from the beginning. Left out, it continues where the person left off.
	Start *int `json:"start,omitzero"`
}

// PlayEvent is a moment of playback a player reports.
type PlayEvent string

const (
	// Playing began.
	PlayStart PlayEvent = "start"
	// Still playing, or paused: where it is now.
	PlayProgress PlayEvent = "progress"
	// Playing ended: where it stopped.
	PlayStop PlayEvent = "stop"
)

// MediaProgressParams reports where a player is in an item, as the person watching.
type MediaProgressParams struct {
	// Item id.
	ID string `json:"id"`
	// start, progress or stop.
	Event PlayEvent `json:"event"`
	// Seconds into the item.
	At int `json:"at"`
	// Whether it is paused there.
	Paused bool `json:"paused,omitempty"`
	// The player's own id for this playing, the same from start to stop.
	Session string `json:"session,omitempty"`
}

// AlertUpdateParams acks or silences an alert. Fields left out stay as they are.
type AlertUpdateParams struct {
	// Alert id.
	ID string `json:"id"`
	// Ack it: it stays shown until it clears.
	Ack *bool `json:"ack,omitzero"`
	// Hide it for this many hours; 0 shows it again.
	SilenceHours *int `json:"silenceHours,omitzero"`
}

// NoParams is the params of capabilities that take none.
type NoParams struct{}

func (TaskListParams) params()      {}
func (TaskCreateParams) params()    {}
func (TaskUpdateParams) params()    {}
func (IDParams) params()            {}
func (NoteListParams) params()      {}
func (NoteWriteParams) params()     {}
func (PageCreateParams) params()    {}
func (PageParams) params()          {}
func (ItemAddParams) params()       {}
func (ItemUpdateParams) params()    {}
func (ItemRefParams) params()       {}
func (ItemMoveParams) params()      {}
func (PageRestoreParams) params()   {}
func (LimitParams) params()         {}
func (SessionListParams) params()   {}
func (MetricParams) params()        {}
func (NoParams) params()            {}
func (MediaListParams) params()     {}
func (MediaUpdateParams) params()   {}
func (MediaPlayParams) params()     {}
func (MediaProgressParams) params() {}
func (AlertUpdateParams) params()   {}

// ValueKind says which entity data a Value holds.
type ValueKind string

const (
	// A list of tasks.
	ValueTasks ValueKind = "tasks"
	// One task.
	ValueTask ValueKind = "task"
	// A list of notes.
	ValueNotes ValueKind = "notes"
	// One note.
	ValueNote ValueKind = "note"
	// The items of a list page.
	ValueItems ValueKind = "items"
	// A page's earlier versions.
	ValueVersions ValueKind = "versions"
	// The version a write kept: what the page held before it.
	ValueVersion ValueKind = "version"
	// A list of media items.
	ValueMedia ValueKind = "media"
	// A list of sessions.
	ValueSessions ValueKind = "sessions"
	// One metric value.
	ValueMetric ValueKind = "metric"
	// One metric series.
	ValueSeries ValueKind = "series"
	// A list of alerts.
	ValueAlerts ValueKind = "alerts"
	// A list of processes.
	ValueProcesses ValueKind = "processes"
	// One media item.
	ValueMediaItem ValueKind = "mediaItem"
	// A list of devices.
	ValueDevices ValueKind = "devices"
	// A list of volumes.
	ValueVolumes ValueKind = "volumes"
	// Checks: disks, arrays, links or services.
	ValueChecks ValueKind = "checks"
	// Nothing: the action succeeded.
	ValueNone ValueKind = "none"
)

// Value is what a capability returns: a union tagged by kind, with exactly the
// field named by kind set.
type Value struct {
	// Which field is set.
	Kind ValueKind `json:"kind"`
	// When the list set is one page of more: how many there are in all.
	Total int `json:"total,omitempty"`
	// Set when kind is "tasks".
	Tasks []Task `json:"tasks,omitzero" union:"tasks"`
	// Set when kind is "task".
	Task *Task `json:"task,omitzero" union:"task"`
	// Set when kind is "notes".
	Notes []Note `json:"notes,omitzero" union:"notes"`
	// Set when kind is "note".
	Note *Note `json:"note,omitzero" union:"note"`
	// Set when kind is "items".
	Items []Item `json:"items,omitzero" union:"items"`
	// Set when kind is "versions".
	Versions []Version `json:"versions,omitzero" union:"versions"`
	// Set when kind is "version".
	Version *Version `json:"version,omitzero" union:"version"`
	// Set when kind is "media".
	Media []MediaItem `json:"media,omitzero" union:"media"`
	// Set when kind is "sessions".
	Sessions []Session `json:"sessions,omitzero" union:"sessions"`
	// Set when kind is "metric".
	Metric *Metric `json:"metric,omitzero" union:"metric"`
	// Set when kind is "series".
	Series *Series `json:"series,omitzero" union:"series"`
	// Set when kind is "alerts".
	Alerts []Alert `json:"alerts,omitzero" union:"alerts"`
	// Set when kind is "processes".
	Processes []Process `json:"processes,omitzero" union:"processes"`
	// Set when kind is "mediaItem".
	MediaItem *MediaItem `json:"mediaItem,omitzero" union:"mediaItem"`
	// Set when kind is "devices".
	Devices []Device `json:"devices,omitzero" union:"devices"`
	// Set when kind is "volumes".
	Volumes []Volume `json:"volumes,omitzero" union:"volumes"`
	// Set when kind is "checks".
	Checks []Check `json:"checks,omitzero" union:"checks"`
}

// Spec is the contract of one capability: its params type, what it returns,
// whether it is an action, whether it can be streamed, and whether it may wait.
//
//gents:skip
type Spec struct {
	Title  string
	Params reflect.Type
	Result ValueKind
	Action bool
	Live   bool
	// Wait: an action that may be kept while its source can't be reached and sent later.
	// Only one that says what it changes, as it was read, so a late one that no longer fits
	// is refused rather than written over what changed meanwhile.
	Wait bool
}

// waits is s, an action that may wait.
func (s Spec) waits() Spec { s.Wait = true; return s }

func spec[P Params](title string, result ValueKind, action, live bool) Spec {
	return Spec{Title: title, Params: reflect.TypeFor[P](), Result: result, Action: action, Live: live}
}

// Specs holds every capability's spec, in catalog order.
var Specs = []struct {
	ID CapabilityID
	Spec
}{
	{TaskList, spec[TaskListParams]("Tasks", ValueTasks, false, true)},
	{TaskCreate, spec[TaskCreateParams]("Add task", ValueTask, true, false)},
	{TaskUpdate, spec[TaskUpdateParams]("Change task", ValueTask, true, false)},
	{TaskComplete, spec[IDParams]("Tick task", ValueTask, true, false)},
	{NoteList, spec[NoteListParams]("Notes", ValueNotes, false, false)},
	{NoteGet, spec[IDParams]("Note", ValueNote, false, true)},
	{NoteCreate, spec[NoteWriteParams]("Write note", ValueNote, true, false)},
	{NoteUpdate, spec[NoteWriteParams]("Update note", ValueNote, true, false)},
	{PageCreate, spec[PageCreateParams]("New list", ValueNote, true, false)},
	{ItemList, spec[PageParams]("Items", ValueItems, false, false)},
	{ItemAdd, spec[ItemAddParams]("Add item", ValueVersion, true, false).waits()},
	{ItemUpdate, spec[ItemUpdateParams]("Change item", ValueVersion, true, false).waits()},
	{ItemDelete, spec[ItemRefParams]("Delete item", ValueVersion, true, false).waits()},
	{ItemMove, spec[ItemMoveParams]("Move item", ValueVersion, true, false).waits()},
	{PageVersions, spec[PageParams]("Earlier versions", ValueVersions, false, false)},
	{PageRestore, spec[PageRestoreParams]("Restore version", ValueVersion, true, false)},
	{MediaLatest, spec[LimitParams]("Recently added", ValueMedia, false, false)},
	{MediaResume, spec[LimitParams]("Carry on watching", ValueMedia, false, false)},
	{MediaList, spec[MediaListParams]("Library", ValueMedia, false, false)},
	{MediaGet, spec[IDParams]("Media item", ValueMediaItem, false, false)},
	{MediaUpdate, spec[MediaUpdateParams]("Mark media", ValueNone, true, false)},
	{MediaPlay, spec[MediaPlayParams]("Play on device", ValueNone, true, false)},
	{MediaProgress, spec[MediaProgressParams]("Report playing", ValueNone, true, false)},
	{MediaScan, spec[NoParams]("Scan library", ValueNone, true, false)},
	{DeviceList, spec[NoParams]("Play on", ValueDevices, false, true)},
	{VolumeList, spec[NoParams]("Drives", ValueVolumes, false, true)},
	{SessionList, spec[SessionListParams]("Now playing", ValueSessions, false, true)},
	{SessionPause, spec[IDParams]("Pause playback", ValueNone, true, false)},
	{SessionUnpause, spec[IDParams]("Resume playback", ValueNone, true, false)},
	{SessionStop, spec[IDParams]("Stop playback", ValueNone, true, false)},
	{MetricGet, spec[MetricParams]("Metric", ValueMetric, false, true)},
	{MetricSeries, spec[MetricParams]("Metric history", ValueSeries, false, true)},
	{AlertList, spec[NoParams]("Raised alerts", ValueAlerts, false, true)},
	{AlertUpdate, spec[AlertUpdateParams]("Ack or silence alert", ValueNone, true, false)},
	{AlertClear, spec[NoParams]("Clear acks and silences", ValueNone, true, false)},
	{DiskList, spec[NoParams]("Disks", ValueChecks, false, true)},
	{ArrayList, spec[NoParams]("Arrays", ValueChecks, false, true)},
	{LinkList, spec[NoParams]("Network", ValueChecks, false, true)},
	{ServiceList, spec[NoParams]("Services", ValueChecks, false, true)},
	{ProcessList, spec[LimitParams]("Top processes", ValueProcesses, false, true)},
}

// Lookup returns a capability's spec.
func Lookup(id CapabilityID) (Spec, bool) {
	for _, s := range Specs {
		if s.ID == id {
			return s.Spec, true
		}
	}
	return Spec{}, false
}

// DecodeParams decodes a capability's params from JSON; empty data means zero params.
// Unknown fields are an error.
func DecodeParams(id CapabilityID, data []byte) (Params, error) {
	s, ok := Lookup(id)
	if !ok {
		return nil, fmt.Errorf("unknown capability %q", id)
	}
	p := reflect.New(s.Params)
	if len(bytes.TrimSpace(data)) > 0 && string(data) != "null" {
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(p.Interface()); err != nil {
			return nil, fmt.Errorf("%s params: %w", id, err)
		}
	}
	return p.Elem().Interface().(Params), nil
}

// Capability is one entity verb as a provider offers it.
type Capability struct {
	// "<entity>.<verb>".
	ID CapabilityID `json:"id"`
	// The entity it acts on.
	Entity EntityKind `json:"entity"`
	// What it does.
	Verb Verb `json:"verb"`
	// Short human title.
	Title string `json:"title"`
	// Kind of the Value it returns.
	Result ValueKind `json:"result"`
	// Invoked with POST /api/invoke/{id} rather than read.
	Action bool `json:"action,omitempty"`
	// Can be streamed with GET /api/stream.
	Live bool `json:"live,omitempty"`
	// Provider that implements it.
	Provider string `json:"provider"`
}

// ProviderState says whether a provider can be used.
type ProviderState string

const (
	// Reachable and answering.
	ProviderOK ProviderState = "ok"
	// Missing its URL or credentials; its capabilities are left out of compositions.
	ProviderUnconfigured ProviderState = "unconfigured"
	// Configured but failing.
	ProviderError ProviderState = "error"
)

// ProviderStatus reports one provider's health.
type ProviderStatus struct {
	// Provider name, e.g. "netdata".
	Provider string `json:"provider"`
	// Health.
	State ProviderState `json:"state"`
	// Version, page count or the error.
	Detail string `json:"detail,omitempty"`
	// Capabilities it implements.
	Provides []CapabilityID `json:"provides"`
}

// Catalog is the answer to GET /api/capabilities.
type Catalog struct {
	// Every provider's health.
	Providers []ProviderStatus `json:"providers"`
	// Every capability of every provider.
	Capabilities []Capability `json:"capabilities"`
}

// LiveValue is one tick of a streamed binding.
type LiveValue struct {
	// The binding this tick is for, as subscribed.
	Binding Binding `json:"binding"`
	// When the value was read.
	At time.Time `json:"at"`
	// The value; missing when error is set.
	Value *Value `json:"value,omitzero"`
	// Why the read failed.
	Error string `json:"error,omitempty"`
}
