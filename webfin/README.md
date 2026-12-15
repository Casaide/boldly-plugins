# webfin

Jellyfin, learned from its web app alone. Claude read Jellyfin's pages through the [`web`](../web) driver (the accessibility tree, the way a screen reader reads them), and wrote two routines, without using Jellyfin's API at all:

- [`films.cue`](films.cue): `webfin-films`, every film in a library, with its year and how far it's been watched (percent).
- [`resume.cue`](resume.cue): `webfin-resume`, the films someone has started and not finished.

It's a spike for one question: can a plugin learned from a website's UI be trusted? Jellyfin is a good first target because it *has* an API, so the API can act as the oracle.

## How it's checked

| What | Where | Needs |
| --- | --- | --- |
| The routines agree with Jellyfin's API on every film, year and watched percent, and on which films are started | [`evidently/contract.md`](evidently/contract.md), scenario `live` | A real Jellyfin |
| …still, after Jellyfin's web app changes under them | scenario `drifted` | A real Jellyfin in Docker |
| Rehearsed offline against a twin of the driver: started films offered, unstarted ones never, nothing offered if the site can't be read | [`webfin.test.cue`](webfin.test.cue) (`sub test`) | Nothing |
| The recipe as first learned (waiting for a "Play All" button) fails loudly when that label changes | `bugs/play-all-anchor.patch`, caught by WEBFIN-01 | A real Jellyfin in Docker |

To run the real ones from this folder, start a throwaway Jellyfin with five short test films and sign the driver in:

```
export SUB=$(which sub) SUB_PLUGINS=~/.local/share/subroutine/plugins WEB_STATE=/tmp/webfin-browser
eval "$(evidently/jellyfin.sh)"
evidently run evidently
```

Without that setup, the scenarios exit 77 ("can't run here").

## What the spike found

- Reading works and agrees with the API exactly: five films, years, and watched percents (33 and 71).
- Jellyfin's pages are flat: a card's image, progress bar, title and year sit side by side, not grouped. `web.records` reads that shape generically (a new record at each image).
- Where a page exposes something matters. The Films page gives each part-watched film a `progressbar` with its percent; the home page's Continue Watching row draws the same bar with no role, so a screen reader (and webfin) can't see it there.
- The first recipe knew the page had loaded by waiting for the "Play All" button. Relabelling that button made it fail with `no button "Play All" on the page`, not read anything wrong. The repair waits for the page title, which is the library's own name.
- A signed-out browser shows up as `no link "Films" on the page`. A routine has no way yet to say "needs sign-in" instead.
