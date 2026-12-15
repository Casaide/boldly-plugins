// Package silverbullet provides the Task and Note entities from a SilverBullet
// server through its /.fs file API. Task lists are pages.
package silverbullet

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/casaide/boldly-plugins/silverbullet/history"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly-plugins/silverbullet/note"
	"github.com/casaide/boldly/fetch"
)

// Config locates the server. Token is sent as a bearer token; User/Password as basic auth.
type Config struct {
	URL           string `json:"url"`
	Token         string `json:"token"`
	User          string `json:"user"`
	Password      string `json:"password"`
	DefaultList   string `json:"defaultList"`   // page task.create uses when no list is given
	FamilyPage    string `json:"familyPage"`    // where "post family note" appends
	WatchlistPage string `json:"watchlistPage"` // the watch-list page
	ListsFolder   string `json:"listsFolder"`   // where page.create starts new lists; "Lists" by default
	// Versions is the private folder where every write keeps what the page held before;
	// a fresh temporary folder when empty.
	Versions string `json:"versions"`
}

// library holds SilverBullet's bundled docs; their example tasks are not the family's.
const library = "Library/"

// SilverBullet is the adapter.
type SilverBullet struct {
	cfg  Config
	hist *history.Store
}

// New returns a SilverBullet adapter.
func New(cfg Config) *SilverBullet {
	dir := cfg.Versions
	if dir == "" {
		dir, _ = os.MkdirTemp("", "boldly-versions-")
	}
	return &SilverBullet{cfg, &history.Store{Dir: dir}}
}

func (s *SilverBullet) Name() string        { return "silverbullet" }
func (s *SilverBullet) Configured() bool    { return s.cfg.URL != "" }
func (s *SilverBullet) Poll() time.Duration { return 15 * time.Second }
func (s *SilverBullet) Provides() []contract.CapabilityID {
	return []contract.CapabilityID{
		contract.TaskList, contract.TaskCreate, contract.TaskUpdate, contract.TaskComplete,
		contract.NoteList, contract.NoteGet, contract.NoteCreate, contract.NoteUpdate,
		contract.PageCreate, contract.ItemList, contract.ItemAdd, contract.ItemUpdate, contract.ItemDelete, contract.ItemMove,
		contract.PageVersions, contract.PageRestore,
	}
}

func (s *SilverBullet) Status(ctx context.Context) contract.ProviderStatus {
	if !s.Configured() {
		return provider.Unconfigured(s, "set silverbullet.url")
	}
	files, err := s.list(ctx)
	return provider.Status(s, err, fmt.Sprintf("%d pages", len(files)))
}

func (s *SilverBullet) Do(ctx context.Context, id contract.CapabilityID, params contract.Params) (contract.Value, error) {
	switch id {
	case contract.TaskList:
		t, err := s.tasks(ctx, params.(contract.TaskListParams))
		return contract.Value{Kind: contract.ValueTasks, Tasks: t}, err
	case contract.TaskCreate:
		t, err := s.createTask(ctx, params.(contract.TaskCreateParams))
		return contract.Value{Kind: contract.ValueTask, Task: t}, err
	case contract.TaskUpdate:
		p := params.(contract.TaskUpdateParams)
		t, err := s.setTask(ctx, p.ID, p.Done, p.Title)
		return contract.Value{Kind: contract.ValueTask, Task: t}, err
	case contract.TaskComplete:
		done := true
		t, err := s.setTask(ctx, params.(contract.IDParams).ID, &done, nil)
		return contract.Value{Kind: contract.ValueTask, Task: t}, err
	case contract.NoteList:
		n, err := s.notes(ctx, params.(contract.NoteListParams))
		return contract.Value{Kind: contract.ValueNotes, Notes: n}, err
	case contract.NoteGet:
		n, err := s.note(ctx, params.(contract.IDParams).ID)
		return contract.Value{Kind: contract.ValueNote, Note: n}, err
	case contract.NoteCreate, contract.NoteUpdate:
		n, err := s.write(ctx, params.(contract.NoteWriteParams))
		return contract.Value{Kind: contract.ValueNote, Note: n}, err
	case contract.PageCreate:
		n, err := s.createPage(ctx, params.(contract.PageCreateParams))
		return contract.Value{Kind: contract.ValueNote, Note: n}, err
	case contract.ItemList:
		it, err := s.items(ctx, params.(contract.PageParams).Page)
		return contract.Value{Kind: contract.ValueItems, Items: it}, err
	case contract.ItemAdd:
		p := params.(contract.ItemAddParams)
		return kept(s.edit(ctx, p.Page, func(c string) (string, error) {
			if strings.TrimSpace(p.Text) == "" {
				return "", fmt.Errorf("an item needs some text")
			}
			return note.AddItem(c, p.Text, p.Bullet), nil
		}))
	case contract.ItemUpdate:
		p := params.(contract.ItemUpdateParams)
		return kept(s.change(ctx, p.ID, p.Was, note.Edit{Text: p.Text, Done: p.Done}))
	case contract.ItemDelete:
		p := params.(contract.ItemRefParams)
		return kept(s.change(ctx, p.ID, p.Was, note.Edit{Delete: true}))
	case contract.ItemMove:
		p := params.(contract.ItemMoveParams)
		dir := map[string]int{"up": -1, "down": 1}[p.Dir]
		if dir == 0 {
			return contract.Value{}, fmt.Errorf("move %q: up or down", p.Dir)
		}
		return kept(s.change(ctx, p.ID, p.Was, note.Edit{Move: dir}))
	case contract.PageVersions:
		return contract.Value{Kind: contract.ValueVersions, Versions: s.hist.List(params.(contract.PageParams).Page)}, nil
	case contract.PageRestore:
		return kept(s.restore(ctx, params.(contract.PageRestoreParams)))
	}
	return contract.Value{}, provider.ErrUnknown
}

