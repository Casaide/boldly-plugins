# boldly-plugins

<p>
  <img alt="licence: Apache-2.0" src="https://img.shields.io/badge/licence-Apache--2.0-E8785A">
  <img alt="Go 1.26" src="https://img.shields.io/badge/go-1.26-5CC8C0">
  <img alt="for Boldly and Subroutine" src="https://img.shields.io/badge/for-boldly%20%C2%B7%20subroutine-F2B33D">
  <img alt="status: experimental" src="https://img.shields.io/badge/status-experimental-D9A0A6">
</p>

Plugins for [Boldly](https://github.com/casaide/boldly) and [Subroutine](https://github.com/casaide/subroutine) that talk to real systems: a Jellyfin media server, a machine watched by Netdata, and notes kept in SilverBullet. Each one brings its verbs, how its things look, and the stations that go with them, so pointing Boldly at the folder they're installed in is the whole setup.

<p align="center">
  <img src="docs/stations.png" alt="Three phone screens in Boldly, all from these plugins against fake servers: Media with an episode playing on the living-room TV and a cartoon paused on a tablet; Machine with a critical disk-space alert and a CPU warning, each with Ack and Silence; Notes with six lists" width="880">
</p>

## Try it

```
GOBIN=~/.local/share/subroutine/plugins go install github.com/casaide/boldly-plugins/cmd/...@main
```

That puts a `jellyfin`, a `netdata` and a `silverbullet` executable in the folder Boldly and `sub` both look in. Each is configured from the environment, with `<NAME>_URL` for its address and `<NAME>_CONFIG` for the rest, as JSON:

```
export JELLYFIN_URL=http://nas:8096 JELLYFIN_CONFIG='{"apiKey": "…"}'
export NETDATA_URL=http://nas:19999
export SILVERBULLET_URL=http://nas:3000

sub run 'alert.list > list.where field=status op="=" value=critical > list.count'
go run github.com/casaide/boldly/cmd/boldly@latest -demo=false
```

The first line counts the critical alerts on the machine, and the second opens Boldly with the Media, Machine and Notes stations from the screenshot. A plugin whose system isn't set up, or doesn't answer, says it's away (exit 75) rather than failing, so you can install all three and only configure the ones you have.

**Why environment variables?** Because they're the one thing every way of starting a plugin passes on (a shell, `sub`, Boldly, systemd, a container), and it keeps keys out of files that end up in a repo. The JSON has the same fields as each plugin's `Config` in Go.

## What's here

| Plugin | What it can do | Brings |
| :-- | :-- | :-- |
| [`jellyfin`](jellyfin) | Films, series, music, home videos and photos; what's playing where, with pause, resume and stop; play on a TV; watched, favourites and resume points per person; streams that go through Boldly, so a phone plays without reaching Jellyfin itself | Media station |
| [`netdata`](netdata) | Raised alerts, with acks and silences kept in a file you name (`"state"` in its config); CPU, load and RAM, now and over time; top processes; disks from their SMART counters, explained in words; RAID arrays and network links | Machine station and the alert bar |
| [`silverbullet`](silverbullet) | Pages as notes; tasks anywhere in the space, with due dates and tags; lists you can add to, tick, edit, reorder and delete from, with every change undoable from the page's earlier versions; collections kept as lists, such as a watch list | Notes station |
| [`drives`](drives) | Free space on each drive, from any plugin that reports it (`df` over SSH, say, when Netdata's sandbox hides the real mounts) | |
| [`probe`](probe) | Whether each service answers, and how fast | |

The Go packages work in-process too, for an app that would rather not start a process per call (a phone, say): `kit.Func(jellyfin.New(cfg))` is the same plugin as the executable, minus the process.

**Why do the plugins explain things?** Because a raw SMART counter means nothing to nearly everyone. The Netdata plugin says "8 pending sectors: sectors the drive could not read and is waiting to remap. Normal is 0. A count that rises means the drive is failing", and that sentence is what shows under the Disks key, in the composer and in `sub`'s output, so nobody has to go and look it up.

**Why does a plugin carry its stations?** Because a source without its screens is only half added. The stations are ordinary [Subroutine](https://github.com/casaide/subroutine) routines in each plugin's `stations/` folder, so you can open them in Boldly and change them, or ignore them and build your own from the same verbs.

## How a Go plugin is made

Every plugin here is a Go provider: a type that says which verbs it offers and answers them, with the params and results as Go types from [`kit/contract`](kit/contract). [`kit`](kit) turns one into a Subroutine plugin, writing its CUE manifest from those types plus [`kit/builtin.cue`](kit/builtin.cue) (titles, shapes and how each kind of thing looks), and `kit.Main` makes it an executable. This is the whole of [`cmd/jellyfin`](cmd/jellyfin/main.go):

```go
package main

import (
	"github.com/casaide/boldly-plugins/jellyfin"
	"github.com/casaide/boldly-plugins/kit"
)

func main() { kit.Main("jellyfin", jellyfin.Stations()) }
```

**Why a shared contract rather than a manifest per plugin?** Because a film is a film whichever server it's on. When two sources agree on what `media` and `task` look like, a routine written against one works with the other, the composer offers the same keys for both, and a collection (a watch list kept in your notes, say) can hold things from either.

[`fakes`](fakes) is a fake Jellyfin, Netdata and SilverBullet in one HTTP handler, with documented response shapes, 800-odd generated films, simulated CPU, a degraded RAID mirror, a dying disk and a notes space kept in memory. The tests run against it, and so did the screenshot. [`kit/kittest`](kit/kittest) checks that a plugin's manifest compiles and that every station it brings loads against its own verbs.

## Status

Experimental. These came out of a private project where they've been running against real servers for a while, and they still carry its shape: one Go module for all of them (they share `kit`, and none of them needs much else), and a contract that's bigger than any one plugin needs. A plugin written from scratch today would use Subroutine's [`plugin`](https://github.com/casaide/subroutine/tree/main/plugin) SDK directly, which is where these are heading.

Next up: plugins that bring their own views as well as their verbs, and a twin for each plugin, so routines that use them can be rehearsed with `sub test`.

## Licence

[Apache-2.0](LICENSE).
