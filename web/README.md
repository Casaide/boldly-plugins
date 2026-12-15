# web

A Subroutine driver plugin for any website. It drives one real Chrome and reads and works pages through the **accessibility tree**, the way a screen reader does: every element is named by its role and accessible name (`button "Sign In"`, `link "Films"`), never by CSS selectors or screen positions. Role and name are what a site keeps when it redesigns, because they're what its users with screen readers rely on.

On its own it's a remote control for any site. Its real job is to be the floor that **learned app plugins** stand on: Claude explores a site once with `web.look`, then writes ordinary routines over these verbs (see [`../webfin`](../webfin) for Jellyfin). Those routines run with no AI involved, and are tested like any other.

| Verb | Tier | What it does |
| --- | --- | --- |
| `web.open` | read | Go to a web address |
| `web.look` | read | The page as an indented outline of roles and names: what Claude reads while learning |
| `web.read` | read | Every element of a role (and name), with the text inside each |
| `web.records` | read | A run of repeated things laid out flat (cards, rows): each `start_role` node opens a record, each field is the first node of its role after it |
| `web.wait` | read | Wait until an element is there, or fail saying what wasn't |
| `web.follow` | read | Press a link or tab: only goes somewhere |
| `web.fill` | read | Type into a field (nothing is sent until something is pressed) |
| `web.press` | act | Press anything: might do something, so `sub try` holds it back |

Every element can be narrowed with `contains`, `nth`, and `within_role`/`within_name`.

## Running

```
go build -o ~/.local/share/subroutine/plugins/web .
echo '{"verb":"web.open","params":{"url":"https://example.com"}}' | ~/.local/share/subroutine/plugins/web
echo '{"verb":"web.look","params":{}}' | ~/.local/share/subroutine/plugins/web
```

The plugin runs once per call, but the browser doesn't: the first call starts Chrome with its own profile, and later calls attach to it over the DevTools protocol, so a sign-in and the page you're on carry over between calls. The person signs in themselves (in the window with `WEB_HEADED=1`, or with `web.fill`), the same as in their own browser.

| Variable | Default | |
| --- | --- | --- |
| `WEB_STATE` | `~/.local/state/boldly/web` | The browser profile and which page is in use |
| `WEB_CHROME` | `chromium`, `google-chrome`, … on the path | The browser to run |
| `WEB_HEADED` | unset | `1` shows the browser window |

Pure Go ([chromedp](https://github.com/chromedp/chromedp)), no Node or Playwright, so it runs on a server, a Mac or a Pi with Chrome or Chromium on it. `go test ./...` covers the tree reading (finding by role and name, scoping, records, the outline).

## What it isn't

It acts as the signed-in person, at their pace, in their own session, so it's their interface to the site and not a bot. It never gets past bot checks or CAPTCHAs: if a site asks, the person answers it. Sites whose terms forbid this kind of access are better reached some other way.
