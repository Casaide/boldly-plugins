// Command web is a Subroutine driver plugin for websites. It drives one real browser, keeps
// the person's own session in its profile, and reads and works pages through the
// accessibility tree: every element is named by its role and accessible name, the way a
// screen reader names it. On its own it is a remote control for any site; its real use is as
// the floor that learned app plugins (routines over these verbs) stand on.
//
//	go build -o ~/.local/share/subroutine/plugins/web .
//
// WEB_STATE is where the browser profile lives (default ~/.local/state/boldly/web),
// WEB_CHROME the browser to run, WEB_HEADED=1 shows its window.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"time"

	"github.com/casaide/subroutine/plugin"
	"github.com/chromedp/chromedp"
)

const manifest = `name: "web", version: "0.1.0"
summary: "Any website, read and worked through its accessibility tree"
_target: {
	role: string & !=""
	name?: string | *""
	contains?: bool | *false
	nth?: int & >=0 | *0
	within_role?: string | *""
	within_name?: string | *""
}
verbs: {
	"web.open": {title: "Open page", tier: "read", params: url: string & =~"^https?://"}
	"web.look": {title: "Look at page", tier: "read", params: {}}
	"web.read": {title: "Read", tier: "read", items: "items", params: _target}
	"web.wait": {title: "Wait for", tier: "read", params: {_target, seconds?: number & >0 & <=60 | *10}}
	"web.follow": {title: "Follow", tier: "read", params: _target}
	"web.fill": {title: "Type into", tier: "read", params: {_target, text: string}}
	"web.press": {title: "Press", tier: "act", params: _target}
	"web.records": {title: "Read records", tier: "read", items: "items", params: {
		within_role?: string | *"main"
		within_name?: string | *""
		start_role: string & !=""
		start_name?: string | *""
		fields: [string]: string & !=""
	}}
}
`

type params struct {
	Target
	URL        string            `json:"url"`
	StartRole  string            `json:"start_role"`
	StartName  string            `json:"start_name"`
	Fields     map[string]string `json:"fields"`
	Text       string            `json:"text"`
	Seconds    float64           `json:"seconds"`
	WithinRole string            `json:"within_role"`
	WithinName string            `json:"within_name"`
}

func parse(raw json.RawMessage) (params, error) {
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, err
	}
	if p.WithinRole != "" {
		p.Within = &Target{Role: p.WithinRole, Name: p.WithinName}
	}
	return p, nil
}

// page runs fn on the browser's page with the page's current tree.
func page(ctx context.Context, fn func(ctx context.Context, root *Node) (any, error)) (any, error) {
	tctx, done, err := tab(ctx)
	if err != nil {
		return nil, plugin.Away("no browser: " + err.Error())
	}
	defer done()
	root, err := tree(tctx)
	if err != nil {
		return nil, err
	}
	return fn(tctx, root)
}

func where(ctx context.Context) map[string]any {
	loc, _ := chromedp.Run(ctx, chromedp.Location())
	title, _ := chromedp.Run(ctx, chromedp.Title())
	return map[string]any{"url": loc, "title": title}
}

func open(ctx context.Context, raw json.RawMessage) (any, error) {
	p, err := parse(raw)
	if err != nil {
		return nil, err
	}
	if u, err := url.Parse(p.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("url %q is not a web address", p.URL)
	}
	return page(ctx, func(ctx context.Context, _ *Node) (any, error) {
		if err := chromedp.Do(ctx, chromedp.Navigate(p.URL)); err != nil {
			return nil, plugin.Away(err.Error())
		}
		settle(ctx)
		return where(ctx), nil
	})
}

func look(ctx context.Context, _ json.RawMessage) (any, error) {
	return page(ctx, func(ctx context.Context, root *Node) (any, error) {
		out := where(ctx)
		out["outline"] = Outline(root)
		return out, nil
	})
}

type item struct {
	Role  string   `json:"role"`
	Name  string   `json:"name"`
	Value string   `json:"value,omitempty"`
	Texts []string `json:"texts"`
}

func read(ctx context.Context, raw json.RawMessage) (any, error) {
	p, err := parse(raw)
	if err != nil {
		return nil, err
	}
	return page(ctx, func(ctx context.Context, root *Node) (any, error) {
		items := []item{}
		for _, n := range All(root, p.Target) {
			items = append(items, item{Role: n.Role, Name: n.Name, Value: n.Value, Texts: Texts(n)})
		}
		return map[string]any{"items": items, "count": len(items)}, nil
	})
}

func wait(ctx context.Context, raw json.RawMessage) (any, error) {
	p, err := parse(raw)
	if err != nil {
		return nil, err
	}
	if p.Seconds == 0 {
		p.Seconds = 10
	}
	tctx, done, err := tab(ctx)
	if err != nil {
		return nil, plugin.Away("no browser: " + err.Error())
	}
	defer done()
	deadline := time.Now().Add(time.Duration(p.Seconds * float64(time.Second)))
	for {
		root, err := tree(tctx)
		if err != nil {
			return nil, err
		}
		n, err := Find(root, p.Target)
		if err == nil {
			return item{Role: n.Role, Name: n.Name, Value: n.Value, Texts: Texts(n)}, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("waited %gs: %w", p.Seconds, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// links and tabs only go somewhere; anything else that can be pressed might do something.
var goesSomewhere = map[string]bool{"link": true, "tab": true}

func press(follow bool) plugin.Verb {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		p, err := parse(raw)
		if err != nil {
			return nil, err
		}
		if follow && !goesSomewhere[p.Role] {
			return nil, fmt.Errorf("web.follow only follows links and tabs; a %s might do something, so use web.press", p.Role)
		}
		return page(ctx, func(ctx context.Context, root *Node) (any, error) {
			n, err := Find(root, p.Target)
			if err != nil {
				return nil, err
			}
			if err := click(ctx, n); err != nil {
				return nil, err
			}
			settle(ctx)
			return where(ctx), nil
		})
	}
}

func fill(ctx context.Context, raw json.RawMessage) (any, error) {
	p, err := parse(raw)
	if err != nil {
		return nil, err
	}
	return page(ctx, func(ctx context.Context, root *Node) (any, error) {
		n, err := Find(root, p.Target)
		if err != nil {
			return nil, err
		}
		if err := typeInto(ctx, n, p.Text); err != nil {
			return nil, errors.New("could not type into " + n.Role + " " + n.Name + ": " + err.Error())
		}
		return map[string]any{"role": n.Role, "name": n.Name}, nil
	})
}

func records(ctx context.Context, raw json.RawMessage) (any, error) {
	p, err := parse(raw)
	if err != nil {
		return nil, err
	}
	if p.WithinRole == "" {
		p.WithinRole = "main"
	}
	return page(ctx, func(ctx context.Context, root *Node) (any, error) {
		scope, err := Find(root, Target{Role: p.WithinRole, Name: p.WithinName})
		if err != nil {
			return nil, err
		}
		items := Records(scope, Target{Role: p.StartRole, Name: p.StartName}, p.Fields)
		return map[string]any{"items": items, "count": len(items)}, nil
	})
}

var verbs = map[string]plugin.Verb{
	"web.records": records,
	"web.open":    open, "web.look": look, "web.read": read, "web.wait": wait,
	"web.follow": press(true), "web.press": press(false), "web.fill": fill,
}

func main() {
	os.Exit(plugin.Run(plugin.New([]byte(manifest), verbs), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
