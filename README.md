# boldly-plugins

<p>
  <img alt="licence: Apache-2.0" src="https://img.shields.io/badge/licence-Apache--2.0-555">
  <img alt="Go 1.26" src="https://img.shields.io/badge/go-1.26-555">
  <img alt="for Boldly and Subroutine" src="https://img.shields.io/badge/for-boldly%20%C2%B7%20subroutine-555">
  <img alt="status: experimental" src="https://img.shields.io/badge/status-experimental-555">
</p>

Plugins for [Boldly](https://github.com/casaide/boldly) and [Subroutine](https://github.com/casaide/subroutine) that reach real systems: a Jellyfin media server, a machine watched by Netdata, notes kept in SilverBullet, and any website through its accessibility tree. Each one brings what its system can do as typed verbs that say whether they read or act, what its things are (a film has a title, a year and how far you got), and routines made of those verbs, so installing it is the whole setup. None of them draws anything; that's up to whatever app uses them.

## Try it

```
GOBIN=~/.local/share/subroutine/plugins go install github.com/casaide/boldly-plugins/cmd/...@main
```

That puts a `jellyfin`, a `netdata`, a `silverbullet` and a `survey` executable in the folder `sub` and `boldly` both look in. Each is configured from the environment, with `<NAME>_URL` for its address and `<NAME>_CONFIG` for the rest, as JSON:

```
export JELLYFIN_URL=http://nas:8096 JELLYFIN_CONFIG='{"apiKey": "…"}'
export NETDATA_URL=http://nas:19999
export SILVERBULLET_URL=http://nas:3000

sub run 'alert.list > list.where field=status op="=" value=critical > list.count'
go run github.com/casaide/boldly/cmd/boldly@main open machine
```

The first line counts the critical alerts on the machine. The second opens the `machine` routine the Netdata plugin brings, to show which verbs it's made of. A plugin whose system isn't set up, or doesn't answer, says it's away (exit 75) rather than failing, so you can install all three and only configure the ones you have.

**Why environment variables?** Because they're the one thing every way of starting a plugin passes on (a shell, `sub`, Boldly, systemd, a container), and it keeps keys out of files that end up in a repo. The JSON has the same fields as each plugin's `Config` in Go.

## What's here

| Plugin | What it can do | Routines it brings |
| :-- | :-- | :-- |
| [`jellyfin`](jellyfin) | Films, series, music, home videos and photos; what's playing where, with pause, resume and stop; play on a TV; watched, favourites and resume points per person; streams that go through the host, so a phone plays without reaching Jellyfin itself, and one stream made for a TV (`tv`) | `media` |
| [`netdata`](netdata) | Raised alerts, with acks and silences kept in a file you name (`"state"` in its config); CPU, load and RAM, now and over time; top processes; disks from their SMART counters, explained in words; RAID arrays and network links | `machine`, `alerts` |
| [`silverbullet`](silverbullet) | Pages as notes; tasks anywhere in the space, with due dates and tags; lists you can add to, tick, edit, reorder and delete from, with every change undoable from the page's earlier versions; collections kept as lists, such as a watch list | `notes` |
| [`cast`](cast) | The TVs on the local network that play streams (DLNA, built into most Samsung, LG, Sony and Panasonic TVs, no app needed): find them, send one a video, pause, seek, stop and follow it. The video goes through this device, so a TV plays from a house it can't reach. In process: `cast.New(opts).Plugin()` | |
| [`drives`](drives) | Free space on each drive, from any plugin that reports it (`df` over SSH, say, when Netdata's sandbox hides the real mounts) | |
| [`phone`](phone) | A phone as plugins: Wi-Fi, Bluetooth, NFC, speech, torch, location, sensors, sound, screen, battery, notifications. In process: on the phone (the Helm app) through its Bridge; anywhere else the verbs are known but run only on the phone | `phone`, `torch` |
| [`probe`](probe) | Whether each service answers, and how fast | |
| [`survey`](survey) | What a machine can do: its servers (named, with the plugin that can use each), tools, apps, and what its tailnet machines serve; any tool as a verb, so routines can be built on tools no plugin knows | `survey`, `nearby` |
| [`web`](web) | Any website, through one real Chrome and the page's accessibility tree: open, look, read, follow, fill and press, by role and name rather than CSS selectors | |
| [`webfin`](webfin) | Jellyfin again, learned by Claude from its web pages alone, with no API: proof that `web` can turn a site into verbs | `films`, `resume` |

The Go packages work in-process too, for an app that would rather not start a process per call (a phone, say): `kit.Func(jellyfin.New(cfg))` is the same plugin as the executable, minus the process.

**Why do the plugins explain things?** Because a raw SMART counter means nothing to nearly everyone. The Netdata plugin says "8 pending sectors: sectors the drive could not read and is waiting to remap. Normal is 0. A count that rises means the drive is failing", and that sentence comes back with the result, so whatever shows it (an app, `sub`'s output, Claude) can say it without anyone going to look it up.

**Why does a plugin carry routines?** Because a source without its actions is only half added. They're ordinary [Subroutine](https://github.com/casaide/subroutine) routines in each plugin's `routines/` folder, so you can open them and change them, or ignore them and build your own from the same verbs. Their `place` is a word for the app that shows them; the plugins give it no meaning.

## How a Go plugin is made

Every plugin here is a Go provider: a type that says which verbs it offers and answers them, with the params and results as Go types from [`kit/contract`](kit/contract). [`kit`](kit) turns one into a Subroutine plugin, writing its CUE manifest from those types plus [`kit/builtin.cue`](kit/builtin.cue) (titles, shapes and how each kind of thing looks), and `kit.Main` makes it an executable. This is the whole of [`cmd/jellyfin`](cmd/jellyfin/main.go):

```go
package main

import (
	"github.com/casaide/boldly-plugins/jellyfin"
	"github.com/casaide/boldly-plugins/kit"
)

func main() { kit.Main("jellyfin", jellyfin.Routines()) }
```

**Why a shared contract rather than a manifest per plugin?** Because a film is a film whichever server it's on. When two sources agree on what `media` and `task` look like, a routine written against one works with the other, an app offers the same actions for both, and a collection (a watch list kept in your notes, say) can hold things from either.

[`fakes`](fakes) is a fake Jellyfin, Netdata and SilverBullet in one HTTP handler, with documented response shapes, 800-odd generated films, simulated CPU, a degraded RAID mirror, a dying disk and a notes space kept in memory. The tests run against it. [`kit/kittest`](kit/kittest) checks that a plugin's manifest compiles and that every routine it brings loads against its own verbs.

## Status

Experimental. These came out of a private project where they've been running against real servers for a while, and they still carry its shape: one Go module for all of them (they share `kit`, and none of them needs much else), and a contract that's bigger than any one plugin needs. A plugin written from scratch today would use Subroutine's [`plugin`](https://github.com/casaide/subroutine/tree/main/plugin) SDK directly, which is where these are heading.

Next up: more of the web driver (apps learned from their pages, like `webfin`), and a twin for each plugin, so routines that use them can be rehearsed with `sub test`.

## Licence

[Apache-2.0](LICENSE).
