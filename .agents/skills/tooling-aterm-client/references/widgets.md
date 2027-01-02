# Seat widgets

The owner asks a seat for a widget, and it shows as a tile in the client and on the Android home screen (COI-4938). The client decodes and draws it from `aterm-client/src/lib/widgets.ts`, and the daemon keeps it (COI-4939). Android draws them on the home screen (COI-4940). The design and the reasons are on COI-4938.

## Format: `treehouse.widget.v1`

A definition is `{format, title, source, every?, blocks, link?}`. It is data, never code, so one definition draws the same on every client.

* **source** - `{kind: "push"}` when a seat writes the data, `{kind: "url", url}` when the daemon fetches it, or `{kind: "mcp", server, tool, arguments}` when the daemon calls a tool. An `mcp` tool must be annotated read-only, on an mcp-beaver server in the scope of the role that last saved the widget (COI-4941).
* **every** - `15m` to `24h`, as minutes or hours.
* **link** - opens on a tap. https only, with no user name or password.

## Blocks

At most 8 blocks. An unknown type is skipped, and a widget with none left says it needs a newer Treehouse.

* **stat** - `{label, value}`.
* **text** - `{text}`.
* **rows** - `{each, title, detail?, max?}`. `each` is a path to a list, and `title` and `detail` bind against one item. At most 8 rows, and the rest are counted.
* **progress** - `{label, value, of}`. The bar is clamped to 0 through 1, and there is no bar unless both are numbers and `of` is above 0.

## Bindings

* `{a.b}` is a path through an object's own keys. `{.}` is the item itself, for a list of plain values.
* Text, numbers and booleans (`yes` and `no`) print. Anything else prints `-`.
* No expressions, conditions or formatting. The writer of the data formats it.
* Every value is one line of plain text, with control and direction characters removed, cut to 200 characters.

## The line under a tile, worst first

1. `This widget needs a newer Treehouse`
2. `Could not update // no data yet`. In place of `Could not update`, the daemon's `error` `not_allowed` reads `Not allowed to update`, and `off` reads `Updates are off on this host`
3. `Seat ended // no data arrived`
4. `Waiting for first data`
5. `Could not update // as of 14:05`
6. `Seat ended, no new data // as of 14:05`
7. `Old // as of 14:05`, past twice `every`
8. `as of 14:05`, with the date first when it is not today

A seat's end stops only a `push` widget, since the daemon reads the other two itself. No block draws before first data.

## Tiles

The tiles sit on the overview, between the waiting pages and the seat groups. With no widgets there is no section, and a daemon without the `widgets` welcome feature shows none. A read-only device has no overview, so they sit on the host page, without **Remove**.

* **Set** - each entry is `{id, definition, data, data_at, failed_at, error, session, seat_ended}`.
* **Remove** - sent only after the person confirms. A new set answers it, or an `error` echoing `id`.

To see every tile state without a daemon, run the dev server with `?widgets=fixtures` and pick the Mock host. The frames are in `aterm-client/src/testing/widget-frames.ts`.

## The daemon

`widgets.json` sits beside `pins.json`, at most 16 a host, and a widget outlives its seat.

* **Seat verbs** - `treectl widget save|data|list|remove`, or MCP `save_widget`, `set_widget_data`, `list_widgets`, `remove_widget`.
* **GET /widgets** answers the `widgets` frame as JSON, for a device with no socket. Every listener admits it as it admits the socket, with no unlock and no CORS header.
* **Ownership** - the seat that last wrote it, while live. After that any seat may, and the writer takes it over.
* **Frames** - welcome feature `widgets`. `widgets` follows a `subscribe` to `sessions`, empty included, and every change. A client sends `widget_remove` with `id` and `widget_id`, under the typing guard.
* **Caps** - definition 8 KiB, data one JSON object of 64 KiB, 200 characters a string. A live session token in either is refused.

The daemon runs no seat-written command. It reads two sources itself:

* **url** - https on port 443, public addresses only as [link previews](link-preview.md) check them, redirects included. No cookie, no `Authorization`, 10s. `--widget-urls=false` turns it off.
* **mcp** - a server in `~/.mcporter/mcporter.json`, or `--widget-mcp-config`, `off` for none. It must be HTTP, have `mcp_beaver_info`, and be in the `x-aos` scope of the role and harness that last saved the widget. The tool must be annotated `readOnlyHint`. Checked at save and every read. `list_widgets` leaves the data out for a role without the server.

`error` is `off`, `refused`, `failed`, `too_large` or `not_allowed`, and the last good data stays.

### What the scope does not cover

* It is per server. A seat's per-tool permission rules are not applied to the daemon's call.
* The promise of no writes rests on `readOnlyHint` being honest, so `list` and the daemon log name each server and tool.
* A server whose headers hold a `${VAR}` fails: the daemon never expands its own environment into one.
* The `list_widgets` filter is not a boundary. A seat runs as the daemon's user, so it can subscribe to the socket or read `widgets.json`. The scope that holds is what the daemon fetches.

