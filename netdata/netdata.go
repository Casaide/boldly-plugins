// Package netdata provides the Metric, Alert and Process entities from a Netdata Agent (v1 API).
package netdata

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly/fetch"
)

// Config locates the agent.
type Config struct {
	URL       string `json:"url"`
	Poll      int    `json:"pollSeconds"` // live interval, default 2
	AppsChart string `json:"appsChart"`   // per-app CPU chart, default "apps.cpu"
	// State is a JSON file that keeps alert acks and silences, shared with anything else that
	// reads it; empty means alerts cannot be acked or silenced.
	State string `json:"state"`
}

// Netdata is the adapter.
type Netdata struct {
	cfg Config

	mu       sync.Mutex // guards charts and the state file
	charts   []string
	chartsAt time.Time
}

// New returns a Netdata adapter.
func New(cfg Config) *Netdata {
	if cfg.Poll == 0 {
		cfg.Poll = 2
	}
	if cfg.AppsChart == "" {
		cfg.AppsChart = "apps.cpu"
	}
	return &Netdata{cfg: cfg}
}

func (n *Netdata) Name() string        { return "netdata" }
func (n *Netdata) Configured() bool    { return n.cfg.URL != "" }
func (n *Netdata) Poll() time.Duration { return time.Duration(n.cfg.Poll) * time.Second }
func (n *Netdata) Provides() []contract.CapabilityID {
	return []contract.CapabilityID{contract.MetricGet, contract.MetricSeries, contract.AlertList, contract.AlertUpdate, contract.AlertClear,
		contract.ProcessList, contract.DiskList, contract.ArrayList, contract.LinkList}
}

func (n *Netdata) Status(ctx context.Context) contract.ProviderStatus {
	if !n.Configured() {
		return provider.Unconfigured(n, "set netdata.url")
	}
	var info struct {
		Version string `json:"version"`
	}
	err := fetch.JSON(ctx, n.cfg.URL+"/api/v1/info", nil, &info)
	return provider.Status(n, err, info.Version)
}

// metrics maps each metric to its Netdata chart and units.
var metrics = map[contract.MetricName]struct{ chart, unit, seriesUnit string }{
	contract.MetricCPU:  {"system.cpu", "%", "%"},
	contract.MetricLoad: {"system.load", "", ""}, // a load average has no unit
	contract.MetricRAM:  {"system.ram", "%", "MiB"},
}

func (n *Netdata) Do(ctx context.Context, id contract.CapabilityID, params contract.Params) (contract.Value, error) {
	switch id {
	case contract.MetricGet:
		m, err := n.metric(ctx, params.(contract.MetricParams).Name)
		return contract.Value{Kind: contract.ValueMetric, Metric: &m}, err
	case contract.MetricSeries:
		s, err := n.series(ctx, params.(contract.MetricParams))
		return contract.Value{Kind: contract.ValueSeries, Series: &s}, err
	case contract.AlertList:
		a, err := n.alerts(ctx)
		n.applyMarks(a)
		return contract.Value{Kind: contract.ValueAlerts, Alerts: a}, err
	case contract.AlertUpdate:
		a, err := n.alerts(ctx)
		if err == nil {
			err = n.update(a, params.(contract.AlertUpdateParams))
		}
		return contract.Value{Kind: contract.ValueNone}, err
	case contract.AlertClear:
		return contract.Value{Kind: contract.ValueNone}, n.clear()
	case contract.DiskList:
		c, err := n.disks(ctx)
		return contract.Value{Kind: contract.ValueChecks, Checks: c}, err
	case contract.ArrayList:
		c, err := n.arrays(ctx)
		return contract.Value{Kind: contract.ValueChecks, Checks: c}, err
	case contract.LinkList:
		c, err := n.links(ctx)
		return contract.Value{Kind: contract.ValueChecks, Checks: c}, err
	case contract.ProcessList:
		p, err := n.processes(ctx, params.(contract.LimitParams).Limit)
		return contract.Value{Kind: contract.ValueProcesses, Processes: p}, err
	}
	return contract.Value{}, provider.ErrUnknown
}

// metric reads a metric's newest value: CPU % busy (all states but idle), 1-minute load, RAM % used.
func (n *Netdata) metric(ctx context.Context, name contract.MetricName) (contract.Metric, error) {
	spec, ok := metrics[name]
	if !ok {
		return contract.Metric{}, fmt.Errorf("netdata: unknown metric %q", name)
	}
	labels, row, err := n.latest(ctx, spec.chart)
	if err != nil {
		return contract.Metric{}, err
	}
	v := 0.0
	switch name {
	case contract.MetricCPU:
		for i, l := range labels {
			if l != "idle" {
				v += row[i]
			}
		}
	case contract.MetricLoad:
		v = row[0]
	case contract.MetricRAM:
		used, total := 0.0, 0.0
		for i, l := range labels {
			total += row[i]
			if l == "used" {
				used = row[i]
			}
		}
		v = 100 * used / total
	}
	return contract.Metric{Name: name, Provider: "netdata", Unit: spec.unit, Value: round(v), At: time.Now().UTC()}, nil
}

