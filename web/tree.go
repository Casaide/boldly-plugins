package main

import (
	"fmt"
	"strings"
)

// Node is one element as assistive technology sees it: its role, its accessible name, and
// what it holds. Driving a page by role and name, never by CSS or coordinates, is what lets a
// learned recipe survive a redesign that keeps the page's meaning.
type Node struct {
	ID       string  `json:"-"`
	Role     string  `json:"role"`
	Name     string  `json:"name,omitempty"`
	Value    string  `json:"value,omitempty"`
	Children []*Node `json:"-"`
	Backend  int64   `json:"-"`
}

// Target names an element: a role, its name (exact unless Contains), which one when several
// match (Nth, from 0), and optionally the element it must be inside.
type Target struct {
	Role     string  `json:"role"`
	Name     string  `json:"name"`
	Contains bool    `json:"contains"`
	Nth      int     `json:"nth"`
	Within   *Target `json:"within"`
}

// noise are roles that carry no meaning of their own; their children are kept.
var noise = map[string]bool{"generic": true, "none": true, "InlineTextBox": true, "LineBreak": true, "": true}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

// matches reports whether n is what t names (ignoring Nth and Within).
func (t Target) matches(n *Node) bool {
	if !strings.EqualFold(n.Role, t.Role) {
		return false
	}
	if t.Name == "" {
		return true
	}
	if t.Contains {
		return strings.Contains(strings.ToLower(n.Name), strings.ToLower(clean(t.Name)))
	}
	return n.Name == clean(t.Name)
}

// All is every node under root that t names, in document order, scoped by t.Within.
func All(root *Node, t Target) []*Node {
	scope := root
	if t.Within != nil {
		w, err := Find(root, *t.Within)
		if err != nil {
			return nil
		}
		scope = w
	}
	var out []*Node
	var walk func(*Node)
	walk = func(n *Node) {
		if t.matches(n) {
			out = append(out, n)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(scope)
	return out
}

// Find is the one node t names, or an error that says what was there instead.
func Find(root *Node, t Target) (*Node, error) {
	all := All(root, t)
	if t.Nth < len(all) {
		return all[t.Nth], nil
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no %s %q on the page", t.Role, t.Name)
	}
	return nil, fmt.Errorf("only %d %s %q on the page, not %d", len(all), t.Role, t.Name, t.Nth+1)
}

// Texts is the visible text inside n, in order, without repeats of n's own name.
func Texts(n *Node) []string {
	var out []string
	var walk func(*Node)
	walk = func(c *Node) {
		if c.Role == "StaticText" && c.Name != "" && c.Name != n.Name {
			out = append(out, c.Name)
		}
		for _, k := range c.Children {
			walk(k)
		}
	}
	for _, c := range n.Children {
		walk(c)
	}
	return out
}

// Outline is the tree as indented "- role "name"" lines, the way Claude reads a page while
// learning it. Text that only repeats its parent's name is left out.
func Outline(root *Node) string {
	var b strings.Builder
	var walk func(n *Node, parent string, depth int)
	walk = func(n *Node, parent string, depth int) {
		show := !noise[n.Role] && !(n.Role == "StaticText" && n.Name == parent)
		if show {
			b.WriteString(strings.Repeat("  ", depth))
			b.WriteString("- " + n.Role)
			if n.Name != "" {
				fmt.Fprintf(&b, " %q", n.Name)
			}
			if n.Value != "" {
				fmt.Fprintf(&b, " = %q", n.Value)
			}
			b.WriteByte('\n')
			depth++
		}
		name := parent
		if n.Name != "" {
			name = n.Name
		}
		for _, c := range n.Children {
			walk(c, name, depth)
		}
	}
	walk(root, "", 0)
	return b.String()
}

// Records reads a run of repeated things (cards in a grid, rows in a feed) from a page that
// lays them out flat, which is most of the web: every node whose role is start opens a new
// record, and each field is the first node of its role before the next start. A field's
// value is the node's name, else its value; a field with no such node is "", so every
// record has the same fields.
func Records(scope *Node, start Target, fields map[string]string) []map[string]string {
	var flat []*Node
	var walk func(n *Node, parent string)
	walk = func(n *Node, parent string) {
		if !noise[n.Role] && !(n.Role == "StaticText" && n.Name == parent) {
			flat = append(flat, n)
		}
		if n.Name != "" {
			parent = n.Name
		}
		for _, c := range n.Children {
			walk(c, parent)
		}
	}
	for _, c := range scope.Children {
		walk(c, "")
	}
	out := []map[string]string{}
	var cur map[string]string
	for _, n := range flat {
		if start.matches(n) {
			cur = map[string]string{}
			for field := range fields {
				cur[field] = ""
			}
			out = append(out, cur)
			continue
		}
		if cur == nil {
			continue
		}
		for field, role := range fields {
			if cur[field] != "" || !strings.EqualFold(n.Role, role) {
				continue
			}
			if v := n.Name; v != "" {
				cur[field] = v
			} else if n.Value != "" {
				cur[field] = n.Value
			}
		}
	}
	return out
}
