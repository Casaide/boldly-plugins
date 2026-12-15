package note

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestFrontmatter(t *testing.T) {
	p := Parse("Watchlist", "---\ntags: [media, \"family\"]\npanel: note\nowners:\n  - ana\n  - yana\n---\n# Body\n")
	want := map[string]any{"tags": []any{"media", "family"}, "panel": "note", "owners": []any{"ana", "yana"}}
	if !reflect.DeepEqual(p.Frontmatter, want) {
		t.Errorf("frontmatter = %#v", p.Frontmatter)
	}
	if p.Hint != "note" || !reflect.DeepEqual(p.Tags, []string{"media", "family"}) || p.Body != "# Body\n" {
		t.Errorf("page = %+v", p)
	}
}

func TestNoFrontmatter(t *testing.T) {
	if p := Parse("x", "# Hi\n"); p.Frontmatter != nil || p.Body != "# Hi\n" {
		t.Errorf("page = %+v", p)
	}
}

func TestTasks(t *testing.T) {
	content := "# Jobs\n- [ ] Paint fence #garden 📅 2026-12-14\n  * [X] Buy paint\nnot - [ ] a task\n"
	tasks := Tasks(Parse("Jobs", content), content)
	if len(tasks) != 2 {
		t.Fatalf("tasks = %+v", tasks)
	}
	if tasks[0].Line != 2 || tasks[0].Done || tasks[0].Due != "2026-12-14" || tasks[0].Tags[0] != "garden" {
		t.Errorf("first = %+v", tasks[0])
	}
	if !tasks[1].Done || tasks[1].Line != 3 {
		t.Errorf("second = %+v", tasks[1])
	}
}

// Done marks in every list style SilverBullet renders as a task, and lines that are not tasks.
func TestTaskStates(t *testing.T) {
	content := "- [x] lower\n" +
		"- [X] upper\n" +
		"- [ ] open\n" +
		"* [x] star\n" +
		"+ [x] plus\n" +
		"1. [x] ordered\n" +
		"2) [ ] ordered paren\n" +
		"    - [x] nested\n" +
		"> - [x] quoted\n" +
		"- [x]\n" +
		"- [x] windows line\r\n" +
		"-[x] no space\n" +
		"- [xx] two marks\n" +
		"- [-] cancelled\n" +
		"[x] no bullet\n" +
		"```\n- [ ] in a code block\n```\n" +
		"~~~md\n- [x] in a tilde block\n~~~\n" +
		"- [ ] after the blocks\n"
	var got []string
	for _, task := range Tasks(Parse("States", content), content) {
		mark := "open"
		if task.Done {
			mark = "done"
		}
		got = append(got, mark+":"+task.Text)
	}
	want := []string{
		"done:lower", "done:upper", "open:open", "done:star", "done:plus", "done:ordered", "open:ordered paren",
		"done:nested", "done:quoted", "done:", "done:windows line", "open:after the blocks",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tasks\n got %q\nwant %q", got, want)
	}
}

func TestSetTask(t *testing.T) {
	yes, no, text := true, false, "Bleed all radiators"
	out, err := SetTask("a\n- [ ] b\n1. [X] c\r\n", 2, &yes, nil)
	if err != nil || out != "a\n- [x] b\n1. [X] c\r\n" {
		t.Errorf("done: %q %v", out, err)
	}
	out, _ = SetTask(out, 3, &no, &text)
	if out != "a\n- [x] b\n1. [ ] Bleed all radiators\r\n" {
		t.Errorf("undone and renamed: %q", out)
	}
	if _, err := SetTask("a", 1, &yes, nil); err == nil {
		t.Error("setting a non-task should fail")
	}
}

// A task's [key: value] attributes, SilverBullet's own syntax, are its attrs.
func TestTaskAttrs(t *testing.T) {
	line := TaskLine("Dune (2021)", nil, "", map[string]string{"media": "8f3a", "by": "ana"})
	if line != "- [ ] Dune (2021) [by: ana] [media: 8f3a]" {
		t.Fatalf("line %q", line)
	}
	tasks := Tasks(Parse("W", line), line)
	if len(tasks) != 1 || tasks[0].Attrs["media"] != "8f3a" || tasks[0].Attrs["by"] != "ana" {
		t.Fatalf("tasks %+v", tasks)
	}
}

func TestTaskLine(t *testing.T) {
	if got := TaskLine("Bleed radiators", []string{"house", "winter"}, "2026-12-12", nil); got != "- [ ] Bleed radiators #house #winter [due: 2026-12-12]" {
		t.Errorf("line = %q", got)
	}
}

