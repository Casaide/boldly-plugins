// Command silverbullet is the silverbullet plugin as an executable, for Boldly's plugin folder or for sub.
// It's configured from the environment: SILVERBULLET_URL, and SILVERBULLET_CONFIG={"token": "…"} if the space needs one.
package main

import (
	"github.com/casaide/boldly-plugins/kit"
	"github.com/casaide/boldly-plugins/silverbullet"
)

func main() { kit.Main("silverbullet", silverbullet.Routines()) }
