package netdata

import (
	"strings"

	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly-plugins/kit/source"
)

func init() {
	source.Register(source.Of(source.Spec[Config]{
		ID: "netdata", Title: "Netdata", Example: "http://server:19999",
		Default: Config{Poll: 2, AppsChart: "apps.cpu"},
		SetURL:  func(c *Config, url string) { c.URL = url },
		URL:     func(c Config) string { return c.URL },
		New:     func(c Config, _ source.Env) (provider.Provider, error) { return New(c), nil },
		Probe: func(c Config) string {
			if c.URL == "" {
				return ""
			}
			return strings.TrimRight(c.URL, "/") + "/api/v1/info"
		},
	}))
}
