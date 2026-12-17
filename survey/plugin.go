// Package survey finds what a machine can do: what it is, the servers running on it, the
// tools on its path and its apps, and the machines it can reach on the tailnet. Every
// server it finds is asked what it is, and when a plugin can use it survey says which one,
// with the address to give it. It only reads, and only scans this machine and its tailnet.
//
// It also offers any tool on the path as a verb (tool.read, tool.run), so a routine can be
// built on a tool no plugin knows yet: a rough copy until someone writes the plugin.
package survey

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"

	"github.com/casaide/subroutine/plugin"
)

//go:embed manifest.cue
var manifest string

//go:embed routines/*.cue
var routines embed.FS

// Routines are the routines survey brings, one .cue file each.
func Routines() fs.FS {
	sub, _ := fs.Sub(routines, "routines")
	return sub
}

// Config is where to look for routines that use tools, so tool.list can say a tool is used.
type Config struct {
	Routines []string `json:"routines"`
}

// Manifest is survey's manifest with the routines it brings.
func Manifest() []byte {
	var b strings.Builder
	b.WriteString(manifest)
	names, _ := fs.Glob(Routines(), "*.cue")
	for _, n := range names {
		src, _ := fs.ReadFile(Routines(), n)
		fmt.Fprintf(&b, "routines: %q: {\n%s\n}\n", strings.TrimSuffix(n, ".cue"), src)
	}
	return []byte(b.String())
}

// New is the plugin.
func New(cfg Config) plugin.Func {
	return plugin.New(Manifest(), map[string]plugin.Verb{
		"survey.check": func(ctx context.Context, _ json.RawMessage) (any, error) {
			return map[string]any{"detail": "this machine"}, nil
		},
		"machine.look": func(ctx context.Context, _ json.RawMessage) (any, error) {
			return Look(ctx), nil
		},
		"tool.list": func(ctx context.Context, raw json.RawMessage) (any, error) {
			var p struct{ All bool }
			json.Unmarshal(raw, &p)
			tools := FindTools(ctx, p.All, UsedBy(cfg.Routines, Routines()))
			return map[string]any{"tools": nonNil(tools)}, nil
		},
		"server.list": func(ctx context.Context, _ json.RawMessage) (any, error) {
			return map[string]any{"servers": nonNil(Servers(ctx))}, nil
		},
		"app.list": func(ctx context.Context, _ json.RawMessage) (any, error) {
			return map[string]any{"apps": nonNil(Apps(ctx))}, nil
		},
		"peer.list": func(ctx context.Context, _ json.RawMessage) (any, error) {
			ps, err := Peers(ctx)
			if err != nil {
				return map[string]any{"peers": []Peer{}}, nil
			}
			return map[string]any{"peers": ps}, nil
		},
		"peer.scan": func(ctx context.Context, raw json.RawMessage) (any, error) {
			var p struct {
				Host string
				Deep bool
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, err
			}
			s, how, err := Scan(ctx, p.Host, p.Deep)
			if err != nil {
				return nil, err
			}
			return map[string]any{"servers": nonNil(s), "how": how}, nil
		},
		"tool.read": func(ctx context.Context, raw json.RawMessage) (any, error) {
			return runVerb(ctx, raw, true)
		},
		"tool.run": func(ctx context.Context, raw json.RawMessage) (any, error) {
			return runVerb(ctx, raw, false)
		},
	})
}

func runVerb(ctx context.Context, raw json.RawMessage, readOnly bool) (any, error) {
	var p RunParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	return RunTool(ctx, p, readOnly)
}

func nonNil[T any](xs []T) []T {
	if xs == nil {
		return []T{}
	}
	return xs
}
