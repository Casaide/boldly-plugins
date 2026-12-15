package silverbullet

import (
	"embed"
	"io/fs"
)

//go:embed routines/*.cue
var routines embed.FS

// Routines are the routines this plugin brings when it runs on its own: one .cue file each.
func Routines() fs.FS {
	sub, _ := fs.Sub(routines, "routines")
	return sub
}
