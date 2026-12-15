package kit

import (
	"strings"
	"testing"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly/view"
	"github.com/casaide/subroutine/routine"
)

func allCapabilities() []contract.CapabilityID {
	var ids []contract.CapabilityID
	for _, s := range contract.Specs {
		ids = append(ids, s.ID)
	}
	return ids
}

// Every built-in capability is a verb of the built-in manifest, with params from its Go type
// and the shapes from builtin.cue.
func TestBuiltin(t *testing.T) {
	m, err := Builtin(allCapabilities())
	if err != nil {
		t.Fatal(err)
	}
	c, err := routine.NewCatalog(routine.Facts{}, m)
	if err != nil {
		t.Fatalf("%v\n%s", err, m)
	}
	for _, s := range contract.Specs {
		v, ok := c.Verb(string(s.ID))
		if !ok {
			t.Errorf("no verb %s", s.ID)
			continue
		}
		if (v.Tier == "act") != s.Action {
			t.Errorf("%s tier %s", s.ID, v.Tier)
		}
		if !s.Action && v.Shape == "" {
			t.Errorf("read verb %s has no shape", s.ID)
		}
	}
	if v, _ := c.Verb("media.list"); !v.Browse || v.Shape != "list" || v.Items != "media" {
		t.Errorf("media.list %+v", v)
	}
	if v, _ := c.Verb("task.list"); v.Title != "Tasks" {
		t.Errorf("title from the Go spec: %q", v.Title)
	}
	s, err := c.Slot("media.play", "device")
	if err != nil || s.From != "device.list" {
		t.Errorf("media.play device slot %+v %v", s, err)
	}
	if e, ok := c.Entity("volume"); !ok || !strings.Contains(e.State, "atleast:90") {
		t.Errorf("volume entity %+v", e)
	}
	// A routine can be checked against Go-derived params: a param media.list doesn't take is refused.
	if _, err := c.Load([]byte(`name: "x", title: "X", params: {}, steps: [{call: "media.list", with: {kind: "movie"}}]`)); err == nil {
		t.Error("unknown param accepted")
	}
	// A map param is a struct of its element: attrs takes strings by name.
	if err := c.Check("task.create", map[string]any{"title": "Dune", "attrs": map[string]any{"media": "8f3a"}}); err != nil {
		t.Errorf("attrs refused: %v", err)
	}
	if err := c.Check("task.create", map[string]any{"title": "Dune", "attrs": map[string]any{"media": 3}}); err == nil {
		t.Error("an attr that isn't text accepted")
	}
	// A task's attributes are kept, not shown: the line reads as written, its due date too.
	if e, _ := c.Entity("task"); view.Field(e.Label, map[string]any{"title": "Arrival (2016) [media: 8f3a] [due: 2026-12-20]"}, time.Now()) != "Arrival (2016) [due: 2026-12-20]" {
		t.Errorf("task label %q", e.Label)
	}
	// Lists of tasks can keep a collection of anything: a Watch list is made in one go.
	if k, ok := c.Keep("list"); !ok || k.Read.Call != "task.list" {
		t.Errorf("keeps %+v", c.Keeps())
	}
	if _, err := c.MakeCollection(routine.Made{Title: "Watch list", On: "media"}, "list", "Ana"); err != nil {
		t.Errorf("watch list: %v", err)
	}
	// Only what is provided is declared: without a way to add a task, nothing is kept in lists.
	m, _ = Builtin([]contract.CapabilityID{contract.TaskList})
	c, err = routine.NewCatalog(routine.Facts{}, m)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Verbs(), " "); !strings.Contains(got, "task.list") || strings.Contains(got, "media.list") {
		t.Errorf("verbs %s", got)
	}
	if len(c.Keeps()) != 0 {
		t.Errorf("keeps without task.create: %+v", c.Keeps())
	}
}

// Boldly's own entities say what their fields mean, so the composer can offer checks on them in
// plain words, and every typed field is one the entity's items really have.
func TestBuiltinFields(t *testing.T) {
	m, _ := Builtin(allCapabilities())
	c, err := routine.NewCatalog(routine.Facts{}, m)
	if err != nil {
		t.Fatal(err)
	}
	for ent, want := range map[string]map[string]string{
		"volume": {"percent": "percent", "avail": "bytes"},
		"check":  {"status": "state"},
		"device": {"online": "bool"},
		"media":  {"played": "bool", "year": "number"},
	} {
		e, _ := c.Entity(ent)
		for f, kind := range want {
			if e.Fields[f].Kind != kind {
				t.Errorf("%s.%s is %q, want %q", ent, f, e.Fields[f].Kind, kind)
			}
		}
	}
	if e, _ := c.Entity("check"); e.Fields["status"].Good != "ok" {
		t.Error("a check's good status isn't ok")
	}
}

// The composer offers the built-in verbs in a few families: what you watch, what you write,
// the machine. A verb the manifest puts in no group is its own category.
func TestBuiltinGroups(t *testing.T) {
	m, err := Builtin(allCapabilities())
	if err != nil {
		t.Fatal(err)
	}
	c, err := routine.NewCatalog(routine.Facts{}, m)
	if err != nil {
		t.Fatal(err)
	}
	for verb, want := range map[string]string{"media.play": "media", "session.stop": "media", "item.add": "notes", "disk.list": "system", "alert.update": "system"} {
		if got := c.Group(verb); got != want {
			t.Errorf("%s in %q, want %q", verb, got, want)
		}
	}
}
