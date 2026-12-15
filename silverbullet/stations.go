package silverbullet

import (
	"embed"
	"io/fs"
)

//go:embed stations/*.cue
var stations embed.FS

// Stations are the routines this plugin brings when it runs on its own: one .cue file each.
func Stations() fs.FS {
	sub, _ := fs.Sub(stations, "stations")
	return sub
}
