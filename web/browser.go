package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/chromedp/cdproto/accessibility"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/dom"
	"github.com/chromedp/cdproto/input"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"
)

// The plugin runs once per call, but a person's session (sign-ins, the page they are on)
// has to outlive it. So the first call starts one Chrome with its own profile under the
// state folder, and every call after attaches to it over the DevTools protocol.

func stateDir() string {
	if d := os.Getenv("WEB_STATE"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_STATE_HOME"); d != "" {
		return filepath.Join(d, "boldly", "web")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "boldly", "web")
}

func chromePath() string {
	if p := os.Getenv("WEB_CHROME"); p != "" {
		return p
	}
	for _, p := range []string{"chromium", "chromium-browser", "google-chrome", "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/opt/pw-browsers/chromium"} {
		if q, err := exec.LookPath(p); err == nil {
			return q
		}
	}
	return "chromium"
}

// devtools is the browser's DevTools address, starting Chrome if none is running.
func devtools(ctx context.Context) (string, error) {
	profile := filepath.Join(stateDir(), "profile")
	port := filepath.Join(profile, "DevToolsActivePort")
	if ws, err := readPort(port); err == nil && alive(ctx, ws) {
		return ws, nil
	}
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return "", err
	}
	os.Remove(port)
	args := []string{"--remote-debugging-port=0", "--remote-debugging-address=127.0.0.1", "--user-data-dir=" + profile,
		"--no-first-run", "--no-default-browser-check", "--window-size=1280,900"}
	if os.Getenv("WEB_HEADED") == "" {
		args = append(args, "--headless=new")
	}
	if os.Getuid() == 0 {
		args = append(args, "--no-sandbox")
	}
	cmd := exec.Command(chromePath(), append(args, "about:blank")...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // outlives this call
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("starting chrome: %w", err)
	}
	go cmd.Wait()
	for range 100 {
		if ws, err := readPort(port); err == nil {
			return ws, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return "", errors.New("chrome did not start")
}

func readPort(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) < 2 {
		return "", errors.New("partial DevToolsActivePort")
	}
	return "ws://127.0.0.1:" + lines[0] + lines[1], nil
}

func alive(ctx context.Context, ws string) bool {
	a, cancel := remote.NewAllocator(ctx, ws)
	defer cancel()
	b, cancelB := chromedp.NewContext(a)
	defer cancelB()
	_, err := chromedp.Targets(b)
	return err == nil
}

// tab attaches to the browser's page, so every call works on the same page, and leaves it
// open for the next call. The page is remembered by id, because a browser restored after a
// restart can hold more than one.
func tab(ctx context.Context) (context.Context, func(), error) {
	ws, err := devtools(ctx)
	if err != nil {
		return nil, nil, err
	}
	alloc, cancelA := remote.NewAllocator(ctx, ws)
	b, cancelB := chromedp.NewContext(alloc)
	ts, err := chromedp.Targets(b)
	if err != nil {
		cancelB()
		cancelA()
		return nil, nil, err
	}
	mark := filepath.Join(stateDir(), "page")
	kept, _ := os.ReadFile(mark)
	var id target.ID
	for _, t := range ts {
		if t.Type == "page" && (id == "" || string(t.TargetID) == string(kept)) {
			id = t.TargetID
		}
	}
	opts := []chromedp.ContextOption{chromedp.WithDetachOnCancel()}
	if id != "" {
		opts = append(opts, chromedp.WithTargetID(id))
	}
	p, cancelP := chromedp.NewContext(b, opts...)
	if _, err := chromedp.Run(p, chromedp.Location()); err != nil {
		cancelP()
		cancelB()
		cancelA()
		return nil, nil, err
	}
	if t := chromedp.FromContext(p).Target; t != nil {
		os.WriteFile(mark, []byte(t.TargetID), 0o600)
	}
	return p, func() { cancelP(); cancelB(); cancelA() }, nil
}

func text(v *accessibility.Value) string {
	if v == nil || len(v.Value) == 0 {
		return ""
	}
	var x any
	if err := json.Unmarshal([]byte(v.Value), &x); err != nil {
		return ""
	}
	if s, ok := x.(string); ok {
		return clean(s)
	}
	return clean(fmt.Sprint(x))
}

