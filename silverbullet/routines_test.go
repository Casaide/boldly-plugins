package silverbullet

import (
	"testing"

	"github.com/casaide/boldly-plugins/kit/kittest"
)

// The routines this plugin brings check against its own verbs.
func TestRoutines(t *testing.T) {
	kittest.Routines(t, New(Config{URL: "http://silverbullet.example"}), Routines())
}