func TestItems(t *testing.T) {
	page := "# Christmas\n\nIntro text.\n\n- [ ] Socks for Dad\n- [x] Book for Mum\n- Wrapping paper\n  - [ ] nested tape\n\n```\n- [ ] not an item\n```\n- last bullet"
	items := Items(page)
	var got []string
	for _, it := range items {
		got = append(got, fmt.Sprintf("%d %v %v %s", it.Line, it.Task, it.Done, it.Text))
	}
	want := []string{"5 true false Socks for Dad", "6 true true Book for Mum", "7 false false Wrapping paper", "8 true false nested tape", "13 false false last bullet"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("items:\n%s", strings.Join(got, "\n"))
	}

	// Each change names the line as read, and is refused when it is not so any more.
	yes := true
	out, err := Change(page, 5, "- [ ] Socks for Dad", Edit{Done: &yes})
	if err != nil || !strings.Contains(out, "- [x] Socks for Dad") {
		t.Fatalf("tick: %v\n%s", err, out)
	}
	if _, err := Change(page, 5, "- [ ] Socks for Mum", Edit{Done: &yes}); !errors.Is(err, ErrChanged) {
		t.Errorf("stale tick = %v", err)
	}
	text := "Wool socks for Dad"
	out, _ = Change(page, 5, "- [ ] Socks for Dad", Edit{Text: &text})
	if !strings.Contains(out, "- [ ] Wool socks for Dad\n") {
		t.Errorf("edit task:\n%s", out)
	}
	text = "Gift wrap"
	out, _ = Change(page, 7, "- Wrapping paper", Edit{Text: &text})
	if !strings.Contains(out, "\n- Gift wrap\n") {
		t.Errorf("edit bullet:\n%s", out)
	}
	out, _ = Change(page, 6, "- [x] Book for Mum", Edit{Delete: true})
	if strings.Contains(out, "Book for Mum") || !strings.Contains(out, "- [ ] Socks for Dad\n- Wrapping paper") {
		t.Errorf("delete:\n%s", out)
	}
	out, _ = Change(page, 6, "- [x] Book for Mum", Edit{Move: -1})
	if !strings.Contains(out, "- [x] Book for Mum\n- [ ] Socks for Dad\n") {
		t.Errorf("move up:\n%s", out)
	}
	if _, err := Change(page, 5, "- [ ] Socks for Dad", Edit{Move: -1}); err == nil {
		t.Error("moved the first item up")
	}
	// Down past a nested item moves over the whole next item.
	out, _ = Change(page, 6, "- [x] Book for Mum", Edit{Move: 1})
	if !strings.Contains(out, "- [ ] Socks for Dad\n- Wrapping paper\n  - [ ] nested tape\n- [x] Book for Mum\n") {
		t.Errorf("move down:\n%s", out)
	}
	if got := AddItem("# Christmas\n\n- [ ] Socks\n\nNotes after.", "Scarf", false); got != "# Christmas\n\n- [ ] Socks\n- [ ] Scarf\n\nNotes after." {
		t.Errorf("add after the last item: %q", got)
	}
	if got := AddItem("# Christmas\n", "Scarf", true); got != "# Christmas\n- Scarf\n" {
		t.Errorf("add to an empty list: %q", got)
	}
}

// Each line keeps its own marker and indent: "* [ ]", "+ [ ]" and "*" bullets too, and a
// new item takes the marker of the list's last one.
func TestItemMarkers(t *testing.T) {
	page := "# Christmas\n* [ ] Socks\n  + [x] Gloves\n* Ribbon\n"
	if n := len(Items(page)); n != 3 {
		t.Fatalf("items = %d", n)
	}
	yes, text := true, "Wool socks"
	out, _ := Change(page, 2, "* [ ] Socks", Edit{Done: &yes, Text: &text})
	if !strings.Contains(out, "\n* [x] Wool socks\n") {
		t.Errorf("tick and edit: %q", out)
	}
	no := false
	out, _ = Change(page, 3, "  + [x] Gloves", Edit{Done: &no})
	if !strings.Contains(out, "\n  + [ ] Gloves\n") {
		t.Errorf("untick nested: %q", out)
	}
	text = "Red ribbon"
	out, _ = Change(page, 4, "* Ribbon", Edit{Text: &text})
	if !strings.Contains(out, "\n* Red ribbon\n") {
		t.Errorf("bullet: %q", out)
	}
	if got := AddItem("# Christmas\n* [ ] Socks\n", "Scarf", false); got != "# Christmas\n* [ ] Socks\n* [ ] Scarf\n" {
		t.Errorf("add: %q", got)
	}
	if got := AddItem("# C\n+ Tape\n", "Bows", true); got != "# C\n+ Tape\n+ Bows\n" {
		t.Errorf("add bullet: %q", got)
	}
}
