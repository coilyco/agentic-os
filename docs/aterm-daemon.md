# The treehouse host daemon

`treehouse daemon` routes every [`treehouse`](aterm.md) session.

## What the daemon owns

**`_session` hands the harness to the daemon**: a `spawn` with argv, environment, directory and window size, then an attach.

**A session is named `<role>-<identity>`, and a live name refuses a spawn.** A seat takes an adjective first (`eng-platform-fast-beetle-ox`), and a used-up list adds `-2`, `-3`.

**`list` reads each session's screen** into `state` and a finer `tui` ([seat state](../.agents/skills/tooling-aterm-client/references/seat-state.md)).

**`treehouse clear` types the harness's clear command, unstamped.** Only the operator's client and the `prod-director` role may, never on the caller's own session, a prompt, or a seat with no known command (claude only). It refuses Kai's draft always, and without `--force` a busy session or queued messages.

**A terminal is a login shell, not a seat.** `spawn` with `kind: "terminal"` and optional `cwd` runs `$SHELL -l` under a holder, named `terminal-<hex>`, with no token, and refuses every seat field, `argv` and `env`. It is absent from `sessions`, seat counts and every `send`, `status` and `clear` target. A spawn `label` is opaque. `attach`, `input`, `resize` and `close` take its name, an exiting shell ends it, a restart adopts it.

**Closing a window leaves its session, and `treehouse close` ends both.** It types the harness's exit at an idle prompt, then SIGTERM at 10s, SIGKILL 3s on. A queued message holds it until `redirect` or `drop` clears it.

**A holder owns each session's terminal**, so a daemon crash leaves sessions running ([holders](aterm-bundles.md#daemon-internals-launch-holders-and-sentry)).

**The socket is `/tmp/aterm-<uid>/daemon.sock`**. `ATERM_DAEMON_SOCKET` overrides it, in a directory only the user enters, the sole local auth. `ATERM_DAEMON_EXEC` is a prefix reaching one in a container.

## `treehouse send`

**The daemon stamps the sender** from the token `send` presents, and types `[from <role> <identity>, <time>] <body>` ([dated](../.agents/skills/tooling-aterm-client/references/message-text.md)), `<identity>@<host>` [across hosts](../.agents/skills/tooling-aterm-client/references/mesh.md). Goose is told to reply by `send_message`.

**No forged stamps**: a line opening `[from ` gets a leading `\`.

**Targets resolve in tiers**: session name, role slug, identity, harness. The first matching tier wins, several refuse, named, none exits 3. `--launch` on a role slug opens it and holds the message up to three minutes. `--new` opens another. A dying seat says why.

**Keys never wait** ([how](../.agents/skills/tooling-aterm-client/references/kai-draft.md)). A message is `queued`, `held` (typing, card, unsent draft), `delivered` or `failed`.

**A bracketed-paste program gets one paste, then Enter 300ms later**. codex and goose turn it on at their prompt, so **ready means paste is on**. claude and opencode drop a paste before it, so **ready means `Try "`, `Ask anything` or claude's drawn box**, else 20s on (claude: from paste on). **`delivered` means opencode took Enter and claude's transcript shows the message**. Unseen 90s is `failed`, and a mid-turn seat that took no Enter is [parked](../.agents/skills/tooling-aterm-client/references/parked.md).

**A process inside a session cannot type into one.** It walks the connecting pid's parents. It may send, stamped, but type only into a session it spawned.

**A local websocket gets the same walk**, by source port, so a browser a session started, or an unnamed one, cannot type, answer, launch or clear.

**A tailnet device sees and types only after a passkey.** Until a user-verified assertion passes, only unlock frames, `conn_log` and `ping` answer, and nothing is pushed. Then `typing` pushes `allowed`. Only allowed `coilyco.dev` hosts assert. A chain on Google's status list, or an unreadable list, refuses (`attestation_revoked`).

## Wire contract

`aterm.daemon.v1` is one JSON object per socket line or websocket text message. Both open with `hello`/`welcome`, matching formats. Replies and `error` echo a request's `id`.