func none(err error) (contract.Value, error) { return contract.Value{Kind: contract.ValueNone}, err }

// kept is a write's result: the version it kept of what the page held before.
func kept(v contract.Version, err error) (contract.Value, error) {
	if err != nil {
		return contract.Value{}, err
	}
	return contract.Value{Kind: contract.ValueVersion, Version: &v}, nil
}

// restore puts a page back as a version held it, keeping what it holds now as a version
// in turn; with Expect, only while the page still holds what that write left.
func (s *SilverBullet) restore(ctx context.Context, p contract.PageRestoreParams) (contract.Version, error) {
	old, err := s.hist.Get(p.Page, p.Version)
	if err != nil {
		return contract.Version{}, err
	}
	if p.Expect != "" {
		now, err := s.get(ctx, p.Page)
		if err != nil && !fetch.IsNotFound(err) {
			return contract.Version{}, err
		}
		if history.Sum(now) != p.Expect {
			return contract.Version{}, fmt.Errorf("%s: %w", p.Page, contract.ErrChanged)
		}
	}
	return s.put(ctx, p.Page, old)
}

// items are a page's tasks and bullets in page order, each with the line it was read as.
func (s *SilverBullet) items(ctx context.Context, name string) ([]contract.Item, error) {
	content, err := s.get(ctx, name)
	if err != nil {
		return nil, err
	}
	out := []contract.Item{}
	its := note.Items(content)
	for i, it := range its {
		out = append(out, contract.Item{ID: fmt.Sprintf("%s:%d", name, it.Line), Page: name, Text: it.Text, Task: it.Task, Done: it.Done,
			Was: it.Raw, First: i == 0, Last: i == len(its)-1})
	}
	return out, nil
}

// edit reads a page afresh, changes it and writes it back.
func (s *SilverBullet) edit(ctx context.Context, name string, f func(string) (string, error)) (contract.Version, error) {
	content, err := s.get(ctx, name)
	if err != nil {
		return contract.Version{}, err
	}
	next, err := f(content)
	if errors.Is(err, note.ErrChanged) {
		return contract.Version{}, fmt.Errorf("%s: %w", name, contract.ErrChanged)
	}
	if err != nil {
		return contract.Version{}, err
	}
	return s.put(ctx, name, next)
}

// change edits the item "<page>:<line>", refused when its line is no longer was.
func (s *SilverBullet) change(ctx context.Context, id, was string, e note.Edit) (contract.Version, error) {
	i := strings.LastIndex(id, ":")
	line, err := strconv.Atoi(id[i+1:])
	if i < 0 || err != nil {
		return contract.Version{}, fmt.Errorf("item id %q is not <page>:<line>", id)
	}
	return s.edit(ctx, id[:i], func(c string) (string, error) { return note.Change(c, line, was, e) })
}

// createPage starts a new list page in the lists folder. It never replaces a page.
func (s *SilverBullet) createPage(ctx context.Context, p contract.PageCreateParams) (*contract.Note, error) {
	title := strings.TrimSpace(p.Title)
	folder := strings.Trim(cmp.Or(p.Folder, s.cfg.ListsFolder, "Lists"), "/")
	if title == "" || strings.ContainsAny(title, "/\\#[]|^") || strings.HasPrefix(title, ".") || strings.Contains(folder, "..") {
		return nil, fmt.Errorf("%q can't be a page name", title)
	}
	name := folder + "/" + title
	if _, err := s.get(ctx, name); err == nil {
		return nil, fmt.Errorf("%s already exists", name)
	} else if !fetch.IsNotFound(err) {
		return nil, err
	}
	content := "# " + title + "\n\n"
	if _, err := s.put(ctx, name, content); err != nil {
		return nil, err
	}
	n := toNote(page{file{Name: name}, note.Parse(name, content), content}, true)
	return &n, nil
}

