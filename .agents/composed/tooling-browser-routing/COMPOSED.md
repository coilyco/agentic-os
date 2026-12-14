---
name: tooling-browser-routing
description: Route browser work across in-app and Playwright surfaces. Triggers - browser automation, UI testing, screenshots, no browser available, browser not installed, browser disconnected, transport closed.
---

# Browser automation routing

Choose the browser surface before making a connection attempt. A transport is
not a browser by itself, and a failed transport should not consume repeated
retries while a purpose-built Playwright surface is available.

## Selection order

1. When the user explicitly names the in-app Browser, Chrome, Edge, or an
   existing signed-in browser, use that exact surface and follow its skill. Do
   not substitute another browser without the user's approval.
2. For generic coding-agent browser work, use Playwright CLI only when the
   harness already exposes its installed skill and a governed command surface.
   Do not install or bootstrap it ad hoc during an unrelated task.
3. Otherwise use the Playwright MCP server connected to this seat. It is the
   default for localhost, local development, screenshots, and page inspection,
   though a server hosted away from the seat cannot reach the seat's localhost.
   Where the MCP inventory carries one per role, use `playwright_<role>` for your
   own role and never another's. A per-role profile keeps cookies, logins, and
   tabs across restarts, so it is not a clean context.
4. There is no second server to fall back to. When yours is missing or fails,
   report that as the blocker.

## Recovery

`Browser is already in use` means another process holds the profile, usually a
second seat of your role, so a retry fails the same way. On a treehouse host, run
`treehouse browser holders <role>` to see which seat holds it, since when, and
whether it is idle, then ask that seat to run `browser_close`.

The Node-backed JavaScript runtime is only the transport for the in-app Browser
or browser-extension plugin. Do not use it to import standalone Playwright or
to improvise a browser.

When the user did not explicitly select that browser and its runtime reports no
available browsers, perform the plugin's required single discovery or
troubleshooting check, then stop retrying and continue with the selection order
above. Do not reset the runtime, repeat browser discovery, or abandon the task
before trying an available Playwright surface.

If the Playwright server fails once for any other reason, report the concrete
blocker instead of going back to the unavailable browser transport.

## CLI admission

Playwright's upstream guidance favors CLI and skills for token-efficient
coding-agent workflows, while retaining MCP for persistent exploratory loops.
That efficiency claim does not prove local reliability. Admit CLI as the
generic default only after its package, browser binaries, skill projection,
command rules, and representative success and recovery paths are installed
and verified on the execution surfaces that will use it.
