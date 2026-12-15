package netdata

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/casaide/boldly-plugins/kit/contract"
	"github.com/casaide/boldly/fetch"
)

// chartIDs lists the agent's chart ids starting with any of the prefixes. The list changes
// rarely, so it is kept for ten minutes.
func (n *Netdata) chartIDs(ctx context.Context, prefixes ...string) ([]string, error) {
	n.mu.Lock()
	ids, at := n.charts, n.chartsAt
	n.mu.Unlock()
	if ids == nil || time.Since(at) > 10*time.Minute {
		var res struct {
			Charts map[string]struct{} `json:"charts"`
		}
		if err := fetch.JSON(ctx, n.cfg.URL+"/api/v1/charts", nil, &res); err != nil {
			return nil, err
		}
		ids = make([]string, 0, len(res.Charts))
		for id := range res.Charts {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		n.mu.Lock()
		n.charts, n.chartsAt = ids, time.Now()
		n.mu.Unlock()
	}
	var out []string
	for _, id := range ids {
		if slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(id, p) }) {
			out = append(out, id)
		}
	}
	return out, nil
}

// latestAll reads the newest row of every chart at once: chart → dimension → value.
func (n *Netdata) latestAll(ctx context.Context, charts []string) (map[string]map[string]float64, error) {
	out := make(map[string]map[string]float64, len(charts))
	var mu sync.Mutex
	var wg sync.WaitGroup
	var first error
	for _, c := range charts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			labels, row, err := n.latest(ctx, c)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				first = cmpErr(first, err)
				return
			}
			m := make(map[string]float64, len(labels))
			for i, l := range labels {
				m[l] = row[i]
			}
			out[c] = m
		}()
	}
	wg.Wait()
	if len(out) == 0 && first != nil {
		return nil, first
	}
	return out, nil
}

func cmpErr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// smart describes the SMART counters Boldly explains; bad ones are above normal when not 0.
var smart = []struct {
	attr, label, short, normal, info string
	bad                              bool
}{
	{"current_pending_sector_count", "Pending sectors", "pending", "normal 0", "sectors the drive could not read and is waiting to remap", true},
	{"reallocated_sectors_count", "Reallocated", "remapped", "normal 0", "sectors already swapped for spares", true},
	{"offline_uncorrectable_sector_count", "Uncorrectable", "unreadable", "normal 0", "sectors that failed the drive's own scan", true},
	{"reported_uncorrectable_errors", "Read errors", "errors", "normal 0", "errors the drive could not correct", true},
	{"udma_crc_error_count", "Cable errors", "cable errors", "normal 0", "", false},
	{"temperature_celsius", "Temperature", "°C", "30–45 °C", "", false},
	{"power_on_hours_count", "Power-on time", "h", "", "", false},
	{"start_stop_count", "Start/stops", "", "", "", false},
	{"power_cycle_count", "Power cycles", "", "", "", false},
}

// DiskName shortens a smartd drive id, "<model>-<serial>" with "_" for spaces, to its model and
// the serial's last four characters, e.g. "ST2000DM008_2UB102-ZK30AB12" → "ST2000DM008 AB12".
func DiskName(id string) string {
	model, serial := id, ""
	if i := strings.LastIndex(id, "-"); i > 0 {
		model, serial = id[:i], id[i+1:]
	}
	words := strings.FieldsFunc(model, func(r rune) bool { return r == '_' || r == ' ' })
	if len(words) == 0 {
		return id
	}
	name := words[0]
	if len(words) > 1 && !strings.ContainsFunc(words[0], unicode.IsDigit) {
		name += " " + words[1] // a brand alone says little: "Samsung SSD"
	}
	if len(serial) > 4 {
		serial = serial[len(serial)-4:]
	}
	return strings.TrimSpace(name + " " + serial)
}

func num(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', 1, 64)
}

// disks reads smartd's SMART charts, one dimension per drive, and checks each drive.
func (n *Netdata) disks(ctx context.Context) ([]contract.Check, error) {
	ids, err := n.chartIDs(ctx, "smartd_log.")
	if err != nil {
		return nil, err
	}
	vals, err := n.latestAll(ctx, ids)
	if err != nil {
		return nil, err
	}
	drives := map[string]map[string]float64{} // drive → attribute → value
	for chart, dims := range vals {
		attr := strings.TrimPrefix(chart, "smartd_log.")
		for d, v := range dims {
			if drives[d] == nil {
				drives[d] = map[string]float64{}
			}
			drives[d][attr] = v
		}
	}
	out := []contract.Check{}
	for id, attrs := range drives {
		c := contract.Check{ID: id, Provider: "netdata", Name: DiskName(id), Status: contract.CheckOK}
		var bad []string
		for _, s := range smart {
			v, ok := attrs[s.attr]
			if !ok {
				continue
			}
			r := contract.Reading{Label: s.label, Value: num(v), Normal: s.normal, Bad: s.bad && v > 0}
			if s.attr == "temperature_celsius" {
				r.Value += " °C"
			}
			if r.Bad {
				c.Status = contract.CheckWarning
				bad = append(bad, num(v)+" "+s.short)
				c.Info += fmt.Sprintf("%s %s: %s. ", num(v), strings.ToLower(s.label), s.info)
			}
			c.Readings = append(c.Readings, r)
		}
		slices.SortStableFunc(c.Readings, func(a, b contract.Reading) int { return boolRank(a.Bad) - boolRank(b.Bad) })
		switch {
		case len(bad) > 0:
			c.Summary = strings.Join(bad, " · ")
			c.Info += "Normal is 0. A count that rises means the drive is failing: keep a copy elsewhere and plan to replace it."
		case attrs["temperature_celsius"] > 0:
			c.Summary = num(attrs["temperature_celsius"]) + " °C"
			c.Info = "No SMART counters above normal."
		default:
			c.Summary, c.Info = "ok", "No SMART counters above normal."
		}
		out = append(out, c)
	}
	sortChecks(out)
	return out, nil
}

