# Compose

A `compose` frame is one composer send, taken in one step (COI-4411). It replaces the client's timed `input` frames (the paste, then Enter 300ms later), which stranded the words unsent when a phone suspended or its link redialed in between. Feature `compose`.

* **Request** - `session`, `body`, `send_id` (8 to 64 of `A-Za-z0-9_-`, chosen by the client for this send) and optional `paths`, images or [files](file-upload.md) already uploaded to that seat. A path from anywhere else is refused, since it is typed on the client's word.
* **Receipt** - `composed` echoes `id` and `send_id`, with the send's `message` state: `queued`, `held` behind a card, `delivered` or `failed`. `message.id` is the `send_id`. Nothing waits for delivery, so the receipt means the daemon holds it.
* **Settled** - a send not final at the receipt owes that connection one `compose_state` frame when it is. No `message` event and no inbox entry, since it is not peer traffic.
* **Retry** - the same `send_id` and the same content answers `composed` with `duplicate: true` and the current state, and types nothing. Other content under the id is refused. This is how a redialed client asks where its send stands.
* **Typing** - the daemon owns it as it does `treehouse send`: paste, beat, Enter, each path pasted alone first. The text is unstamped, and the seat's `Kai is typing` hold does not apply, because the send is Kai's own typing. A card holds it, and so do an unsent draft (COI-4618) and a box in shell mode.
* **Guard** - the same as `input`: a process inside a session is refused, a remote device needs its unlock. It needs no `attach`, so a retry may arrive before the redial reattaches.
* **Restart** - an unsent compose rides the mail file like any queued message. The ids of settled ones are kept in it for an hour, so a retry after a restart is still recognised, and each send's [time](message-text.md#composer-sends) stays with it.
* **Seam** - `compose` and the id index are in `aterm/daemon_compose.go`, delivery in `typeSend`, and `sendHold` skips the typing hold for `pendingSend.human`.
* **Client** - the composer sends one `compose` when the welcome lists it (COI-4414). No `composed` receipt before the link died is Not confirmed, and Retry repeats the `send_id`. The share sheet and an older host keep `input`.
* **Raw input id** (COI-5474) - a host with no `compose` takes a raw `input` frame, which has no id, so a resend after Put it back could type twice. When the welcome lists `input_id`, an `input` frame may carry `input_id` (the `send_id` pattern). The daemon types the same id on the same bytes once and answers nothing to a repeat, refuses it on other bytes, and keeps 4096 ids for 10 minutes (`aterm/daemon_inputid.go`). The composer gives each frame of a send `<base>-<step>` and keeps the base through Put it back and Retry.

## Slash completion

The composer completes a message that opens with `/`: first the seat harness's command names, then, for a command that names what it takes, the argument (COI-3457). Picking inserts and sends nothing. It reuses the `@` list and its keys, so it works with the phone keyboard up.

## What the client does

`src/lib/slash.ts` holds the pure part: `findSlash` finds the token at the caret, `slashMatches` filters by prefix, `insertSlash` writes the pick. A slash inside a message (a path, a fraction) never triggers. Only `arg: "mcp-server"` is offered as an argument today, from `servers`.

The names are the seat's own, so the client asks the host: `HostConnection.seatHints(session)`. A host that answers nothing gets no list and no error. `src/journeys/composer-slash.dom.test.ts` covers it against the mock daemon's `hints` option.

## The daemon half (not built)

`DaemonHost.seatHints` sends `{type: "seat_hints", session}` only when the welcome carries the `seat-hints` feature, and reads `hints` off the reply. No daemon sends that feature yet, so a live seat offers nothing until one does. The build:

* Frame in, `seat_hints` with `session`, answered like `discord_channels`: a reply frame of the same type and `id`, off the read loop.
* Frame out, `hints: {commands: [{name, arg?, summary?}], servers: [name]}`. `name` has no slash. `arg` is `"mcp-server"` for a command that takes a server name, and absent otherwise.
* `commands` come from the seat's harness, and a Claude Code seat includes its skills, since they are slash commands too. `servers` are the names that seat's harness lists, the same set `claude mcp list` prints on that seat. Which command takes a server name is a per-harness fact to confirm on the harness first: check that `/mcp` accepts one, and where it does not, ship command names alone.
* Advertise `seat-hints` in the welcome features. Read-only, no secret, one reply per ask.