// tree is the page's accessibility tree, ignored nodes dropped and their children kept.
func tree(ctx context.Context) (*Node, error) {
	res, err := chromedp.Run(ctx, func(ctx context.Context, t *chromedp.Target) (accessibility.GetFullAXTreeResult, error) {
		return cdp.Call(ctx, t, accessibility.GetFullAXTree, accessibility.GetFullAXTreeParams{})
	})
	if err != nil {
		return nil, err
	}
	raw := res.Nodes
	byID := map[accessibility.NodeID]*accessibility.Node{}
	for _, n := range raw {
		byID[n.NodeID] = n
	}
	var build func(n *accessibility.Node) []*Node
	build = func(n *accessibility.Node) []*Node {
		var kids []*Node
		for _, c := range n.ChildIDs {
			if cn, ok := byID[c]; ok {
				kids = append(kids, build(cn)...)
			}
		}
		if n.Ignored {
			return kids
		}
		return []*Node{{ID: string(n.NodeID), Role: text(n.Role), Name: text(n.Name), Value: text(n.Value), Children: kids, Backend: int64(n.BackendDOMNodeID)}}
	}
	if len(raw) == 0 {
		return &Node{Role: "RootWebArea"}, nil
	}
	nodes := build(raw[0])
	if len(nodes) == 1 {
		return nodes[0], nil
	}
	return &Node{Role: "RootWebArea", Children: nodes}, nil
}

// click presses n the way a person would: scrolled into view, a mouse press at its middle.
func click(ctx context.Context, n *Node) error {
	return chromedp.Do(ctx, func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		id := cdp.BackendNodeID(n.Backend)
		if _, err := cdp.Call(ctx, t, dom.ScrollIntoViewIfNeeded, dom.ScrollIntoViewIfNeededParams{BackendNodeID: id}); err != nil {
			return chromedp.Void{}, err
		}
		box, err := cdp.Call(ctx, t, dom.GetBoxModel, dom.GetBoxModelParams{BackendNodeID: id})
		if err != nil || box.Model == nil {
			return chromedp.Void{}, fmt.Errorf("%s %q has no box on screen: %v", n.Role, n.Name, err)
		}
		q := box.Model.Content
		x, y := (q[0]+q[2]+q[4]+q[6])/4, (q[1]+q[3]+q[5]+q[7])/4
		for _, kind := range []input.DispatchMouseEventType{input.DispatchMouseEventTypeMousePressed, input.DispatchMouseEventTypeMouseReleased} {
			if _, err := cdp.Call(ctx, t, input.DispatchMouseEvent, input.DispatchMouseEventParams{Type: kind, X: x, Y: y, Button: input.MouseButtonLeft, ClickCount: 1}); err != nil {
				return chromedp.Void{}, err
			}
		}
		return chromedp.Void{}, nil
	})
}

// typeInto replaces what n holds with text, as typing would.
func typeInto(ctx context.Context, n *Node, s string) error {
	return chromedp.Do(ctx, func(ctx context.Context, t *chromedp.Target) (chromedp.Void, error) {
		if _, err := cdp.Call(ctx, t, dom.Focus, dom.FocusParams{BackendNodeID: cdp.BackendNodeID(n.Backend)}); err != nil {
			return chromedp.Void{}, err
		}
		if _, err := cdp.Call(ctx, t, input.DispatchKeyEvent, input.DispatchKeyEventParams{Type: input.DispatchKeyEventTypeRawKeyDown, Commands: []string{"selectAll"}}); err != nil {
			return chromedp.Void{}, err
		}
		_, err := cdp.Call(ctx, t, input.InsertText, input.InsertTextParams{Text: s})
		return chromedp.Void{}, err
	})
}

// settle gives a page a moment to react to a press before the next look.
func settle(ctx context.Context) {
	time.Sleep(250 * time.Millisecond)
	for range 40 {
		if state, err := chromedp.Run(ctx, chromedp.Evaluate[string](`document.readyState`)); err == nil && state == "complete" {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
