package kit

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/casaide/subroutine/routine"

	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly-plugins/kit/source"
)

type notesConfig struct {
	URL  string `json:"url"`
	Down bool   `json:"down"`
}

func init() {
	source.Register(source.Of(source.Spec[notesConfig]{
		ID: "notes", Title: "Notes",
		SetURL: func(c *notesConfig, u string) { c.URL = u },
		New: func(c notesConfig, _ source.Env) (provider.Provider, error) {
			if c.URL != "http://notes.example" {
				return nil, fmt.Errorf("url %q", c.URL)
			}
			return notes{down: c.Down}, nil
		},
	}))
	source.Register(source.Of(source.Spec[notesConfig]{
		ID: "unset", Title: "Unset",
		New: func(c notesConfig, _ source.Env) (provider.Provider, error) {
			return unset{}, nil
		},
	}))
}

// A source is also an executable plugin: its config comes from NOTES_CONFIG, with NOTES_URL
// laid over it, it answers jobs on stdin, and a system that doesn't answer is away (exit 75).
func TestExecutable(t *testing.T) {
	stations := fstest.MapFS{"jobs.cue": {Data: []byte(`name: "jobs", title: "Jobs", place: "station"
steps: [{call: "task.list", title: "Jobs", as: "jobs"}]`)}}
	env := map[string]string{"NOTES_URL": "http://notes.example"}
	exec := func(stdin string, args ...string) (int, string) {
		var out, errs bytes.Buffer
		code := run("notes", stations, args, strings.NewReader(stdin), &out, &errs, func(k string) string { return env[k] })
		return code, out.String() + errs.String()
	}
	code, out := exec("", "manifest")
	if code != 0 || !strings.Contains(out, `"task.list"`) {
		t.Fatalf("manifest: %d %s", code, out)
	}
	c, err := routine.NewCatalog(routine.Facts{}, []byte(out))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	src, ok := c.Brought()["notes/jobs.cue"]
	if !ok {
		t.Fatalf("the plugin's station isn't in its manifest:\n%s", out)
	}
	if r, err := c.Load(src); err != nil || r.Place != "station" {
		t.Errorf("jobs: %v %+v", err, r)
	}
	if code, out := exec(`{"verb":"task.list","params":{}}`); code != 0 || !strings.Contains(out, "Bins") {
		t.Fatalf("task.list: %d %s", code, out)
	}
	env["NOTES_CONFIG"] = `{"down": true}`
	if code, out := exec(`{"verb":"notes.check"}`); code != 75 {
		t.Fatalf("check while down: %d %s", code, out)
	}
	if code, out := run("unset", nil, nil, strings.NewReader(`{"verb":"task.list"}`), &bytes.Buffer{}, &bytes.Buffer{}, func(string) string { return "" }), ""; code != 75 {
		t.Fatalf("a source with no address isn't away: %d %s", code, out)
	}
	if code, out := run("nothing", nil, nil, nil, &bytes.Buffer{}, &bytes.Buffer{}, func(string) string { return "" }), ""; code == 0 {
		t.Fatalf("an unknown source ran: %s", out)
	}
}

// unset is a source nobody has given an address.
type unset struct{ notes }

func (unset) Configured() bool { return false }