// data is the /api/v1/data?format=json answer; rows are newest first.
type data struct {
	Labels []string    `json:"labels"`
	Data   [][]float64 `json:"data"`
}

func (n *Netdata) data(ctx context.Context, chart, after, points string) (data, error) {
	q := url.Values{"chart": {chart}, "after": {"-" + after}, "points": {points}, "format": {"json"}}
	var d data
	err := fetch.JSON(ctx, n.cfg.URL+"/api/v1/data?"+q.Encode(), nil, &d)
	return d, err
}

func (n *Netdata) series(ctx context.Context, p contract.MetricParams) (contract.Series, error) {
	spec, ok := metrics[p.Name]
	if !ok {
		return contract.Series{}, fmt.Errorf("netdata: unknown metric %q", p.Name)
	}
	seconds := strconv.Itoa(cmp.Or(p.Seconds, 120))
	d, err := n.data(ctx, spec.chart, seconds, seconds)
	if err != nil {
		return contract.Series{}, err
	}
	slices.Reverse(d.Data)
	s := contract.Series{Name: p.Name, Provider: "netdata", Unit: spec.seriesUnit, Times: []int64{}, Dimensions: []contract.Dimension{},
		Stacked: p.Name == contract.MetricCPU}
	for _, l := range d.Labels[1:] {
		s.Dimensions = append(s.Dimensions, contract.Dimension{Name: dimensionName(l), Values: []float64{}})
	}
	for _, row := range d.Data {
		s.Times = append(s.Times, int64(row[0]))
		for i := range s.Dimensions {
			s.Dimensions[i].Values = append(s.Dimensions[i].Values, row[i+1])
		}
	}
	return s, nil
}

// latest returns the dimension labels (without "time") and the newest row's values.
func (n *Netdata) latest(ctx context.Context, chart string) ([]string, []float64, error) {
	d, err := n.data(ctx, chart, "2", "1")
	if err != nil {
		return nil, nil, err
	}
	if len(d.Data) == 0 {
		return nil, nil, fmt.Errorf("netdata: %s has no data", chart)
	}
	return d.Labels[1:], d.Data[0][1:], nil
}

func (n *Netdata) processes(ctx context.Context, limit int) ([]contract.Process, error) {
	labels, row, err := n.latest(ctx, n.cfg.AppsChart)
	if err != nil {
		return nil, err
	}
	out := make([]contract.Process, len(labels))
	for i, l := range labels {
		out[i] = contract.Process{ID: l, Provider: "netdata", CPU: round(row[i])}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CPU > out[j].CPU })
	return out[:min(cmp.Or(limit, 8), len(out))], nil
}

type alarm struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Chart            string  `json:"chart"`
	Status           string  `json:"status"`
	Value            float64 `json:"value"`
	Units            string  `json:"units"`
	Info             string  `json:"info"`
	LastStatusChange int64   `json:"last_status_change"`
}

// alerts reads /api/v1/alarms, which lists only raised (WARNING/CRITICAL) alerts.
func (n *Netdata) alerts(ctx context.Context) ([]contract.Alert, error) {
	var res struct {
		Alarms map[string]alarm `json:"alarms"`
	}
	if err := fetch.JSON(ctx, n.cfg.URL+"/api/v1/alarms", nil, &res); err != nil {
		return nil, err
	}
	out := []contract.Alert{}
	for key, a := range res.Alarms {
		status := contract.AlertStatus(strings.ToLower(a.Status))
		if status != contract.AlertWarning && status != contract.AlertCritical {
			continue
		}
		out = append(out, contract.Alert{
			ID: key, Provider: "netdata", Name: a.Name, Subject: a.Chart, Status: status, Value: round(a.Value),
			Unit: a.Units, Info: a.Info, Since: time.Unix(a.LastStatusChange, 0).UTC(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Status != out[j].Status {
			return out[i].Status == contract.AlertCritical
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func round(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

// dimensionName makes a Netdata dimension readable: "load5" is "5 min", "guest_nice" is "guest nice".
func dimensionName(dim string) string {
	if m, ok := strings.CutPrefix(dim, "load"); ok && m != "" && strings.Trim(m, "0123456789") == "" {
		return m + " min"
	}
	return strings.ReplaceAll(dim, "_", " ")
}
