package netdata

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/casaide/boldly-plugins/fakes"
	"github.com/casaide/boldly-plugins/kit/contract"
)

func TestDiskName(t *testing.T) {
	for in, want := range map[string]string{
		"ST2000DM008_2UB102-ZK30AB12":               "ST2000DM008 AB12",
		"Samsung_SSD_840_EVO_120GB-S1D5NXAF000001T": "Samsung SSD 001T",
		"WDC_WD30EFRX_68EUZN0-WD_WCC4N1234567":      "WDC WD30EFRX 4567",
		"plain":                                     "plain",
	} {
		if got := DiskName(in); got != want {
			t.Errorf("DiskName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestChecks(t *testing.T) {
	n := setup(t, false)
	disks := do(t, n, contract.DiskList, contract.NoParams{}).Checks
	if len(disks) != 2 || disks[0].ID != fakes.DiskBad || disks[0].Status != contract.CheckWarning || disks[0].Summary != "8 pending" ||
		!disks[0].Readings[0].Bad || disks[1].Summary != "36 °C" {
		t.Errorf("disks = %+v", disks)
	}
	arrays := do(t, n, contract.ArrayList, contract.NoParams{}).Checks
	if len(arrays) != 2 || arrays[0].Name != "md126" || arrays[0].Status != contract.CheckCritical || arrays[0].Summary != "1/2 disks" {
		t.Errorf("arrays = %+v", arrays)
	}
	links := do(t, n, contract.LinkList, contract.NoParams{}).Checks
	if len(links) != 1 || links[0].Status != contract.CheckWarning || links[0].Summary != "↓1200 ↑340 kb/s" {
		t.Errorf("links = %+v", links)
	}
}

func TestMarks(t *testing.T) {
	n := setup(t, true)
	n.cfg.State = filepath.Join(t.TempDir(), "state.json")
	os.WriteFile(n.cfg.State, []byte(`{"look": "dark"}`), 0o600)
	id := do(t, n, contract.AlertList, contract.NoParams{}).Alerts[0].ID
	yes, h := true, 8
	if _, err := n.Do(t.Context(), contract.AlertUpdate, contract.AlertUpdateParams{ID: id, Ack: &yes, SilenceHours: &h}); err != nil {
		t.Fatal(err)
	}
	a := do(t, n, contract.AlertList, contract.NoParams{}).Alerts[0]
	if !a.Acked || a.SilencedUntil == nil {
		t.Errorf("after update: %+v", a)
	}
	if b, _ := os.ReadFile(n.cfg.State); !strings.Contains(string(b), `"look": "dark"`) || !strings.Contains(string(b), a.Name+"."+a.Subject) {
		t.Errorf("state file = %s", b)
	}
	if _, err := n.Do(t.Context(), contract.AlertUpdate, contract.AlertUpdateParams{ID: "nope", Ack: &yes}); err == nil {
		t.Error("unknown alert updated")
	}
	// Clear shows every alert again, and keeps the rest of the state file.
	if _, err := n.Do(t.Context(), contract.AlertClear, contract.NoParams{}); err != nil {
		t.Fatal(err)
	}
	if a := do(t, n, contract.AlertList, contract.NoParams{}).Alerts[0]; a.Acked || a.SilencedUntil != nil {
		t.Errorf("after clear: %+v", a)
	}
	if b, _ := os.ReadFile(n.cfg.State); !strings.Contains(string(b), `"look": "dark"`) {
		t.Errorf("state file = %s", b)
	}
}
