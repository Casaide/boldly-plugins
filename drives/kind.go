package drives

import (
	"github.com/casaide/boldly-plugins/kit/provider"
	"github.com/casaide/boldly-plugins/kit/source"
)

func init() {
	source.Register(source.Of(source.Spec[Config]{
		ID: "drives", Title: "Drives",
		Default: Config{Verb: "space"},
		New: func(c Config, env source.Env) (provider.Provider, error) {
			return New(c, env.Runner), nil
		},
	}))
}
