# survey

What a machine can do, and what the machines around it serve, so Boldly can use them.

| Verb | Tier | What it does |
| --- | --- | --- |
| `machine.look` | read | This machine: system, processor, memory, hardware video |
| `server.list` | read | Every port this machine listens on, asked what it is (Jellyfin, Netdata, SSH, a web page called …), who can reach it, and the plugin that can use it |
| `tool.list` | read | The useful tools on the path (ffmpeg, nmap, exiftool, smartctl, …) with versions; `all: true` lists every program |
| `app.list` | read | Installed apps (`/Applications`, desktop entries, Flatpaks, Snaps) |
| `peer.list` | read | The machines on the tailnet, from `tailscale status` |
| `peer.scan` | read | What a tailnet machine serves: nmap when it's here (connect scan, its quick service guess), plain connections when it isn't, then each port asked what it is. Refuses anything that isn't this machine or on its tailnet |
| `tool.read` | read | Runs a tool known to only read, and turns its output into rows with a pattern |
| `tool.run` | act | Runs any tool on the path the same way (no shell: a program's name and its args) |

Every tool and server carries `use`: `plugin jellyfin`, `routines nmap-ports`, or `not yet`. That's the map of what's here and whether Boldly knows how to work with it.

## Rough copies, then plugins

A tool no plugin knows can still be used: `tool.run` runs it and a pattern with named groups turns each line of output into a row, so ordinary routines can be built on it. [`routines/nmap-ports.cue`](routines/nmap-ports.cue) is one, the open ports on a machine from nothing but nmap and a pattern. `peer.scan` is the same job done properly by a plugin: it reads nmap's XML rather than its screen output, names what answers, says which plugin can use it, keeps to the tailnet, and is a read rather than an act.

So a tool goes from `not yet`, to `routines …` (someone built on it), to `plugin …` (someone wrote it properly) as it earns its keep.

## Running

```
go build -o ~/.local/share/subroutine/plugins/survey ./cmd/survey
echo '{"verb":"server.list"}' | ~/.local/share/subroutine/plugins/survey
```

`SURVEY_CONFIG='{"routines": ["~/routines"]}'` names folders of routines, so `tool.list` can say which tools they use.

It only reads: nothing is installed or changed, servers are asked for a page or two at most, and a scan never leaves the tailnet. Run as a person it sees which program holds a port only for that person's own programs.
