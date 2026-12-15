package source

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly-plugins/kit/provider"
)

type cfg struct {
	URL  string `json:"url"`
	Poll int    `json:"poll"`
}

type fake struct{ c cfg }

func (f fake) Name() string                                   { return "fake" }
func (f fake) Configured() bool                               { return f.c.URL != "" }
func (f fake) Status(context.Context) contract.ProviderStatus { return contract.ProviderStatus{} }
func (f fake) Provides() []contract.CapabilityID              { return nil }
func (f fake) Poll() time.Duration                            { return 0 }
func (f fake) Do(context.Context, contract.CapabilityID, contract.Params) (contract.Value, error) {
	return contract.Value{}, nil
}

func kind() Kind {
	return Of(Spec[cfg]{
		ID: "fake", Title: "Fake", Example: "http://server:1",
		Default: cfg{Poll: 2},
		SetURL:  func(c *cfg, url string) { c.URL = url },
		New:     func(c cfg, env Env) (provider.Provider, error) { return fake{c}, nil },
		Probe:   func(c cfg) string { return c.URL + "/ok" },
	})
}

// A kind builds its provider from the defaults with config.json's own section laid over them.
func TestBuildOverlaysDefaults(t *testing.T) {
	k := kind()
	p, err := k.Build(json.RawMessage(`{"url": "http://x"}`), "", Env{})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.(fake).c; got.URL != "http://x" || got.Poll != 2 {
		t.Fatalf("cfg = %+v", got)
	}
	if k.ProbeURL(json.RawMessage(`{"url": "http://x"}`), "") != "http://x/ok" {
		t.Fatal("probe")
	}
}

// An address added in Settings wins over the one in config.json.
func TestBuildWithURL(t *testing.T) {
	p, err := kind().Build(json.RawMessage(`{"url": "http://old", "poll": 5}`), "http://new", Env{})
	if err != nil {
		t.Fatal(err)
	}
	if got := p.(fake).c; got.URL != "http://new" || got.Poll != 5 {
		t.Fatalf("cfg = %+v", got)
	}
}

// Kinds come back in the order they were registered, and an id is registered once.
func TestRegister(t *testing.T) {
	r := &Registry{}
	r.Register(kind())
	defer func() {
		if recover() == nil {
			t.Fatal("registering an id twice should panic")
		}
	}()
	if len(r.Kinds()) != 1 || r.Kinds()[0].ID != "fake" {
		t.Fatalf("kinds = %+v", r.Kinds())
	}
	r.Register(kind())
}
