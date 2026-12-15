package main

import (
	"reflect"
	"strings"
	"testing"
)

func n(role, name string, kids ...*Node) *Node { return &Node{Role: role, Name: name, Children: kids} }

// grid is how Jellyfin's Films page reads to a screen reader: cards laid out flat.
func grid() *Node {
	bar := &Node{Role: "progressbar", Value: "71"}
	return n("RootWebArea", "Films",
		n("banner", "", n("link", "Films")),
		n("main", "",
			n("group", "", n("button", "A")),
			n("image", ""), n("link", "Amélie (2001)", n("StaticText", "Amélie (2001)")), n("generic", "", n("StaticText", "2001")),
			n("image", ""), bar, n("link", "Local Hero (1983)"), n("StaticText", "1983"),
		))
}

func TestFindByRoleAndName(t *testing.T) {
	root := grid()
	got, err := Find(root, Target{Role: "link", Name: "Local Hero (1983)"})
	if err != nil || got.Name != "Local Hero (1983)" {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := Find(root, Target{Role: "link", Name: "Brazil (1985)"}); err == nil || !strings.Contains(err.Error(), "no link") {
		t.Fatalf("missing link should say so, got %v", err)
	}
	if _, err := Find(root, Target{Role: "link", Name: "local hero", Contains: true}); err != nil {
		t.Fatalf("contains is case-blind: %v", err)
	}
}

func TestWithinScopes(t *testing.T) {
	all := All(grid(), Target{Role: "link", Name: "Films"})
	in := All(grid(), Target{Role: "link", Within: &Target{Role: "main"}})
	if len(all) != 1 || len(in) != 2 {
		t.Fatalf("all=%d in main=%d", len(all), len(in))
	}
}

func TestRecordsSplitsFlatCards(t *testing.T) {
	main, _ := Find(grid(), Target{Role: "main"})
	got := Records(main, Target{Role: "image"}, map[string]string{"title": "link", "year": "StaticText", "watched": "progressbar"})
	want := []map[string]string{
		{"title": "Amélie (2001)", "year": "2001", "watched": ""},
		{"title": "Local Hero (1983)", "year": "1983", "watched": "71"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

func TestOutlineSkipsNoise(t *testing.T) {
	out := Outline(grid())
	if strings.Contains(out, "generic") || !strings.Contains(out, `- link "Local Hero (1983)"`) || !strings.Contains(out, `progressbar = "71"`) {
		t.Fatalf("outline:\n%s", out)
	}
}
