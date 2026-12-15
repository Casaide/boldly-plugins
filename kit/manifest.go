// Package kit turns Go providers into Subroutine plugins: each provider is an in-process
// plugin with its own CUE manifest (params from the Go types, the rest from builtin.cue),
// answering the same {verb, params} jobs as an executable, so the host knows nothing of them.
package kit

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"

	"github.com/casaide/boldly-plugins/kit/contract"
)

//go:embed builtin.cue
var builtinCUE string

func present() (cue.Value, error) {
	v := cuecontext.New().CompileString(builtinCUE)
	if err := v.Err(); err != nil {
		return v, fmt.Errorf("builtin.cue: %w", err)
	}
	return v, nil
}

// Builtin is one manifest for all the capabilities in provided, as if one source offered
// them all. Tests use it to check builtin.cue as a whole.
func Builtin(provided []contract.CapabilityID, linkers ...string) ([]byte, error) {
	return manifest("builtin", "Every provider at once", provided, linkers, nil)
}

// Manifest is the manifest of the provider called name, offering provided: only the entities
// its verbs use, the list keeping when it can list, add and tick tasks, and its account when
// people link one (link). It also offers <name>.check, which says whether it answers.
func Manifest(name string, provided []contract.CapabilityID, link bool) ([]byte, error) {
	var accounts []string
	if link {
		accounts = []string{name}
	}
	pres, err := present()
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	for _, id := range provided {
		used[string(id.Entity())] = true
		if r, err := pres.LookupPath(cue.MakePath(cue.Hid("_present", "_"), cue.Str("verbs"), cue.Str(string(id)), cue.Str("result"))).String(); err == nil {
			used[r] = true
		}
	}
	var ents []string
	for e := range used {
		if pres.LookupPath(cue.MakePath(cue.Hid("_present", "_"), cue.Str("entities"), cue.Str(e))).Exists() {
			ents = append(ents, e)
		}
	}
	slices.Sort(ents)
	return manifest(name, "", provided, accounts, ents)
}

// manifest writes one manifest. ents nil means every entity in builtin.cue.
func manifest(name, summary string, provided []contract.CapabilityID, accounts, ents []string) ([]byte, error) {
	present, err := present()
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "name: %q\nversion: \"1.0.0\"\n", name)
	if summary != "" {
		fmt.Fprintf(&b, "summary: %q\n", summary)
	}
	if ents == nil {
		b.WriteString("entities: _present.entities\n")
	} else {
		b.WriteString("entities: {\n")
		for _, e := range ents {
			fmt.Fprintf(&b, "\t%q: _present.entities[%q]\n", e, e)
		}
		b.WriteString("}\n")
	}
	if ents == nil {
		b.WriteString("groups: _present.groups\n")
	} else {
		// its check sits with the machine, not in a group of its own
		var groups map[string][]string
		if err := present.LookupPath(cue.MakePath(cue.Hid("_present", "_"), cue.Str("groups"))).Decode(&groups); err != nil {
			return nil, err
		}
		groups["system"] = append(groups["system"], name)
		g, _ := json.Marshal(groups)
		fmt.Fprintf(&b, "groups: %s\n", g)
	}
	b.WriteString("verbs: {\n")
	for _, s := range contract.Specs {
		if !slices.Contains(provided, s.ID) {
			continue
		}
		tier := "read"
		if s.Action {
			tier = "act"
		}
		wait := ""
		if s.Wait {
			wait = ", wait: true"
		}
		fmt.Fprintf(&b, "\t%q: {title: *%q | string, tier: %q%s, params: %s}", s.ID, s.Title, tier, wait, cueType(s.Params))
		if present.LookupPath(cue.MakePath(cue.Hid("_present", "_"), cue.Str("verbs"), cue.Str(string(s.ID)))).Exists() {
			fmt.Fprintf(&b, " & _present.verbs[%q]", s.ID)
		}
		b.WriteString("\n")
	}
	if ents != nil {
		fmt.Fprintf(&b, "\t%q: {title: \"Check\", tier: \"read\", params: {}, shape: \"card\"}\n", name+".check")
	}
	b.WriteString("}\n")
	if slices.Contains(provided, contract.TaskList) && slices.Contains(provided, contract.TaskCreate) && slices.Contains(provided, contract.TaskComplete) {
		b.WriteString("keeps: list: _keeps.list\n")
	}
	slices.Sort(accounts)
	for _, l := range accounts {
		fmt.Fprintf(&b, "accounts: %q: {kind: \"password\", title: %q}\n", l, strings.ToUpper(l[:1])+l[1:])
	}
	b.WriteString(builtinCUE)
	return []byte(b.String()), nil
}

// cueType writes a Go type as a CUE constraint: a struct's fields by their JSON names,
// optional when omitempty, omitzero or a pointer.
func cueType(t reflect.Type) string {
	switch t.Kind() {
	case reflect.Pointer:
		return cueType(t.Elem())
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "bool"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "int"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice:
		return "[..." + cueType(t.Elem()) + "]"
	case reflect.Map:
		return "{[string]: " + cueType(t.Elem()) + "}"
	case reflect.Struct:
		var fields []string
		for f := range t.Fields() {
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" || !f.IsExported() {
				continue
			}
			if name == "" {
				name = f.Name
			}
			opt := ""
			if strings.Contains(opts, "omitempty") || strings.Contains(opts, "omitzero") || f.Type.Kind() == reflect.Pointer {
				opt = "?"
			}
			fields = append(fields, fmt.Sprintf("%q%s: %s", name, opt, cueType(f.Type)))
		}
		return "{" + strings.Join(fields, ", ") + "}"
	}
	return "_"
}
