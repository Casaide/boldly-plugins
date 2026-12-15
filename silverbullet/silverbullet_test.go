package silverbullet

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/casaide/boldly-plugins/fakes"
	"github.com/casaide/boldly-plugins/kit/contract"
)

func setup(t *testing.T) (*SilverBullet, *fakes.Fixtures) {
	f := fakes.New(false)
	srv := httptest.NewServer(f.Handler())
	t.Cleanup(srv.Close)
	return New(Config{URL: srv.URL + fakes.SilverBullet, DefaultList: "Inbox"}), f
}

func do(t *testing.T, s *SilverBullet, id contract.CapabilityID, p contract.Params) contract.Value {
	t.Helper()
	v, err := s.Do(context.Background(), id, p)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func ids(tasks []contract.Task) string {
	var out []string
	for _, t := range tasks {
		out = append(out, t.ID+" "+t.Title)
	}
	return strings.Join(out, "|")
}

func TestStatusSkipsLibrary(t *testing.T) {
	s, _ := setup(t)
	if st := s.Status(context.Background()); st.State != contract.ProviderOK || st.Detail != "6 pages" {
		t.Errorf("status = %+v", st)
	}
}

func TestNotes(t *testing.T) {
	s, _ := setup(t)
	n := do(t, s, contract.NoteList, contract.NoteListParams{Tags: []string{"house"}}).Notes
	if len(n) != 1 || n[0].ID != "House" || n[0].Hint != "checklist" || n[0].Body != "" || n[0].Modified == nil {
		t.Errorf("notes by tag = %+v", n)
	}
	n = do(t, s, contract.NoteList, contract.NoteListParams{Prefix: "Tech/"}).Notes
	if len(n) != 1 || n[0].ID != "Tech/Workshop" || n[0].Title != "Workshop" {
		t.Errorf("notes by prefix = %+v", n)
	}
	note := do(t, s, contract.NoteGet, contract.IDParams{ID: "House"}).Note
	if note.Tags[0] != "house" || !strings.HasPrefix(note.Body, "# House jobs") {
		t.Errorf("note = %+v", note)
	}
}

// House jobs: open tasks on House, under Tech/ or tagged #house, never from Library/.
func TestHouseJobs(t *testing.T) {
	s, _ := setup(t)
	v := do(t, s, contract.TaskList, contract.TaskListParams{Lists: []string{"House"}, Prefixes: []string{"Tech/"}, Tags: []string{"house"}})
	want := "House:7 Bleed the radiators [due: 2026-12-12]|House:8 Fix the bathroom extractor fan|House:10 Take the recycling out #weekly|" +
		"Shopping:4 Fuse for the boiler #house|Tech/Workshop:5 Build the renderer #workshop|Tech/Workshop:6 Mount the wall panel by the front door|" +
		"Tech/Workshop:9 Renderer parity with the sketch #workshop|Tech/Workshop:10 Netdata on nas: real disk mounts #nas"
	if got := ids(v.Tasks); got != want {
		t.Errorf("tasks\n got %s\nwant %s", got, want)
	}
	if v.Tasks[0].List != "House" || v.Tasks[0].Due != "2026-12-12" || v.Tasks[0].SilverBullet.Line != 7 {
		t.Errorf("first = %+v", v.Tasks[0])
	}
}

func TestDoneTasks(t *testing.T) {
	s, _ := setup(t)
	all := do(t, s, contract.TaskList, contract.TaskListParams{Lists: []string{"Tech/Workshop"}, Done: true}).Tasks
	done := 0
	for _, task := range all {
		if task.Done {
			done++
		}
	}
	if len(all) != 6 || done != 2 {
		t.Errorf("Tech/Workshop tasks = %+v", all)
	}
	if n := len(do(t, s, contract.TaskList, contract.TaskListParams{}).Tasks); n != 12 {
		t.Errorf("all open tasks outside Library/ = %d", n)
	}
}

func TestTaskActions(t *testing.T) {
	s, f := setup(t)
	created := do(t, s, contract.TaskCreate, contract.TaskCreateParams{Title: "Dune", List: "Watchlist", Tags: []string{"film"}}).Task
	if created.ID != "Watchlist:9" || created.Done || created.Tags[len(created.Tags)-1] != "film" {
		t.Errorf("created = %+v", created)
	}
	if !strings.HasSuffix(f.Page("Watchlist"), "- [x] Andor S1\n- [ ] Dune #film\n") {
		t.Errorf("watchlist: %q", f.Page("Watchlist"))
	}
	inbox := do(t, s, contract.TaskCreate, contract.TaskCreateParams{Title: "Call the plumber", Due: "2026-12-20"}).Task
	if f.Page("Inbox") != "- [ ] Call the plumber [due: 2026-12-20]\n" || inbox.Due != "2026-12-20" {
		t.Errorf("inbox: %q %+v", f.Page("Inbox"), inbox)
	}
	film := do(t, s, contract.TaskCreate, contract.TaskCreateParams{Title: "Arrival (2016)", List: "Ana/Watch list", Attrs: map[string]string{"media": "8f3a"}}).Task
	if f.Page("Ana/Watch list") != "- [ ] Arrival (2016) [media: 8f3a]\n" || film.Attrs["media"] != "8f3a" {
		t.Errorf("a new list, with the film's id: %q %+v", f.Page("Ana/Watch list"), film)
	}
	done := do(t, s, contract.TaskComplete, contract.IDParams{ID: "House:7"}).Task
	if !done.Done || !strings.Contains(f.Page("House"), "- [x] Bleed the radiators") {
		t.Errorf("complete: %+v %q", done, f.Page("House"))
	}
	title, open := "Fix the extractor fan", false
	updated := do(t, s, contract.TaskUpdate, contract.TaskUpdateParams{ID: "House:9", Title: &title, Done: &open}).Task
	if updated.Title != title || !strings.Contains(f.Page("House"), "- [ ] Fix the extractor fan") {
		t.Errorf("update: %+v %q", updated, f.Page("House"))
	}
}

func TestNoteWrites(t *testing.T) {
	s, f := setup(t)
	n := do(t, s, contract.NoteUpdate, contract.NoteWriteParams{ID: "boldly-test", Append: "nas is busy"}).Note
	if !strings.HasSuffix(f.Page("boldly-test"), "testing.\nnas is busy\n") || !strings.HasSuffix(n.Body, "nas is busy\n") {
		t.Errorf("append: %q", f.Page("boldly-test"))
	}
	do(t, s, contract.NoteUpdate, contract.NoteWriteParams{ID: "New Page", Append: "first"})
	do(t, s, contract.NoteCreate, contract.NoteWriteParams{ID: "Other", Body: "# Other\n"})
	if f.Page("New Page") != "first\n" || f.Page("Other") != "# Other\n" {
		t.Errorf("new pages: %q %q", f.Page("New Page"), f.Page("Other"))
	}
}
