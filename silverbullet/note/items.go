package note

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// bulletRe is a list line (-, * or +) that is not a task.
var bulletRe = regexp.MustCompile(`^(\s*)([-*+])\s+(.*)$`)

// Item is a list line of a page: a task or a plain bullet.
type Item struct {
	Line   int // 1-based
	Indent int
	Task   bool
	Done   bool
	Text   string
	Raw    string // the line as it is, without a trailing carriage return
}

// ErrChanged is a change to a line that is no longer what the caller read.
var ErrChanged = errors.New("the page changed since it was read")

// Items lists the task and bullet lines of a page outside code blocks, in page order.
func Items(content string) []Item {
	var out []Item
	inCode := false
	for i, line := range lines(content) {
		if fence.MatchString(line) {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if m := taskRe.FindStringSubmatch(line); m != nil {
			out = append(out, Item{Line: i + 1, Indent: indent, Task: true, Done: m[2] != " ", Text: strings.TrimSpace(m[3]), Raw: line})
		} else if m := bulletRe.FindStringSubmatch(line); m != nil && strings.TrimSpace(m[3]) != "" {
			out = append(out, Item{Line: i + 1, Indent: indent, Text: strings.TrimSpace(m[3]), Raw: line})
		}
	}
	return out
}

// Edit is one change to an item: its text, its tick, taking it out, or moving it one item
// up (-1) or down (+1) among items of the same depth, with the lines nested under it.
type Edit struct {
	Text   *string
	Done   *bool
	Delete bool
	Move   int
}

// Change applies e to the item on line, if that line is still was; otherwise ErrChanged.
func Change(content string, line int, was string, e Edit) (string, error) {
	ls := strings.Split(content, "\n")
	if line < 1 || line > len(ls) || strings.TrimSuffix(ls[line-1], "\r") != was {
		return "", ErrChanged
	}
	items := Items(content)
	at := -1
	for i, it := range items {
		if it.Line == line {
			at = i
		}
	}
	if at < 0 {
		return "", fmt.Errorf("line %d is not a list item", line)
	}
	it := items[at]
	cr := strings.HasSuffix(ls[line-1], "\r")
	switch {
	case e.Delete:
		ls = append(ls[:line-1], ls[line:]...)
	case e.Move != 0:
		return move(ls, items, at, e.Move)
	default:
		if it.Task {
			m := taskRe.FindStringSubmatch(it.Raw)
			mark, rest := m[2], m[3]
			if e.Done != nil {
				mark = map[bool]string{true: "x", false: " "}[*e.Done]
			}
			if e.Text != nil {
				rest = oneLine(*e.Text)
			}
			ls[line-1] = strings.TrimRight(m[1]+mark+"] "+rest, " ")
		} else {
			if e.Done != nil {
				return "", fmt.Errorf("line %d is a bullet, not a task", line)
			}
			m := bulletRe.FindStringSubmatch(it.Raw)
			if e.Text != nil {
				ls[line-1] = m[1] + m[2] + " " + oneLine(*e.Text)
			}
		}
		if cr {
			ls[line-1] += "\r"
		}
	}
	return strings.Join(ls, "\n"), nil
}

// block is the lines of an item with the items nested under it: [start, end) as 0-based.
func block(items []Item, i int) (int, int) {
	end := items[i].Line
	for j := i + 1; j < len(items) && items[j].Indent > items[i].Indent; j++ {
		end = items[j].Line
	}
	return items[i].Line - 1, end
}

func move(ls []string, items []Item, at, dir int) (string, error) {
	j := at + dir
	for j >= 0 && j < len(items) && items[j].Indent > items[at].Indent {
		j += dir
	}
	if j < 0 || j >= len(items) || items[j].Indent != items[at].Indent {
		return "", fmt.Errorf("nothing to move past")
	}
	a, b := at, j
	if dir < 0 {
		a, b = j, at
	}
	as, ae := block(items, a)
	bs, be := block(items, b)
	if ae != bs {
		return "", fmt.Errorf("the items are not next to each other")
	}
	out := append([]string{}, ls[:as]...)
	out = append(out, ls[bs:be]...)
	out = append(out, ls[as:ae]...)
	out = append(out, ls[be:]...)
	return strings.Join(out, "\n"), nil
}

// AddItem adds a task (or a plain bullet) after the last item of the page, or at the end
// when it has none.
func AddItem(content, text string, bullet bool) string {
	items := Items(content)
	marker := "-" // the list's own marker, from its last top-level item
	for i := len(items) - 1; i >= 0; i-- {
		if items[i].Indent == items[0].Indent {
			if m := strings.TrimLeft(items[i].Raw, " \t")[:1]; strings.Contains("-*+", m) {
				marker = m
			}
			break
		}
	}
	line := marker + " [ ] " + oneLine(text)
	if bullet {
		line = marker + " " + oneLine(text)
	}
	if len(items) == 0 {
		return Append(content, line)
	}
	ls := strings.Split(content, "\n")
	_, end := block(items, len(items)-1)
	for i := len(items) - 1; i >= 0; i-- { // the end of the last top-level block
		if items[i].Indent == items[0].Indent {
			_, end = block(items, i)
			break
		}
	}
	out := append([]string{}, ls[:end]...)
	out = append(out, line)
	return strings.Join(append(out, ls[end:]...), "\n")
}

// oneLine keeps an item on its line.
func oneLine(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s))
}
