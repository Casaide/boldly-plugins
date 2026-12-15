package kit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly/plugin"
)

// Func is p as an in-process plugin: "manifest" gives its manifest; a job calls one of its
// capabilities, "<name>.check" asks whether it answers (a source that doesn't is away), and
// "link" trades a person's login for their account when p links accounts.
func Func(p provider.Provider) (plugin.Func, error) {
	linker, links := p.(provider.Linker)
	m, err := Manifest(p.Name(), p.Provides(), links)
	if err != nil {
		return nil, err
	}
	reg := provider.NewRegistry(p)
	return func(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
		if len(args) == 1 && args[0] == "manifest" {
			return m, nil
		}
		var job struct {
			Verb   string          `json:"verb"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(stdin, &job); err != nil {
			return nil, err
		}
		if len(job.Params) == 0 || string(job.Params) == "null" {
			job.Params = json.RawMessage(`{}`)
		}
		switch job.Verb {
		case p.Name() + ".check":
			st := p.Status(ctx)
			if st.State == contract.ProviderError {
				return nil, fmt.Errorf("%w: %s", contract.ErrUnavailable, st.Detail)
			}
			return json.Marshal(map[string]any{"detail": st.Detail})
		case "link":
			if !links {
				return nil, fmt.Errorf("%s links no accounts", p.Name())
			}
			var in struct{ Username, Password string }
			if err := json.Unmarshal(job.Params, &in); err != nil {
				return nil, err
			}
			l, err := linker.Link(ctx, in.Username, in.Password)
			if err != nil {
				return nil, err
			}
			return json.Marshal(l)
		}
		id := contract.CapabilityID(job.Verb)
		spec, ok := contract.Lookup(id)
		if !ok {
			return nil, fmt.Errorf("%s has no verb %s", p.Name(), job.Verb)
		}
		params, err := contract.DecodeParams(id, job.Params)
		if err != nil {
			return nil, err
		}
		var v contract.Value
		if spec.Action {
			v, err = reg.Invoke(ctx, id, params)
		} else {
			v, err = reg.Read(ctx, id, params)
		}
		if err != nil {
			return nil, err
		}
		return json.Marshal(v)
	}, nil
}

// Funcs are the configured providers in reg as plugins, by name.
func Funcs(reg *provider.Registry) (map[string]plugin.Func, error) {
	out := map[string]plugin.Func{}
	for _, p := range reg.Providers() {
		if !p.Configured() {
			continue
		}
		f, err := Func(p)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name(), err)
		}
		out[p.Name()] = f
	}
	return out, nil
}
