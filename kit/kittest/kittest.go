// Package kittest checks a Go plugin keeps the contract: its manifest compiles, and every
// station it brings checks against its own verbs.
package kittest

import (
	"io/fs"
	"testing"

	"github.com/casaide/boldly-plugins/kit"
	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/subroutine/routine"
)

// Stations fails t unless p's manifest, with stations' routines, makes a catalog in which
// every one of them loads.
func Stations(t *testing.T, p provider.Provider, stations fs.FS) {
	t.Helper()
	f, err := kit.Func(p)
	if err != nil {
		t.Fatal(err)
	}
	m, err := f(t.Context(), nil, "manifest")
	if err != nil {
		t.Fatal(err)
	}
	r, err := kit.Routines(stations)
	if err != nil {
		t.Fatal(err)
	}
	c, err := routine.NewCatalog(routine.Facts{}, append(m, r...))
	if err != nil {
		t.Fatalf("%v\n%s%s", err, m, r)
	}
	names, _ := fs.Glob(stations, "*.cue")
	if len(names) == 0 {
		t.Fatal("no stations")
	}
	for _, n := range names {
		src, ok := c.Brought()[p.Name()+"/"+n]
		if !ok {
			t.Errorf("%s isn't in the manifest", n)
			continue
		}
		if _, err := c.Load(src); err != nil {
			t.Errorf("%s: %v", n, err)
		}
	}
}
