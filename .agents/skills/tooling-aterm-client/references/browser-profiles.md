# Seat browser profiles

[`scripts/playwright_seat_profile.py`](../../../../scripts/playwright_seat_profile.py)
wraps a role's Playwright MCP server. A role's inventory entry runs it in front
of the server command: `playwright_seat_profile.py [--slots] -- npx ...`.

## Idle release

After 10 minutes with no browser call (`--idle-minutes`) the wrapper calls
`browser_close`, which releases the profile. The next browser call opens it
again, and under `--slots` frees the slot. Cookies and logins stay on disk. **Open pages do not**, including one left
waiting while somebody signs in by hand.

## Slots

With `--slots` a seat claims a profile on its **first browser call**, never at
start, so a seat that does not browse holds nothing. The claim is the first free
of the role's own profile (logins included), then `<userDataDir>-slot2`, `-slot3`
and on, held by a lock on `<directory>.lock`. When the claimed profile is not the
one the server was started on, the wrapper restarts the server onto it and
replays the MCP handshake, so the harness sees no break. The slot is freed once
the browser is closed and quiet, which is the idle close above, so a second seat
reaches the logged-in profile after the first has been idle. **A slot is
logged out**, and a seat keeps the one it claimed until it idles, so give slots
to a role whose work needs no sign-in.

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
