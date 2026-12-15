package provider

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/casaide/boldly-plugins/kit/contract"
)

type routed struct{}

func (routed) Name() string                                   { return "routed" }
func (routed) Configured() bool                               { return true }
func (routed) Status(context.Context) contract.ProviderStatus { return contract.ProviderStatus{} }
func (routed) Provides() []contract.CapabilityID              { return nil }
func (routed) Poll() time.Duration                            { return 0 }
func (routed) Do(context.Context, contract.CapabilityID, contract.Params) (contract.Value, error) {
	return contract.Value{}, nil
}

func (routed) Routes() map[string]http.Handler {
	return map[string]http.Handler{"/stream/x/": http.NotFoundHandler()}
}

// A provider can serve its own pages, e.g. a media server's video streams.
func TestRoutes(t *testing.T) {
	r := NewRegistry(routed{})
	if _, ok := r.Routes()["/stream/x/"]; !ok || len(r.Routes()) != 1 {
		t.Fatalf("routes = %v", r.Routes())
	}
}
