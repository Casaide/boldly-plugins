// Command jellyfin is the jellyfin plugin as an executable, for Boldly's plugin folder or for sub.
// `jellyfin routes 127.0.0.1:8788` serves its posters and streams instead, for a host to pass on.
// It's configured from the environment: JELLYFIN_URL, and JELLYFIN_CONFIG={"apiKey": "…"}.
package main

import (
	"github.com/casaide/boldly-plugins/jellyfin"
	"github.com/casaide/boldly-plugins/kit"
)

func main() { kit.Main("jellyfin", jellyfin.Routines()) }
