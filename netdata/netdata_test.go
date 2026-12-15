package netdata

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/casaide/boldly-plugins/fakes"
	"github.com/casaide/boldly-plugins/kit/contract"
)

func setup(t *testing.T, alert bool) *Netdata {
	srv := httptest.NewServer(fakes.New(alert).Handler())
	t.Cleanup(srv.Close)
	return New(Config{URL: srv.URL + fakes.Netdata})
}

func do(t *testing.T, n *Netdata, id contract.CapabilityID, p contract.Params) contract.Value {
	t.Helper()
	v, err := n.Do(context.Background(), id, p)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestStatus(t *testing.T) {
	st := setup(t, false).Status(context.Background())
	if st.State != contract.ProviderOK || st.Detail != "v1.44.3" || len(st.Provides) != 9 {
		t.Errorf("status = %+v", st)
	}
	if st := New(Config{}).Status(context.Background()); st.State != contract.ProviderUnconfigured {
		t.Errorf("empty url status = %+v", st)
	}
}

func TestSeries(t *testing.T) {
	s := do(t, setup(t, false), contract.MetricSeries, contract.MetricParams{Name: contract.MetricCPU, Seconds: 30}).Series
	if len(s.Times) != 30 || s.Dimensions[5].Name != "user" || !s.Stacked || len(s.Dimensions[5].Values) != 30 || s.Unit != "%" {
		t.Fatalf("series = %d times, dims %+v", len(s.Times), s.Dimensions[0])
	}
	if s.Times[0] >= s.Times[29] {
		t.Error("times should be oldest first")
	}
}

func TestMetrics(t *testing.T) {
	n := setup(t, false)
	for _, name := range []contract.MetricName{contract.MetricCPU, contract.MetricRAM, contract.MetricLoad} {
		m := do(t, n, contract.MetricGet, contract.MetricParams{Name: name}).Metric
		if m.Name != name || m.Value <= 0 || m.Value > 100 {
			t.Errorf("%s = %+v", name, m)
		}
	}
	if _, err := n.Do(context.Background(), contract.MetricGet, contract.MetricParams{Name: "disk"}); err == nil {
		t.Error("unknown metric should fail")
	}
}

func TestProcesses(t *testing.T) {
	p := do(t, setup(t, false), contract.ProcessList, contract.LimitParams{Limit: 3}).Processes
	if len(p) != 3 || p[0].ID != "ffmpeg" || p[0].CPU < p[1].CPU {
		t.Errorf("top processes = %+v", p)
	}
}

func TestAlerts(t *testing.T) {
	if a := do(t, setup(t, false), contract.AlertList, contract.NoParams{}).Alerts; len(a) != 0 || a == nil {
		t.Errorf("expected an empty list, got %#v", a)
	}
	a := do(t, setup(t, true), contract.AlertList, contract.NoParams{}).Alerts
	if len(a) != 2 || a[0].Status != contract.AlertCritical || a[1].Name != "10min_cpu_usage" || a[0].Subject != "disk_space._mnt_media" {
		t.Errorf("alerts = %+v", a)
	}
}
