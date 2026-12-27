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

## The daemon half

`aterm/seat_hints.go` answers `seat_hints` (COI-5992), and the welcome lists `seat-hints` on every daemon. The reply is `{type: "seat_hints", id, session, hints: {commands: [{name, summary?}], servers: []}}`, sent off the read loop, read-only and nothing in it secret.

* **Commands** - the harness adapter's built-ins, then the skills (`<config dir>/skills/*/SKILL.md`) and command files (`commands/*.md`) under the seat's config dir and its working directory's `.claude`. The config dir is the seat's `CLAUDE_CONFIG_DIR` from its ledger record, else `~/.claude`. A built-in wins a name clash, and a name outside `A-Za-z0-9._:-` is dropped. Only the claude adapter offers any today, so another harness answers empty lists.
* **No `arg`, no servers** - Claude Code's `/mcp` is `/mcp [(reconnect|enable|disable) (<server>|all)]` (code.claude.com/docs/en/commands, read 2026-12-27). It takes a server name only after a subcommand, and `/mcp <server>` is not a command. The completion here takes one word after the command, so no command carries `arg: "mcp-server"` and `servers` is `[]`. A harness whose command takes a bare server name adds `arg` and the per-seat read of its own listing then.
* **Seam** - `slashCommander` and `slashDirs` in `seat_hints.go`, implemented by `claudeAdapter` in `harness_claude.go`.
* **Resume** - a limited seat's one-tap `continue` rides this frame. See [auto-resume.md](auto-resume.md).
