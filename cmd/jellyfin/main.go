// Command jellyfin is the jellyfin plugin as an executable, for Boldly's plugin folder or for sub.
// It's configured from the environment: JELLYFIN_URL, and JELLYFIN_CONFIG={"apiKey": "…"}.
package main

import (
	"github.com/casaide/boldly-plugins/jellyfin"
	"github.com/casaide/boldly-plugins/kit"
)

func main() { kit.Main("jellyfin", jellyfin.Stations()) }
