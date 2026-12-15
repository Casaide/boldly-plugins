package probe

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/casaide/boldly-plugins/kit/contract"
)

func TestProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/broken" {
			http.Error(w, "no", http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	p := New([]Target{{"Up", srv.URL + "/"}, {"Broken", srv.URL + "/broken"}, {"Gone", "http://127.0.0.1:1/"}})
	v, err := p.Do(t.Context(), contract.ServiceList, contract.NoParams{})
	if err != nil {
		t.Fatal(err)
	}
	c := v.Checks
	if len(c) != 3 || c[0].Status != contract.CheckOK || c[1].Status != contract.CheckCritical || c[2].Summary != "down" {
		t.Errorf("checks = %+v", c)
	}
	// The answer says what normal is, and is bad when it is not.
	if r := c[1].Readings[0]; r.Normal != "normal below 500" || !r.Bad || c[0].Readings[0].Bad {
		t.Errorf("answer readings %+v %+v", c[0].Readings[0], r)
	}
	if New(nil).Configured() {
		t.Error("no targets is configured")
	}
}