* `spawn`, `attach`, `detach`, `input` and `output` (base64 `data`), `resize`, `exit` with `code`.
* `send` answers `sent` with the state, waiting 3 seconds, or `wait` up to 120, for delivery unless `launching`. One not yet final earns an inbox receipt, no body. `notify_idle` types one notice when the target next idles, is held or ends.
* `compose` is one [composer send](../.agents/skills/tooling-aterm-client/references/compose.md), answered `composed`.
* `status` (with `lines`), `clear`, `close` and `reload` (optional `force`), each with a `target`, answer `status`, `cleared`, `closed` (exit `code`) and `reloaded`. `claim` with a `session` base answers `claimed`, a free pool name held two minutes. `peek` holds none.
* Seat frames: `image_upload`/`file_upload` [save](../.agents/skills/tooling-aterm-client/references/image-upload.md), `open_url` [opens a page](../.agents/skills/tooling-aterm-client/references/open-url.md), `artifact_add`/`artifact_focus` [pages](../.agents/skills/tooling-aterm-client/references/artifacts.md), `media_show`/`media_focus` [show a file](../.agents/skills/tooling-aterm-client/references/media-daemon.md), `feedback` [reports](../.agents/skills/tooling-aterm-client/references/feedback.md).
* `inbox` returns the caller's messages by `token` and marks them read, `all` adding read ones. Capped at 200, [kept over restarts](../.agents/skills/tooling-aterm-client/references/dead-seats.md).
* `list` answers `sessions`, each with `state`, `quiet_seconds`, `last_reply` and `context` ([the meter](../.agents/skills/tooling-aterm-client/references/context-meter.md)). `subscribe` to `sessions` pushes each roster change, and `message` events carry each state change and, to a typing client, [the body](../.agents/skills/tooling-aterm-client/references/message-text.md). A stall drops at 5s.
* `welcome` carries an enrolled daemon's accounts `daemon_id`, and to a websocket adds `typing-guard`, `passkey` and `typing` `{allowed, reason, passkey}`, `passkey` `enrolled` or `unenrolled`. A refusal's `error` carries `reason`: `session_descendant`, `peer_unread` or `passkey_required`.
* `passkey_*` frames: [the ceremonies](../.agents/skills/tooling-aterm-client/references/passkey.md#frames).
* `resume` (a feature too) [carries an unlock across a redial](../.agents/skills/tooling-aterm-client/references/resume.md).
* `conn_log` (feature `conn-log`) [logs a client's drops](../.agents/skills/tooling-aterm-client/references/conn-log.md) beside every close.
* `send_note`, `note_dismiss`, `notes`: [sticky notes](../.agents/skills/tooling-aterm-client/references/notes.md).
* `push_*` serves [Web Push](../.agents/skills/tooling-aterm-client/references/web-push.md).
* `discord_channels` [lists channels](../.agents/skills/tooling-aterm-client/references/discord-channels.md). `link_preview` [reads a card](../.agents/skills/tooling-aterm-client/references/link-preview.md).
* `hosts` lists tailnet daemons ([discovery](../.agents/skills/tooling-aterm-client/references/discovery.md)). `host_kind` reads or sets the [kind](../.agents/skills/tooling-aterm-client/references/host-kind.md).
* `roster` answers `aterm.roster.v1`, the roles `treehouse --list --json` prints. `launch` with `role` and `seat` opens headless.
* `ask` takes `ask` or `asks`. `answer` (`ask_id`, `picks`, `text`), `cancel_ask` or `withdraw_ask` ends one, and `asked` drops its card. An answer takes the typing guard. [Questions](../.agents/skills/tooling-aterm-client/references/choices.md) never expire.

**Browsers get the embedded client and a websocket at `/`.** Loopback is `127.0.0.1:7419`, tailnet HTTPS on its node name, same port. `tailscale whois` admits peers, not requests. [Tailnet access](../.agents/skills/tooling-aterm-client/references/tailnet-access.md) says who, and which pages open a socket.

Before a restart, run `just aterm-restart-guard`.
