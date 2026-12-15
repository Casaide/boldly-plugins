// Package note parses SilverBullet-flavoured Markdown: frontmatter, tags and tasks.
package note

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

var (
	// A list item (-, *, + or 1. / 1)), optionally quoted, with a checkbox; the text is optional.
	taskRe = regexp.MustCompile(`^(\s*(?:>\s*)*(?:[-*+]|\d+[.)])\s+\[)([ xX])\](?:\s+(.*))?$`)
	tagRe  = regexp.MustCompile(`(?:^|\s)#([\p{L}\p{N}_/-]+)`)
	attrRe = regexp.MustCompile(`\[([a-zA-Z][a-zA-Z0-9_-]*):\s*([^\]]*)\]`)
	dueRe  = regexp.MustCompile(`\[due:\s*(\d{4}-\d{2}-\d{2})\]|📅\s*(\d{4}-\d{2}-\d{2})`)
	fence  = regexp.MustCompile("^\\s*(```|~~~)")
)

// Page is a parsed Markdown page.
type Page struct {
	Name        string
	Frontmatter map[string]any
	Tags        []string // frontmatter tags without '#'
	Hint        string   // frontmatter "panel:" value
	Body        string   // content without frontmatter
}

// Task is one checkbox line.
type Task struct {
	Line int // 1-based
	Text string
	Done bool
	Tags []string // the task's own tags and the page's, without '#'
	Due  string   // YYYY-MM-DD
	// Attrs are its [key: value] attributes, SilverBullet's own syntax: [media: 8f3a].
	Attrs map[string]string
}

// Parse splits a page into frontmatter and body.
func Parse(name, content string) Page {
	p := Page{Name: name, Body: content}
	rest, ok := strings.CutPrefix(strings.ReplaceAll(content, "\r\n", "\n"), "---\n")
	if !ok {
		return p
	}
	head, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return p
	}
	p.Frontmatter = frontmatter(head)
	p.Body = body
	p.Tags = tags(p.Frontmatter["tags"])
	if hint, ok := p.Frontmatter["panel"].(string); ok {
		p.Hint = hint
	}
	return p
}

// frontmatter reads flat YAML: scalars, [inline, lists] and "- item" lists.
func frontmatter(head string) map[string]any {
	fm := map[string]any{}
	var last string
	for _, line := range strings.Split(head, "\n") {
		if item, ok := strings.CutPrefix(strings.TrimSpace(line), "- "); ok && last != "" {
			list, _ := fm[last].([]any)
			fm[last] = append(list, unquote(item))
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		last = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch {
		case value == "":
			fm[last] = []any{}
		case strings.HasPrefix(value, "[") && strings.HasSuffix(value, "]"):
			list := []any{}
			for _, v := range strings.Split(value[1:len(value)-1], ",") {
				list = append(list, unquote(v))
			}
			fm[last] = list
		default:
			fm[last] = unquote(value)
		}
	}
	return fm
}

func unquote(s string) string {
	return strings.Trim(strings.TrimSpace(s), `"'`)
}

func tags(v any) []string {
	var raw []string
	switch v := v.(type) {
	case string:
		raw = strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' })
	case []any:
		for _, t := range v {
			raw = append(raw, fmt.Sprint(t))
		}
	}
	var out []string
	for _, t := range raw {
		out = append(out, strings.TrimPrefix(t, "#"))
	}
	return out
}

// lines splits content into lines without trailing carriage returns.
func lines(content string) []string {
	ls := strings.Split(content, "\n")
	for i, l := range ls {
		ls[i] = strings.TrimSuffix(l, "\r")
	}
	return ls
}

// Tasks lists the checkbox lines of a page outside code blocks. "[x]" and "[X]"
// are done, "[ ]" is open. Tasks inherit the page's tags.
func Tasks(p Page, content string) []Task {
	var out []Task
	inCode := false
	for i, line := range lines(content) {
		if fence.MatchString(line) {
			inCode = !inCode
			continue
		}
		m := taskRe.FindStringSubmatch(line)
		if inCode || m == nil {
			continue
		}
		t := Task{Line: i + 1, Text: strings.TrimSpace(m[3]), Done: m[2] != " ", Tags: slices.Clone(p.Tags)}
		for _, tm := range tagRe.FindAllStringSubmatch(m[3], -1) {
			if !slices.Contains(t.Tags, tm[1]) {
				t.Tags = append(t.Tags, tm[1])
			}
		}
		for _, am := range attrRe.FindAllStringSubmatch(m[3], -1) {
			if t.Attrs == nil {
				t.Attrs = map[string]string{}
			}
			t.Attrs[am[1]] = strings.TrimSpace(am[2])
		}
		if d := dueRe.FindStringSubmatch(m[3]); d != nil {
			t.Due = d[1] + d[2]
		}
		out = append(out, t)
	}
	return out
}

// SetTask rewrites the task on a 1-based line: done sets the checkbox, text replaces the text.
// Nil leaves either as it is.
func SetTask(content string, line int, done *bool, text *string) (string, error) {
	ls := strings.Split(content, "\n")
	if line < 1 || line > len(ls) {
		return "", fmt.Errorf("line %d is not a task", line)
	}
	cr := strings.HasSuffix(ls[line-1], "\r")
	m := taskRe.FindStringSubmatch(strings.TrimSuffix(ls[line-1], "\r"))
	if m == nil {
		return "", fmt.Errorf("line %d is not a task", line)
	}
	mark, rest := m[2], m[3]
	if done != nil {
		mark = map[bool]string{true: "x", false: " "}[*done]
	}
	if text != nil {
		rest = *text
	}
	ls[line-1] = strings.TrimRight(m[1]+mark+"] "+rest, " ")
	if cr {
		ls[line-1] += "\r"
	}
	return strings.Join(ls, "\n"), nil
}

// TaskLine renders a new open task with its tags, due date and attributes, by name.
func TaskLine(text string, tags []string, due string, attrs map[string]string) string {
	line := "- [ ] " + text
	for _, t := range tags {
		line += " #" + t
	}
	if due != "" {
		line += " [due: " + due + "]"
	}
	for _, k := range slices.Sorted(maps.Keys(attrs)) {
		line += " [" + k + ": " + attrs[k] + "]"
	}
	return line
}

// Append adds a block of text at the end of a page.
func Append(content, text string) string {
	if content != "" && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return content + text + "\n"
}

// listLine is a line of a list: a bullet, a number or a checkbox, optionally quoted.
var listLine = regexp.MustCompile(`^\s*(?:>\s*)*(?:[-*+]|\d+[.)])\s`)

// Shape says what a page is, by its body: "list" when its lines are a list (a heading or two
// and a line of intro allowed, and an empty page, as a new list starts), "page" when it is
// prose, tables or anything else.
func Shape(body string) string {
	items, other := 0, 0
	inFence := false
	for _, line := range strings.Split(body, "\n") {
		if fence.MatchString(line) {
			inFence = !inFence
			other++
			continue
		}
		t := strings.TrimSpace(line)
		switch {
		case inFence:
		case t == "" || strings.HasPrefix(t, "#"):
		case listLine.MatchString(line):
			items++
		default:
			other++
		}
	}
	if other*4 <= items || other <= 1 && items >= other {
		return "list"
	}
	return "page"
}
