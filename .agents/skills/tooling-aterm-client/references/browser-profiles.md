# Seat browser profiles

[`scripts/playwright_seat_profile.py`](../../../../scripts/playwright_seat_profile.py)
wraps a role's Playwright MCP server. A role's inventory entry runs it in front
of the server command: `playwright_seat_profile.py [--slots] -- npx ...`.

## Idle release

After 10 minutes with no browser call (`--idle-minutes`) the wrapper calls
`browser_close`, which releases the profile. The next browser call opens it
again. Cookies and logins stay on disk. **Open pages do not**, including one left
waiting while somebody signs in by hand.

## Slots

With `--slots` each further seat of the role gets `<userDataDir>-slot2`,
`-slot3` and on. **A new slot is logged out**, so give slots to a role whose work
needs no sign-in. The first seat to start gets the role's own profile, logins
included, whether or not it browses. A slot is held for the life of the server
by a lock on `<directory>.lock`, and is reused after.

## Linux hosts

A config naming a macOS profile
(`/Users/<name>/Library/Application Support/<app>/<role>`) keeps it under
`$XDG_DATA_HOME/<app>/<role>` on Linux, by default `~/.local/share`. It starts
logged out. macOS and every other path are used as written.

## What it leaves alone

A server pointed at a browser over CDP, an isolated config, and Windows run the
server command unwrapped. The treehouse streamed browser still takes the role's
own profile. `treehouse browser holders` lists a held slot as `<role>-slotN`, and
[lockouts are counted](browser-lockouts.md) as before.