func (s *SilverBullet) header() http.Header {
	h := http.Header{"X-Sync-Mode": {"true"}}
	if s.cfg.Token != "" {
		h.Set("Authorization", "Bearer "+s.cfg.Token)
	}
	if s.cfg.User != "" {
		r, _ := http.NewRequest(http.MethodGet, "/", nil)
		r.SetBasicAuth(s.cfg.User, s.cfg.Password)
		h.Set("Authorization", r.Header.Get("Authorization"))
	}
	return h
}

func (s *SilverBullet) fileURL(page string) string {
	segments := strings.Split(page+".md", "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	return s.cfg.URL + "/.fs/" + strings.Join(segments, "/")
}

func (s *SilverBullet) get(ctx context.Context, page string) (string, error) {
	b, err := fetch.Do(ctx, http.MethodGet, s.fileURL(page), s.header(), nil)
	return string(b), err
}

// put writes a page, first keeping what it held as a version; the version is returned.
func (s *SilverBullet) put(ctx context.Context, page, content string) (contract.Version, error) {
	before, err := s.get(ctx, page)
	if err != nil && !fetch.IsNotFound(err) {
		return contract.Version{}, err
	}
	v, err := s.hist.Save(page, before, content)
	if err != nil {
		return contract.Version{}, fmt.Errorf("keeping the earlier version of %s: %w", page, err)
	}
	h := s.header()
	h.Set("Content-Type", "text/markdown")
	_, err = fetch.Do(ctx, http.MethodPut, s.fileURL(page), h, strings.NewReader(content))
	return v, err
}

// file is one page in the /.fs listing.
type file struct {
	Name     string // page name without .md
	Modified time.Time
}

// list returns every page outside Library/.
func (s *SilverBullet) list(ctx context.Context) ([]file, error) {
	h := s.header()
	h.Set("Accept", "application/json")
	b, err := fetch.Do(ctx, http.MethodGet, s.cfg.URL+"/.fs", h, nil)
	if err != nil {
		return nil, err
	}
	var meta []struct {
		Name         string `json:"name"`
		LastModified int64  `json:"lastModified"`
	}
	if err := json.Unmarshal(b, &meta); err != nil {
		return nil, err
	}
	var out []file
	for _, m := range meta {
		name, ok := strings.CutSuffix(m.Name, ".md")
		if ok && !strings.HasPrefix(name, library) {
			out = append(out, file{name, time.UnixMilli(m.LastModified).UTC()})
		}
	}
	return out, nil
}

// page is a fetched, parsed page.
type page struct {
	file
	note.Page
	content string
}

// read fetches and parses pages, eight at a time.
func (s *SilverBullet) read(ctx context.Context, files []file) ([]page, error) {
	out := make([]page, len(files))
	errs := make([]error, len(files))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, f := range files {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			content, err := s.get(ctx, f.Name)
			out[i], errs[i] = page{f, note.Parse(f.Name, content), content}, err
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// matches reports whether name is one of lists or starts with one of prefixes.
func matches(name string, lists, prefixes []string) bool {
	return slices.Contains(lists, name) || slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(name, p) })
}

func intersects(a, b []string) bool {
	return slices.ContainsFunc(a, func(x string) bool { return slices.Contains(b, x) })
}

// tasks lists tasks on pages matching any filter. Without tag filters only matching pages are fetched.
func (s *SilverBullet) tasks(ctx context.Context, p contract.TaskListParams) ([]contract.Task, error) {
	files, err := s.list(ctx)
	if err != nil {
		return nil, err
	}
	unfiltered := len(p.Lists) == 0 && len(p.Prefixes) == 0 && len(p.Tags) == 0
	if !unfiltered && len(p.Tags) == 0 {
		files = slices.DeleteFunc(files, func(f file) bool { return !matches(f.Name, p.Lists, p.Prefixes) })
	}
	pages, err := s.read(ctx, files)
	if err != nil {
		return nil, err
	}
	out := []contract.Task{}
	for _, pg := range pages {
		onList := unfiltered || matches(pg.file.Name, p.Lists, p.Prefixes)
		for _, t := range note.Tasks(pg.Page, pg.content) {
			if (onList || intersects(t.Tags, p.Tags)) && (p.Done || !t.Done) {
				out = append(out, task(pg.file.Name, t))
			}
		}
	}
	return out, nil
}

func task(pageName string, t note.Task) contract.Task {
	return contract.Task{
		ID: fmt.Sprintf("%s:%d", pageName, t.Line), Provider: "silverbullet", Title: t.Text, Done: t.Done,
		List: pageName, Tags: t.Tags, Due: t.Due, Attrs: t.Attrs, SilverBullet: &contract.TaskSilverBullet{Line: t.Line},
	}
}

// taskAt parses content and returns the task on a 1-based line.
func taskAt(pageName, content string, line int) (*contract.Task, error) {
	for _, t := range note.Tasks(note.Parse(pageName, content), content) {
		if t.Line == line {
			ct := task(pageName, t)
			return &ct, nil
		}
	}
	return nil, fmt.Errorf("%s:%d is not a task", pageName, line)
}

// createTask appends a task to its list's page, creating the page if needed.
func (s *SilverBullet) createTask(ctx context.Context, p contract.TaskCreateParams) (*contract.Task, error) {
	list := cmp.Or(p.List, s.cfg.DefaultList)
	content, err := s.get(ctx, list)
	if err != nil && !fetch.IsNotFound(err) {
		return nil, err
	}
	content = note.Append(content, note.TaskLine(p.Title, p.Tags, p.Due, p.Attrs))
	if _, err := s.put(ctx, list, content); err != nil {
		return nil, err
	}
	return taskAt(list, content, strings.Count(content, "\n"))
}

// setTask changes the task with id "<page>:<line>".
func (s *SilverBullet) setTask(ctx context.Context, id string, done *bool, title *string) (*contract.Task, error) {
	i := strings.LastIndex(id, ":")
	line, err := strconv.Atoi(id[i+1:])
	if err != nil {
		return nil, fmt.Errorf("task id %q is not <page>:<line>", id)
	}
	pageName := id[:i]
	content, err := s.get(ctx, pageName)
	if err != nil {
		return nil, err
	}
	content, err = note.SetTask(content, line, done, title)
	if err != nil {
		return nil, err
	}
	if _, err := s.put(ctx, pageName, content); err != nil {
		return nil, err
	}
	return taskAt(pageName, content, line)
}

func toNote(pg page, body bool) contract.Note {
	n := contract.Note{ID: pg.file.Name, Provider: "silverbullet", Title: path.Base(pg.file.Name), Tags: pg.Tags, Hint: cmp.Or(pg.Hint, note.Shape(pg.Body))}
	if !pg.Modified.IsZero() {
		n.Modified = &pg.Modified
	}
	if body {
		n.Body = pg.Body
	}
	return n
}

// notes lists pages matching the prefix or any tag. Without tag filters only matching pages are fetched.
func (s *SilverBullet) notes(ctx context.Context, p contract.NoteListParams) ([]contract.Note, error) {
	files, err := s.list(ctx)
	if err != nil {
		return nil, err
	}
	unfiltered := p.Prefix == "" && len(p.Tags) == 0
	var prefixes []string
	if p.Prefix != "" {
		prefixes = []string{p.Prefix}
	}
	if !unfiltered && len(p.Tags) == 0 {
		files = slices.DeleteFunc(files, func(f file) bool { return !matches(f.Name, nil, prefixes) })
	}
	pages, err := s.read(ctx, files)
	if err != nil {
		return nil, err
	}
	if p.Recent {
		slices.SortStableFunc(pages, func(a, b page) int { return b.file.Modified.Compare(a.file.Modified) })
	}
	out := []contract.Note{}
	for _, pg := range pages {
		if unfiltered || matches(pg.file.Name, nil, prefixes) || intersects(pg.Tags, p.Tags) {
			out = append(out, toNote(pg, false))
		}
	}
	return out, nil
}

func (s *SilverBullet) note(ctx context.Context, name string) (*contract.Note, error) {
	content, err := s.get(ctx, name)
	if err != nil {
		return nil, err
	}
	n := toNote(page{file{Name: name}, note.Parse(name, content), content}, true)
	return &n, nil
}

// write appends to a page (creating it if missing) or replaces its body.
func (s *SilverBullet) write(ctx context.Context, p contract.NoteWriteParams) (*contract.Note, error) {
	content := p.Body
	if p.Append != "" {
		old, err := s.get(ctx, p.ID)
		if err != nil && !fetch.IsNotFound(err) {
			return nil, err
		}
		content = note.Append(old, p.Append)
	}
	if _, err := s.put(ctx, p.ID, content); err != nil {
		return nil, err
	}
	n := toNote(page{file{Name: p.ID}, note.Parse(p.ID, content), content}, true)
	return &n, nil
}
