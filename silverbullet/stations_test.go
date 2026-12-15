package silverbullet

import (
	"testing"

	"github.com/casaide/boldly-plugins/kit/kittest"
)

// The stations this plugin brings check against its own verbs.
func TestStations(t *testing.T) {
	kittest.Stations(t, New(Config{URL: "http://silverbullet.example"}), Stations())
}