## Claude plan usage

A host with a Claude login keeps a daemon-owned `Claude plan usage` tile (COI-6434). The week and the 5-hour window show as bars, with each reset, a pace line and whether extra usage is on. `--claude-usage=false` turns it off.

* **One request, no model** - every 10 minutes the daemon does a single `GET https://api.anthropic.com/api/oauth/usage` with `anthropic-beta: oauth-2025-04-20` and a `claude-code` user agent. It starts no `claude` process and no model turn, so it costs no plan usage. `claude_usage_test.go` holds that proof: one request, and a `claude` stub on `PATH` that never runs.
* **The token** - read from `.credentials.json` under `CLAUDE_CONFIG_DIR`, `~/.claude-seats` or `~/.claude`, whichever holds the unexpired one that lasts longest. It is sent in that one request and nowhere else: never refreshed (a refresh token is single use, so spending it would sign a running seat out), never logged, never in a frame. A lapsed token reads as unavailable until a seat on the host refreshes it. The macOS Keychain is not read.
* **One host per account** - a host that reads the account claims it in the `claude-usage` [replica set](replica.md) under a digest of the account id, and a peer holding a fresh claim (25 minutes) from a name that sorts lower yields and removes its tile. The others read it as a peer's widget.
* **Fails soft** - an undocumented endpoint, so a 401, 429, timeout or changed answer keeps the last reading and the tile says `Could not update // as of`. A host that never read it draws no tile.
* **Data** - `week` and `five_hour` hold `percent`, `label`, `resets_at` (RFC 3339) and `resets` (UTC words), plus `extra_usage`, `pace`, `runs_out_at`, `warn` (week at 80 or more) and `read_at`. A tile cannot format for its device, so it words times in UTC, and a client that draws its own bars reads `resets_at` and `runs_out_at` for local time.
* **Pace** - the week's rate over the last 24 hours of readings, kept in `claude-usage.json` beside `widgets.json` and started over when the week resets.
* **On the client** - the overview draws it as two bars above the tiles (`PlanUsage.svelte`, COI-6552), never as a tile too. Resets and the run-out time read `resets_at` and `runs_out_at` in the device's zone, and the week turns amber from 80%. No data reads `Usage unavailable`, and a failed read keeps the last bars with `Could not update // as of`.
* **Ownership** - the record is `builtin`. No seat writes, replaces or removes it, and a client's remove is refused. The daemon stays up while it keeps one.

## Peers' widgets

Every linked daemon holds a read-only copy of this host's widgets, as the `widgets` [replica set](replica.md) (COI-5810), so a client attached to another host still draws them, last data included, with this host down. A peer's widget reaches a client in `widgets` and `/widgets` with `host` set to its owner and `seat_ended` true. Only the owner refreshes it. Removing one from a client removes it at its owner, once the link is up. `widget list` and `widget_listed` show a seat's own host only.

## Android home screen

`aterm-android/plugins/tauri-plugin-homewidgets` draws them with `AppWidgetProvider` and `RemoteViews`, and Kotlin only lays a tile out.

TypeScript words each tile (`aterm-client/src/lib/home-words.ts`), with the page and without it. Its status line always carries the date, since it is read on later days.

* **sync** - `plugin:homewidgets|sync` `{host, tiles, read}`, on every `widgets` set. `tiles` is JSON text of `[{id, title, blocks, status, warn, link}]`, and replaces that host's copy and no other. `read` is the daemon's `GET /widgets` address, and `""` through the broker.
* **Closed app** - a WorkManager job reads each placed host's `read` address about every 15 minutes, Android's shortest period. **Refresh** on the widget runs it at once. It words the answer by running `home-words.ts` in androidx `JavaScriptSandbox`, from a script `just aterm-android-words` builds into the APK.
* **Cannot refresh** - no answer, another status, or a WebView with no sandbox keeps the last copy and adds `// not refreshed` in the warning color. With no `read` address there is no Refresh, and the widget changes only while Treehouse runs.
* **pin** - `plugin:homewidgets|pin` `{host, id}` answers `{asked}`. The tile's **Add to home screen** button calls it, and Android asks the person to confirm.
* **Picker** - dragging the Treehouse widget out of Android's picker opens a list of the copies. With none, it says to ask a seat and open Treehouse once.
* A tap opens the widget's https link, else Treehouse. A widget the daemon no longer holds says it was removed.

No CI job runs Kotlin tests. The `apk` job compiles it. The emulator job's journey W saves a widget as its stub seat, pins it, kills the app, refreshes and reads the home screen, stops the daemon, then adds a second copy from the system picker. It only warns, so read its screenshots. The 15 minute timer is not waited for.
