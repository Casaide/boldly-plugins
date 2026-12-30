package kit

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"github.com/casaide/boldly-plugins/kit/source"
	sub "github.com/casaide/subroutine/plugin"
)

// Main runs the registered source kind id as a plugin executable, for Boldly's plugin
// folder or for sub, bringing the routines in routines (one .cue file each; nil for none).
// Its config is the JSON in <ID>_CONFIG (the same fields as its config section), and
// <ID>_URL, when set, is its address.
func Main(id string, routines fs.FS) {
	os.Exit(run(id, routines, os.Args[1:], os.Stdin, os.Stdout, os.Stderr, os.Getenv))
}

func run(id string, routines fs.FS, args []string, stdin io.Reader, stdout, stderr io.Writer, env func(string) string) int {
	k, ok := source.Default.Lookup(id)
	if !ok {
		fmt.Fprintf(stderr, "no source %q is registered\n", id)
		return 1
	}
	up := strings.ToUpper(id)
	raw, err := config(env(up+"_CONFIG"), env(up+"_URL"))
	if err != nil {
		fmt.Fprintf(stderr, "%s_CONFIG: %v\n", up, err)
		return 1
	}
	p, err := k.Build(raw, "", source.Env{})
	if err != nil {
		fmt.Fprintf(stderr, "%s_CONFIG: %v\n", up, err)
		return 1
	}
	if !p.Configured() && !(len(args) == 1 && args[0] == "manifest") {
		io.Copy(io.Discard, stdin)
		fmt.Fprintf(stderr, "%s isn't set up: set %s_URL, and %s_CONFIG for the rest\n", id, up, up)
		return 75 // away until it is
	}
	if len(args) == 2 && args[0] == "routes" {
		return routes(p, args[1], stderr)
	}
	f, err := Func(p)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(args) == 1 && args[0] == "manifest" && routines != nil {
		m, err := f(context.Background(), nil, "manifest")
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		r, err := Routines(routines)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "%s%s", m, r)
		return 0
	}
	return sub.Run(f, args, stdin, stdout, stderr)
}

// routes serves what a source serves besides its verbs (Jellyfin's posters and
// streams, say) on addr, for a host that runs plugins as executables: `boldly
// serve -proxy /stream/=http://addr` passes them on, so a browser gets the
// pictures without ever seeing the source's address or key.
func routes(p any, addr string, stderr io.Writer) int {
	r, ok := p.(interface {
		Routes() map[string]http.Handler
	})
	if !ok {
		fmt.Fprintln(stderr, "this source serves nothing besides its verbs")
		return 1
	}
	mux := http.NewServeMux()
	for prefix, h := range r.Routes() {
		mux.Handle(prefix, h)
	}
	fmt.Fprintf(stderr, "serving on http://%s\n", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// config is the JSON section with url laid over its "url", when url is set. (An address
// added in Settings starts a fresh config, which would lose the key that came with it.)
func config(section, url string) (json.RawMessage, error) {
	c := map[string]any{}
	if section != "" {
		if err := json.Unmarshal([]byte(section), &c); err != nil {
			return nil, err
		}
	}
	if url != "" {
		c["url"] = url
	}
	return json.Marshal(c)
}

// Routines are the .cue files in dir as a manifest's routines, each under its file's name.
func Routines(dir fs.FS) ([]byte, error) {
	names, err := fs.Glob(dir, "*.cue")
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	for _, n := range names {
		src, err := fs.ReadFile(dir, n)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "routines: %q: {\n%s\n}\n", strings.TrimSuffix(n, ".cue"), src)
	}
	return []byte(b.String()), nil
}
