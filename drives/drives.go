// Package drives provides the Volume entity from a CLI plugin that reports filesystem space,
// such as one that runs df over SSH on a server whose real mounts Netdata's sandbox hides.
package drives

import (
	"context"
	"encoding/json"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly/plugin"
)

// Config names the plugin and verb that report space.
type Config struct {
	Plugin string `json:"plugin"`
	Verb   string `json:"verb"`
}

// Drives is the adapter.
type Drives struct {
	cfg    Config
	runner *plugin.Runner
}

// New returns a drives adapter running cfg.Plugin with runner; a nil runner or empty plugin leaves it unconfigured.
func New(cfg Config, runner *plugin.Runner) *Drives { return &Drives{cfg, runner} }

func (d *Drives) Name() string { return "drives" }
func (d *Drives) Configured() bool {
	return d.runner != nil && d.runner.Dir != "" && d.cfg.Plugin != ""
}
func (d *Drives) Poll() time.Duration { return time.Minute }
func (d *Drives) Provides() []contract.CapabilityID {
	return []contract.CapabilityID{contract.VolumeList}
}

func (d *Drives) Status(ctx context.Context) contract.ProviderStatus {
	if !d.Configured() {
		return provider.Unconfigured(d, "set plugins.dir and drives.plugin")
	}
	m, err := d.runner.Manifest(ctx, d.cfg.Plugin)
	return provider.Status(d, err, m.Name+" "+m.Version)
}

func (d *Drives) Do(ctx context.Context, id contract.CapabilityID, _ contract.Params) (contract.Value, error) {
	if id != contract.VolumeList {
		return contract.Value{}, provider.ErrUnknown
	}
	out, err := d.runner.Run(ctx, d.cfg.Plugin, d.cfg.Verb, nil)
	if err != nil {
		return contract.Value{}, err
	}
	var res struct {
		Items []struct {
			Mount, Label, Device, FSType string
			Size, Used, Avail            int64
			Array                        bool
		}
	}
	if err := json.Unmarshal(out, &res); err != nil {
		return contract.Value{}, err
	}
	vols := []contract.Volume{}
	for _, it := range res.Items {
		v := contract.Volume{ID: it.Mount, Provider: "drives", Label: it.Label, Device: it.Device, FSType: it.FSType,
			Size: it.Size, Used: it.Used, Avail: it.Avail, Array: it.Array}
		if t := it.Used + it.Avail; t > 0 {
			v.Percent = float64(it.Used) / float64(t) * 100
		}
		vols = append(vols, v)
	}
	return contract.Value{Kind: contract.ValueVolumes, Volumes: vols}, nil
}
