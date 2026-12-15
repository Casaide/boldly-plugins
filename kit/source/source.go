// Package source is where systems Boldly can talk to register themselves, the
// way database/sql drivers do. Config and the app only know a kind's id and
// its raw config.json section; the kind turns that into a provider.
package source

import (
	"encoding/json"
	"fmt"
	"sync"

	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly/plugin"
)

// Env is what a source may need from the host when it starts.
type Env struct {
	// Runner runs CLI plugins; nil where none may run (Android).
	Runner *plugin.Runner
	// Data is a private folder a source may keep files in, e.g. ~/.config/boldly.
	Data string
}

// Spec describes a source kind with its own typed config.
type Spec[C any] struct {
	ID, Title, Example string
	// Account means people link their own account in it.
	Account bool
	// Default is the config before config.json's section is laid over it.
	Default C
	// SetURL puts an address added in Settings into the config.
	// Without it the kind can't be added in Settings.
	SetURL func(*C, string)
	// URL reads the address back, for exporting a setup.
	URL func(C) string
	New func(C, Env) (provider.Provider, error)
	// Probe names the address that says whether the system is there.
	Probe func(C) string
}

// Kind is a registered source with its config type erased.
type Kind struct {
	ID, Title, Example string
	Account            bool
	// Settings means it can be added in Settings by its address.
	Settings bool

	check func(json.RawMessage) error
	url   func(json.RawMessage, string) string
	build func(json.RawMessage, string, Env) (provider.Provider, error)
	probe func(json.RawMessage, string) string
}

// Of turns a typed spec into a Kind.
func Of[C any](s Spec[C]) Kind {
	load := func(raw json.RawMessage, url string) (C, error) {
		c := s.Default
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &c); err != nil {
				return c, fmt.Errorf("%s: %w", s.ID, err)
			}
		}
		if url != "" && s.SetURL != nil {
			s.SetURL(&c, url)
		}
		return c, nil
	}
	return Kind{
		ID: s.ID, Title: s.Title, Example: s.Example, Account: s.Account, Settings: s.SetURL != nil,
		check: func(raw json.RawMessage) error {
			_, err := load(raw, "")
			return err
		},
		url: func(raw json.RawMessage, url string) string {
			c, err := load(raw, url)
			if err != nil || s.URL == nil {
				return ""
			}
			return s.URL(c)
		},
		build: func(raw json.RawMessage, url string, env Env) (provider.Provider, error) {
			c, err := load(raw, url)
			if err != nil {
				return nil, err
			}
			return s.New(c, env)
		},
		probe: func(raw json.RawMessage, url string) string {
			c, err := load(raw, url)
			if err != nil || s.Probe == nil {
				return ""
			}
			return s.Probe(c)
		},
	}
}

// Build makes the provider from config.json's section, with url (from
// Settings) winning when it is set.
func (k Kind) Build(raw json.RawMessage, url string, env Env) (provider.Provider, error) {
	return k.build(raw, url, env)
}

// ProbeURL is the address to check the system is reachable, or "".
func (k Kind) ProbeURL(raw json.RawMessage, url string) string {
	return k.probe(raw, url)
}

// Check says whether raw is a section this kind can read.
func (k Kind) Check(raw json.RawMessage) error {
	return k.check(raw)
}

// URL is the system's address, or "".
func (k Kind) URL(raw json.RawMessage, url string) string {
	return k.url(raw, url)
}

// Registry holds kinds in the order they were registered.
type Registry struct {
	mu    sync.Mutex
	kinds []Kind
}

// Register adds a kind. Registering an id twice is a programming error.
func (r *Registry) Register(k Kind) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, have := range r.kinds {
		if have.ID == k.ID {
			panic("source: " + k.ID + " registered twice")
		}
	}
	r.kinds = append(r.kinds, k)
}

// Kinds returns the registered kinds.
func (r *Registry) Kinds() []Kind {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Kind(nil), r.kinds...)
}

// Lookup finds a kind by id.
func (r *Registry) Lookup(id string) (Kind, bool) {
	for _, k := range r.Kinds() {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

// Default is the registry sources add themselves to from init.
var Default = &Registry{}

// Register adds a kind to the default registry.
func Register(k Kind) { Default.Register(k) }
