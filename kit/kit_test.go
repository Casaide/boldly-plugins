package kit

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly/person"
	"github.com/casaide/boldly/plugin"

	"github.com/casaide/subroutine/routine"
)

type notes struct {
	down bool
}

func (notes) Name() string     { return "notes" }
func (notes) Configured() bool { return true }
func (n notes) Status(context.Context) contract.ProviderStatus {
	if n.down {
		return contract.ProviderStatus{Provider: "notes", State: contract.ProviderError, Detail: "dial tcp: refused"}
	}
	return contract.ProviderStatus{Provider: "notes", State: contract.ProviderOK, Detail: "12 pages"}
}
func (notes) Provides() []contract.CapabilityID {
	return []contract.CapabilityID{contract.TaskList, contract.TaskCreate, contract.TaskComplete}
}
func (notes) Poll() time.Duration { return 0 }
func (notes) Do(_ context.Context, id contract.CapabilityID, p contract.Params) (contract.Value, error) {
	if id == contract.TaskCreate {
		return contract.Value{}, nil
	}
	return contract.Value{Tasks: []contract.Task{{ID: "a:1", Title: "Bins"}}}, nil
}
func (notes) Link(_ context.Context, user, pass string) (person.Link, error) {
	if pass != "right" {
		return person.Link{}, person.ErrLogin
	}
	return person.Link{ID: user + "-id", Token: "t"}, nil
}

func call(t *testing.T, f plugin.Func, verb string, params any) (map[string]any, error) {
	t.Helper()
	job, _ := json.Marshal(map[string]any{"verb": verb, "params": params})
	out, err := f(context.Background(), job)
	if err != nil {
		return nil, err
	}
	var v map[string]any
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	return v, nil
}

// A Go provider is a plugin like any other: its own manifest, only its own entities, and
// its verbs answered as JSON.
func TestProviderIsAPlugin(t *testing.T) {
	f, err := Func(notes{})
	if err != nil {
		t.Fatal(err)
	}
	m, err := f(context.Background(), nil, "manifest")
	if err != nil {
		t.Fatal(err)
	}
	c, err := routine.NewCatalog(routine.Facts{}, m)
	if err != nil {
		t.Fatalf("%v\n%s", err, m)
	}
	if o, _ := c.Owner("task.list"); o.Adapter != "notes" {
		t.Fatalf("task.list belongs to %q", o.Adapter)
	}
	if _, ok := c.Entity("media"); ok {
		t.Error("a notes source declares media")
	}
	if _, ok := c.Keep("list"); !ok {
		t.Error("tasks keep lists")
	}
	v, err := call(t, f, "task.list", map[string]any{})
	if err != nil || !strings.Contains(fmtJSON(v), "Bins") {
		t.Fatalf("task.list = %v, %v", v, err)
	}
	if _, err := call(t, f, "task.list", map[string]any{"nope": 1}); err == nil {
		t.Error("bad params accepted")
	}
}

// <name>.check says whether the source answers; when it doesn't, that's away, not broken.
func TestCheck(t *testing.T) {
	f, _ := Func(notes{})
	if v, err := call(t, f, "notes.check", nil); err != nil || v["detail"] != "12 pages" {
		t.Fatalf("check = %v, %v", v, err)
	}
	f, _ = Func(notes{down: true})
	if _, err := call(t, f, "notes.check", nil); !errors.Is(err, contract.ErrUnavailable) {
		t.Fatalf("down = %v", err)
	}
}

// People link their own account through the plugin's link job.
func TestLink(t *testing.T) {
	f, _ := Func(notes{})
	r := &plugin.Runner{Funcs: map[string]plugin.Func{"notes": f}}
	l, err := r.Link(context.Background(), "notes", "ana", "right")
	if err != nil || l.ID != "ana-id" {
		t.Fatalf("link = %+v, %v", l, err)
	}
	if _, err := r.Link(context.Background(), "notes", "ana", "wrong"); !errors.Is(err, person.ErrLogin) {
		t.Fatalf("wrong password = %v", err)
	}
}

// Funcs are the configured providers of a registry, by name.
func TestFuncs(t *testing.T) {
	fs, err := Funcs(provider.NewRegistry(notes{}))
	if err != nil || len(fs) != 1 || fs["notes"] == nil {
		t.Fatalf("funcs = %v, %v", fs, err)
	}
}

func fmtJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
