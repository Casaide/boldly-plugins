package jellyfin

import (
	"net/http"
	"strings"

	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly-plugins/kit/source"
)

func init() {
	source.Register(source.Of(source.Spec[Config]{
		ID: "jellyfin", Title: "Jellyfin", Example: "http://server:8096", Account: true,
		// one added in Settings has no server key: people work in it as their own accounts
		SetURL: func(c *Config, url string) { *c = Config{URL: url} },
		URL:    func(c Config) string { return c.URL },
		New:    func(c Config, _ source.Env) (provider.Provider, error) { return New(c), nil },
		Probe: func(c Config) string {
			if c.URL == "" {
				return ""
			}
			return strings.TrimRight(c.URL, "/") + "/System/Info/Public"
		},
	}))
}

// Routes serves the video streams, so a phone or TV plays them through Boldly.
func (j *Jellyfin) Routes() map[string]http.Handler {
	return map[string]http.Handler{StreamPrefix: j.Stream()}
}