// arrays reads mdstat's per-array charts: members in use and down, and any operation running.
func (n *Netdata) arrays(ctx context.Context) ([]contract.Check, error) {
	ids, err := n.chartIDs(ctx, "mdstat.md")
	if err != nil {
		return nil, err
	}
	vals, err := n.latestAll(ctx, ids)
	if err != nil {
		return nil, err
	}
	by := map[string]map[string]map[string]float64{} // md → chart kind → dims
	for chart, dims := range vals {
		md, kind, ok := strings.Cut(strings.TrimPrefix(chart, "mdstat."), "_")
		if !ok {
			continue
		}
		if by[md] == nil {
			by[md] = map[string]map[string]float64{}
		}
		by[md][kind] = dims
	}
	out := []contract.Check{}
	for md, k := range by {
		inuse, down := k["disks"]["inuse"], k["disks"]["down"]
		c := contract.Check{ID: md, Provider: "netdata", Name: md, Status: contract.CheckOK,
			Summary: fmt.Sprintf("%s/%s disks", num(inuse), num(inuse+down)), Info: "Every copy is in sync."}
		if down > 0 {
			c.Status = contract.CheckCritical
			c.Info = num(down) + " disk missing from the array. Data is still readable from the others; replace or re-add the missing disk soon."
		}
		c.Readings = append(c.Readings,
			contract.Reading{Label: "In use", Value: num(inuse)},
			contract.Reading{Label: "Down", Value: num(down), Normal: "normal 0", Bad: down > 0})
		for op, v := range k["operation"] {
			if v > 0 {
				c.Readings = append(c.Readings, contract.Reading{Label: "Running", Value: op + " " + num(v) + "%"})
				c.Summary += " · " + op
			}
		}
		if m, ok := k["mismatch"]["count"]; ok {
			c.Readings = append(c.Readings, contract.Reading{Label: "Mismatched blocks", Value: num(m), Normal: "normal 0"})
		}
		if f := k["finish"]["finish_in"]; f > 0 {
			c.Readings = append(c.Readings, contract.Reading{Label: "Finishes in", Value: num(f) + " min"})
		}
		slices.SortStableFunc(c.Readings, func(a, b contract.Reading) int { return boolRank(a.Bad) - boolRank(b.Bad) })
		out = append(out, c)
	}
	sortChecks(out)
	return out, nil
}

// linkCharts are the per-interface charts read for link.list, with what each counts.
var linkCharts = []struct{ prefix, label, info string }{
	{"net.", "Traffic", ""},
	{"net_errors.", "Errors", "frames the card rejected; a steady stream points at a cable, port or driver"},
	{"net_fifo.", "FIFO overflows", "the card's buffer overflowed; often the router's pause frames, harmless when traffic is fine"},
	{"net_drops.", "Drops", "packets the system dropped, usually because it was busy"},
}

// links reads traffic, errors, FIFO and drops per network interface.
func (n *Netdata) links(ctx context.Context) ([]contract.Check, error) {
	var prefixes []string
	for _, l := range linkCharts {
		prefixes = append(prefixes, l.prefix)
	}
	ids, err := n.chartIDs(ctx, prefixes...)
	if err != nil {
		return nil, err
	}
	vals, err := n.latestAll(ctx, ids)
	if err != nil {
		return nil, err
	}
	ifaces := map[string]bool{}
	for chart := range vals {
		if _, ifc, ok := strings.Cut(chart, "."); ok && ifc != "lo" {
			ifaces[ifc] = true
		}
	}
	out := []contract.Check{}
	for ifc := range ifaces {
		c := contract.Check{ID: ifc, Provider: "netdata", Name: ifc, Status: contract.CheckOK, Info: "Moving data without errors."}
		var bad []string
		for _, l := range linkCharts {
			dims, ok := vals[l.prefix+ifc]
			if !ok {
				continue
			}
			if l.prefix == "net." {
				rx, tx := math.Abs(dims["received"]), math.Abs(dims["sent"])
				c.Summary = fmt.Sprintf("↓%s ↑%s kb/s", num(math.Round(rx)), num(math.Round(tx)))
				c.Readings = append(c.Readings, contract.Reading{Label: "Traffic", Value: c.Summary})
				continue
			}
			total := 0.0
			for _, v := range dims {
				total += math.Abs(v)
			}
			r := contract.Reading{Label: l.label, Value: num(math.Round(total*10)/10) + "/s", Normal: "normal 0", Bad: total > 0}
			if r.Bad {
				bad = append(bad, strings.ToLower(l.label)+": "+l.info)
			}
			c.Readings = append(c.Readings, r)
		}
		if len(bad) > 0 {
			c.Status = contract.CheckWarning
			c.Info = "Right now: " + strings.Join(bad, "; ") + "."
		}
		slices.SortStableFunc(c.Readings, func(a, b contract.Reading) int { return boolRank(a.Bad) - boolRank(b.Bad) })
		out = append(out, c)
	}
	sortChecks(out)
	return out, nil
}

func boolRank(bad bool) int {
	if bad {
		return 0
	}
	return 1
}

// sortChecks puts critical, then warning, then ok, each by name.
func sortChecks(cs []contract.Check) {
	rank := map[contract.CheckStatus]int{contract.CheckCritical: 0, contract.CheckWarning: 1, contract.CheckOK: 2}
	slices.SortFunc(cs, func(a, b contract.Check) int {
		if d := rank[a.Status] - rank[b.Status]; d != 0 {
			return d
		}
		return strings.Compare(a.Name, b.Name)
	})
}
