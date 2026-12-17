package survey

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Run is what a tool printed, as lines, and as records when a pattern was given.
type Run struct {
	Tool  string           `json:"tool"`
	Code  int              `json:"code"`
	Out   string           `json:"out"`
	Lines []string         `json:"lines"`
	Items []map[string]any `json:"items"`
	Err   string           `json:"err,omitempty"`
}

// RunParams name a tool on the path and its args. No shell is involved: args go to the
// tool as they are. match is a regular expression with named groups: every line it matches
// becomes a record with those fields, so a routine can work with a tool's output without a
// plugin that understands it.
type RunParams struct {
	Tool    string   `json:"tool"`
	Args    []string `json:"args"`
	Match   string   `json:"match"`
	Seconds float64  `json:"seconds"`
}

var toolName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)

// RunTool runs one tool. readOnly refuses tools the catalog doesn't mark as only reading.
func RunTool(ctx context.Context, p RunParams, readOnly bool) (Run, error) {
	if !toolName.MatchString(p.Tool) {
		return Run{}, fmt.Errorf("tool %q: give a program's name, not a path or a command line", p.Tool)
	}
	if readOnly {
		if k, ok := knownTool(p.Tool); !ok || !k.Reads {
			return Run{}, fmt.Errorf("%s isn't known to only read: run it with tool.run", p.Tool)
		}
	}
	var re *regexp.Regexp
	if p.Match != "" {
		var err error
		if re, err = regexp.Compile(p.Match); err != nil {
			return Run{}, fmt.Errorf("match: %w", err)
		}
	}
	path, err := exec.LookPath(p.Tool)
	if err != nil {
		return Run{}, fmt.Errorf("%s isn't on this machine", p.Tool)
	}
	if p.Seconds <= 0 {
		p.Seconds = 30
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(p.Seconds*float64(time.Second)))
	defer cancel()
	cmd := exec.CommandContext(ctx, path, p.Args...)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err = cmd.Run()
	r := Run{Tool: p.Tool, Out: out.String(), Err: strings.TrimSpace(errb.String()), Lines: []string{}, Items: []map[string]any{}}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		r.Code = exit.ExitCode()
	case ctx.Err() != nil:
		return r, fmt.Errorf("%s took longer than %gs", p.Tool, p.Seconds)
	case err != nil:
		return r, err
	}
	for _, l := range strings.Split(strings.TrimRight(r.Out, "\n"), "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		r.Lines = append(r.Lines, l)
		if re == nil {
			continue
		}
		m := re.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		rec := map[string]any{}
		for i, n := range re.SubexpNames() {
			if n != "" {
				rec[n] = m[i]
			}
		}
		if _, ok := rec["id"]; !ok {
			rec["id"] = fmt.Sprint(len(r.Items))
		}
		r.Items = append(r.Items, rec)
	}
	return r, nil
}

var toolRef = regexp.MustCompile(`tool:\s*"([A-Za-z0-9][A-Za-z0-9._+-]*)"`)

// UsedBy reads routines (.cue files) for the tools they run with tool verbs: the rough
// copies of a plugin someone has built.
func UsedBy(dirs []string, extra fs.FS) Used {
	u := Used{Routines: map[string][]string{}}
	add := func(name string, src []byte) {
		name = strings.TrimSuffix(filepath.Base(name), ".cue")
		for _, m := range toolRef.FindAllSubmatch(src, -1) {
			t := string(m[1])
			if !contains(u.Routines[t], name) {
				u.Routines[t] = append(u.Routines[t], name)
			}
		}
	}
	if extra != nil {
		fs.WalkDir(extra, ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".cue") {
				b, _ := fs.ReadFile(extra, p)
				add(p, b)
			}
			return nil
		})
	}
	for _, dir := range dirs {
		filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".cue") {
				b, _ := os.ReadFile(p)
				add(p, b)
			}
			return nil
		})
	}
	return u
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
