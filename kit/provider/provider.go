// Package provider defines what a provider adapter implements and a registry
// that routes capability ids to the provider implementing them.
package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sync"
	"time"

	"github.com/casaide/boldly/caller"

	"github.com/casaide/boldly-plugins/kit/contract"
)

// Provider is one backing service (Netdata, Jellyfin, SilverBullet, ...)
// implementing some entity verbs.
type Provider interface {
	Name() string
	Configured() bool
	Status(ctx context.Context) contract.ProviderStatus
	// Provides lists the capabilities it implements.
	Provides() []contract.CapabilityID
	// Poll is how often live capabilities are re-read.
	Poll() time.Duration
	// Do runs a capability with params of the type its spec names.
	Do(ctx context.Context, id contract.CapabilityID, params contract.Params) (contract.Value, error)
}

var (
	ErrUnknown      = errors.New("unknown capability")
	ErrNotLive      = errors.New("capability is not live")
	ErrNotAction    = errors.New("capability is not an action")
	ErrIsAction     = errors.New("capability is an action")
	ErrUnconfigured = errors.New("provider is unconfigured")
	ErrBadParams    = errors.New("wrong params")
)

// Status builds a provider's status; a nil err means ok.
func Status(p Provider, err error, detail string) contract.ProviderStatus {
	st := contract.ProviderStatus{Provider: p.Name(), State: contract.ProviderOK, Detail: detail, Provides: p.Provides()}
	if err != nil {
		st.State, st.Detail = contract.ProviderError, err.Error()
	}
	return st
}

// Unconfigured is the status of a provider with no base URL or credentials.
func Unconfigured(p Provider, detail string) contract.ProviderStatus {
	return contract.ProviderStatus{Provider: p.Name(), State: contract.ProviderUnconfigured, Detail: detail, Provides: p.Provides()}
}

// Registry routes capability ids to providers.
type Registry struct {
	providers []Provider
	byID      map[contract.CapabilityID]Provider
}

// NewRegistry indexes the capabilities of the given providers; the first provider of an id wins.
func NewRegistry(providers ...Provider) *Registry {
	r := &Registry{providers: providers, byID: map[contract.CapabilityID]Provider{}}
	for _, p := range providers {
		for _, id := range p.Provides() {
			if r.byID[id] == nil {
				r.byID[id] = p
			}
		}
	}
	return r
}

// Linker is a provider whose people can link their own account in it: it trades a
// username and password, once, for the person's account id and a token to act as them.
// The password is not kept.
type Linker interface {
	Link(ctx context.Context, username, password string) (caller.Link, error)
}

// Providers are the registry's providers, in order.
func (r *Registry) Providers() []Provider { return append([]Provider(nil), r.providers...) }

// Router is a provider that serves pages of its own, by path prefix, e.g. a media
// server's video streams. Boldly mounts them whether or not the provider is configured.
type Router interface {
	Routes() map[string]http.Handler
}

// Routes are every Router's pages; the first provider of a prefix wins.
func (r *Registry) Routes() map[string]http.Handler {
	out := map[string]http.Handler{}
	for _, p := range r.providers {
		if rt, ok := p.(Router); ok {
			for prefix, h := range rt.Routes() {
				if out[prefix] == nil {
					out[prefix] = h
				}
			}
		}
	}
	return out
}

// Linkers are the configured providers that link accounts, by name.
func (r *Registry) Linkers() map[string]Linker {
	out := map[string]Linker{}
	for _, p := range r.providers {
		if l, ok := p.(Linker); ok && p.Configured() {
			out[p.Name()] = l
		}
	}
	return out
}

// Catalog probes every provider and lists every capability.
func (r *Registry) Catalog(ctx context.Context) contract.Catalog {
	statuses := make([]contract.ProviderStatus, len(r.providers))
	var wg sync.WaitGroup
	for i, p := range r.providers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = p.Status(ctx)
		}()
	}
	wg.Wait()
	cat := contract.Catalog{Providers: statuses, Capabilities: []contract.Capability{}}
	for _, s := range contract.Specs {
		if p := r.byID[s.ID]; p != nil {
			cat.Capabilities = append(cat.Capabilities, contract.Capability{
				ID: s.ID, Entity: s.ID.Entity(), Verb: s.ID.Verb(), Title: s.Title, Result: s.Result,
				Action: s.Action, Live: s.Live, Provider: p.Name(),
			})
		}
	}
	return cat
}

// ProviderOf names the provider of a capability, or "" when none provides it.
func (r *Registry) ProviderOf(id contract.CapabilityID) string {
	if p := r.byID[id]; p != nil {
		return p.Name()
	}
	return ""
}

// Available lists the capabilities of configured providers, in spec order.
func (r *Registry) Available() []contract.CapabilityID {
	var out []contract.CapabilityID
	for _, s := range contract.Specs {
		if p := r.byID[s.ID]; p != nil && p.Configured() {
			out = append(out, s.ID)
		}
	}
	return out
}

// route finds the provider of a capability and fills nil params with the zero params of its type.
func (r *Registry) route(id contract.CapabilityID, params *contract.Params) (Provider, contract.Spec, error) {
	p := r.byID[id]
	spec, _ := contract.Lookup(id)
	switch {
	case p == nil:
		return nil, spec, fmt.Errorf("%s: %w", id, ErrUnknown)
	case !p.Configured():
		return nil, spec, fmt.Errorf("%s: %w", id, ErrUnconfigured)
	case *params == nil:
		*params, _ = contract.DecodeParams(id, nil)
	case reflect.TypeOf(*params) != spec.Params:
		return nil, spec, fmt.Errorf("%s takes %s, not %T: %w", id, spec.Params.Name(), *params, ErrBadParams)
	}
	return p, spec, nil
}

// Read reads a capability's current value.
func (r *Registry) Read(ctx context.Context, id contract.CapabilityID, params contract.Params) (contract.Value, error) {
	p, spec, err := r.route(id, &params)
	if err != nil {
		return contract.Value{}, err
	}
	if spec.Action {
		return contract.Value{}, fmt.Errorf("%s: %w", id, ErrIsAction)
	}
	return p.Do(ctx, id, params)
}

// Invoke runs an action capability.
func (r *Registry) Invoke(ctx context.Context, id contract.CapabilityID, params contract.Params) (contract.Value, error) {
	p, spec, err := r.route(id, &params)
	if err != nil {
		return contract.Value{}, err
	}
	if !spec.Action {
		return contract.Value{}, fmt.Errorf("%s: %w", id, ErrNotAction)
	}
	return p.Do(ctx, id, params)
}

// Subscribe reads a live binding now and then every poll interval of its provider, until ctx ends.
func (r *Registry) Subscribe(ctx context.Context, b contract.Binding) (<-chan contract.LiveValue, error) {
	p, spec, err := r.route(b.Capability, &b.Params)
	if err != nil {
		return nil, err
	}
	if !spec.Live {
		return nil, fmt.Errorf("%s: %w", b.Capability, ErrNotLive)
	}
	out := make(chan contract.LiveValue)
	go func() {
		defer close(out)
		tick := time.NewTicker(p.Poll())
		defer tick.Stop()
		for {
			lv := contract.LiveValue{Binding: b, At: time.Now().UTC()}
			v, err := p.Do(ctx, b.Capability, b.Params)
			if err != nil {
				lv.Error = err.Error()
			} else {
				lv.Value = &v
			}
			select {
			case out <- lv:
			case <-ctx.Done():
				return
			}
			select {
			case <-tick.C:
			case <-ctx.Done():
				return
			}
		}
	}()
	return out, nil
}
