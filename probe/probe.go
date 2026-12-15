// Package probe provides the Service entity: it asks each configured service for a page and
// reports whether, and how fast, it answered. It only reads.
package probe

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly-plugins/kit/provider"
)

// Target is one service to ask.
type Target struct {
	// Display name, e.g. "Jellyfin".
	Name string `json:"name"`
	// A cheap page of it, e.g. "http://nas:8096/System/Info/Public".
	URL string `json:"url"`
}

// Probe is the adapter.
type Probe struct {
	targets []Target
	client  *http.Client
}

// New returns a probe of targets; none leaves it unconfigured.
func New(targets []Target) *Probe {
	return &Probe{targets, &http.Client{Timeout: 8 * time.Second}}
}

func (p *Probe) Name() string        { return "probe" }
func (p *Probe) Configured() bool    { return len(p.targets) > 0 }
func (p *Probe) Poll() time.Duration { return 30 * time.Second }
func (p *Probe) Provides() []contract.CapabilityID {
	return []contract.CapabilityID{contract.ServiceList}
}

func (p *Probe) Status(ctx context.Context) contract.ProviderStatus {
	if !p.Configured() {
		return provider.Unconfigured(p, "no services to check")
	}
	return provider.Status(p, nil, fmt.Sprintf("%d services", len(p.targets)))
}

func (p *Probe) Do(ctx context.Context, id contract.CapabilityID, params contract.Params) (contract.Value, error) {
	if id != contract.ServiceList {
		return contract.Value{}, provider.ErrUnknown
	}
	out := make([]contract.Check, len(p.targets))
	var wg sync.WaitGroup
	for i, t := range p.targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = p.ask(ctx, t)
		}()
	}
	wg.Wait()
	return contract.Value{Kind: contract.ValueChecks, Checks: out}, nil
}

// ask requests the target once; any answer below 500 counts as up.
func (p *Probe) ask(ctx context.Context, t Target) contract.Check {
	c := contract.Check{ID: t.Name, Provider: "probe", Name: t.Name, Status: contract.CheckCritical, Summary: "down"}
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.URL, nil)
	if err != nil {
		c.Info = "Its address is not valid: " + err.Error()
		return c
	}
	req.Header.Set("User-Agent", "boldly-probe")
	res, err := p.client.Do(req)
	if err != nil {
		c.Info = "No answer: " + err.Error() + "."
		c.Readings = []contract.Reading{{Label: "Address", Value: t.URL}}
		return c
	}
	res.Body.Close()
	ms := time.Since(start).Milliseconds()
	c.Readings = []contract.Reading{{Label: "Answer", Value: res.Status, Normal: "normal below 500"}, {Label: "Time", Value: fmt.Sprintf("%d ms", ms)}, {Label: "Address", Value: t.URL}}
	if res.StatusCode >= 500 {
		c.Info = "It answered with an error: " + res.Status + "."
		c.Readings[0].Bad = true
		return c
	}
	c.Status, c.Summary, c.Info = contract.CheckOK, fmt.Sprintf("up · %d ms", ms), fmt.Sprintf("Answered in %d ms.", ms)
	return c
}
