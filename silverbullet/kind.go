package silverbullet

import (
	"path/filepath"
	"strings"

	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly-plugins/kit/source"
)

// Defaults is the config before config.json's "silverbullet" section is laid over it.
var Defaults = Config{DefaultList: "Inbox", FamilyPage: "boldly-test", WatchlistPage: "Watchlist"}

func init() {
	source.Register(source.Of(source.Spec[Config]{
		ID: "silverbullet", Title: "SilverBullet", Example: "http://server:3000",
		Default: Defaults,
		SetURL:  func(c *Config, url string) { c.URL = url },
		URL:     func(c Config) string { return c.URL },
		New: func(c Config, env source.Env) (provider.Provider, error) {
			if c.Versions == "" && env.Data != "" {
				// every page write keeps what was there, never in the repository
				c.Versions = filepath.Join(env.Data, "versions")
			}
			return New(c), nil
		},
		Probe: func(c Config) string {
			if c.URL == "" {
				return ""
			}
			return strings.TrimRight(c.URL, "/") + "/"
		},
	}))
}
