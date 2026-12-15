package note

import "testing"

func TestShape(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{"# Christmas\n\n", "list"},
		{"", "list"},
		{"# Shopping\n\n- [ ] milk\n- eggs\n* bread\n1. jam\n", "list"},
		{"# Archive TODO\n\nIn priority order.\n\n- [ ] a\n- [ ] b\n- [x] c\n  - note\n", "list"},
		{"# How it works\n\nThe house computer is old.\n\nIt sits in the hall.\n\n- one\n", "page"},
		{"| a | b |\n|---|---|\n| 1 | 2 |\n| 3 | 4 |\n", "page"},
		{"```\n- not a list\n- inside code\n```\n", "page"},
	} {
		if got := Shape(c.body); got != c.want {
			t.Errorf("Shape(%q) = %q, want %q", c.body, got, c.want)
		}
	}
}
