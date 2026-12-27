# Views and the shared browser

The side panel's Views and Browser tabs. Where they fit: [architecture.md](architecture.md).

## What a host offers

The side panel's Views and Browser tabs render from optional `views` and `browser` channels on `HostConnection`. `DaemonHost` offers `views` only when `welcome.features` lists `mcp-apps` ([contract](mcp-apps-gateway.md)), and subscribes to the `views` channel then. It maps `view`, `view_update` and `view_closed` onto the view events, and a `view_call` rides the typing guard like `input`. It offers `browser` once a welcome lists the `browser` feature ([the frames](browser.md)). A tab without its channel says the host does not carry it. The Mock host scripts only what the daemon does, so it has neither.

## Where a view shows (COI-3854)

A view opens in the transcript under the tool step that produced it (`src/lib/inline-views.ts`). A view carries no step id, so steps and views pair in order by server and tool, newest to newest. The Views tab keeps a view that has no step, such as one from before the transcript's window, or any view while the raw terminal is up, and says how many are in the transcript. Not yet proved on Android: no CI lane step shows a view.

## One sandboxed iframe per view

The MCP Apps spec asks a web host for a sandbox proxy on a second origin. This client is served by the daemon on one origin, so each view gets one iframe with `sandbox="allow-scripts"` and no `allow-same-origin`. That gives it an opaque origin, with no reach into this page, its storage, or the daemon socket. The view's `_meta.ui.csp` becomes a policy tag pinned first in its `<head>`, so it has no network unless it declared the domain. Messages are matched by the iframe's window, because an opaque origin has no name to check. The host side of the protocol is ext-apps' `AppBridge` with no MCP client, so every view call goes to the daemon gateway through `ViewBridge`'s handlers, and the sandbox-proxy hooks it also offers stay unused.

## A view loads on demand

`ViewsPanel` imports `AppView` with a dynamic `import()` once a session has a view, so AppBridge and its peers (ext-apps, the MCP SDK, zod) sit in their own chunk, and the two empty states never fetch it. A failed chunk fetch is cached by the browser for the life of the page, so the panel's error offers a reload, not a retry. The app-shell worker precaches the chunk with every other built file.

## The browser is a picture

The shared browser is the host's own Chromium, shown by CDP screencast. The pane draws each frame contained in its box and maps pointer and keys back to page pixels as CDP `Input` events. It sends them only from the screen holding control, and taking over from another screen is a forced take. Escape leaves the page, so the keyboard is never trapped in it. **Control is the person's until they hand it back (COI-4097).** A click on a page the seat is driving takes control and the bar says so, where it was once dropped in silence. The pane's watch is keyed on the seat id and nothing else, because a holder that unwatches hands control back at the daemon, and a roster push on a busy seat once did that every couple of seconds. The `browser-control-hold` jsdom journey holds control for 60 seconds with the seat's agent acting, and the mock models the daemon's refusals.

## Narrow screens

Below 1000px the side panel lies over the terminal, a bottom sheet on a phone and a drawer off the rail on a wider screen (COI-2506, COI-4717). It starts put away, and the page keeps that strip's height clear of the composer. Picking a tab raises the sheet up to the bottom of the seat bar, covering the view switch that is noise while the sheet is read, and picking the tab already showing, the chevron beside the tabs, or Escape (from the strip or the Messages and Views tabs, never from a shell or the remote page) puts it away. A question waiting on the seat puts it away too, since it sits at the foot of the terminal. Inside the sheet one 44px button names the tab showing and opens a menu of the rest, with each badge and "live" as a dot, so nothing has to fit 320px as a row (COI-4144). It stays in place while the composer holds focus or a draft, and it sits above `--bottom-clear`, the one bottom margin every bottom-pinned control uses because an Android WebView reports no inset under its gesture bar (`src/lib/bottom-clear.test.ts` refuses a raw inset). Its top twin is `--top-clear`. On a phone held upright or a touch tablet, the shell and every full-screen sheet start at least 16px below the edge, since a browser tab or a phone with no cutout reports no top inset. A desktop and a phone on its side keep the raw inset (COI-4138). On a phone on its side (reading mode, `layout.reading`) there is no strip: one 44px button inside the safe-area insets raises the panel over the whole terminal beside the 52px rail, only while open, and it survives a rotation. Raised either way, nothing of the seat shows beside or behind it (COI-3741). Rules: `src/lib/sheet.ts`.

The pane shows the followed tab's title and its place among the open pages, and announces a change. [browser.md](browser.md#what-the-client-shows) has the rest.
