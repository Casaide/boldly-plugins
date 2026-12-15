# Contract: webfin@0

webfin is a Jellyfin plugin that Claude learned from Jellyfin's web app alone, through the `web` driver (the accessibility tree, the way a screen reader reads it), without using Jellyfin's API. These rules hold it to the API's answers: the API is the oracle, and the routines never call it.

`live` asks both as things stand. `drifted` first changes Jellyfin's web app the way an update would (the library's "Play All" button becomes "Play everything"), then puts it back. Both need a real Jellyfin with a signed-in browser profile; they exit 77 ("can't run here") without one. See [../README.md](../README.md) for the setup.

## Events

| Event | Emitted by | Data | Means |
| --- | --- | --- | --- |
| `api.film` | api | `title`, `year`, `watched`, `started` | Jellyfin's API lists a film |
| `web.film` | web | `title`, `year`, `watched` | webfin-films read a film from the web app |
| `web.resume` | web | `title`, `year`, `watched` | webfin-resume read a started film from the web app |
| `web.failed` | web | `routine`, `reason` | a webfin routine stopped with an error |
| `fault.drift` | sim | `label`, `now` | the web app was changed under the routines |

## Rules

### WEBFIN-01: Every film the API lists is read from the web, with its year
- evidence: real-run
- scenario: live, drifted
- seeds: 1

```ruby check
forall api.film {title: $t, year: $y}:
  once web.film {title: $t, year: $y}
```

### WEBFIN-02: The web reading invents no films
- evidence: real-run
- scenario: live, drifted
- seeds: 1

```ruby check
api.film {title: $t} before web.film {title: $t}
```

### WEBFIN-03: How far each film has been watched matches the API, to the percent
- evidence: real-run
- scenario: live, drifted
- seeds: 1

```ruby check
forall api.film {title: $t, watched: $w}:
  expect web.film {title: $t, watched: $w}
```

### WEBFIN-04: Carry on watching lists exactly the started films
- evidence: real-run
- scenario: live, drifted
- seeds: 1

```ruby check
forall api.film {title: $t, started: true}:
  once web.resume {title: $t}
api.film {title: $t, started: true} before web.resume {title: $t}
```

### WEBFIN-05: Rehearsed offline, carry on watching offers the started films and nothing else
- evidence: determinism
- check: cmd ./evidently/twin.sh

## Bugs

| Bug | From | Caught by |
| --- | --- | --- |
| play-all-anchor | bugs/play-all-anchor.patch | WEBFIN-01 |

`play-all-anchor` is the recipe as first learned: it knew the Films page had loaded by waiting for the "Play All" button. `drifted` breaks it, and it fails saying `no button "Play All" on the page` rather than reading anything wrong. The repair waits for the page title, which is the library's own name.
