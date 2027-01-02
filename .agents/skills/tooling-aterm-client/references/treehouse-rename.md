# The aterm to Treehouse rename

The command is `treectl`. The product and service are Treehouse. It was `aterm`, then `treehouse` (COI-3950), and Kai chose `treectl` for the command on 2026-12-11 (COI-3338).

## The aliases

`treehouse` and `aterm` keep working until **2027-01-15**. The formula installs the binary and links `bin/treectl` and `bin/aterm` to it. Run as `aterm`, it prints one line on stderr with the new name and the end date. Stdout is unchanged under every name.

Every call under an old name appends one line to `~/.local/state/aterm/alias-calls.log` on that host: time, name, verb, seat, parent command, `argv0` and directory. Arguments are never kept. The end date moves out if the log is not empty the week before it.

The log leaves out calls nobody typed: the binary launching itself (`ATERM_SELF_CALL=1`) and the far side of the `ATERM_DAEMON_EXEC` hop (`ATERM_EXEC_HOP=1`).

* **On a Mac**, the executable inside the signed `Treehouse.app` is still named `treehouse`, and `treectl` links to it. The identifier `dev.coilyco.treehouse` and the certificate are unchanged, so privacy grants survive.
* **The launchd agent** runs the path it recorded at install, usually `/opt/homebrew/bin/aterm`, so its starts are logged until it is rewritten.
* **Release assets** are `treehouse-<os>-<arch>`, plus a copy of each linux binary as `aterm-<os>-<arch>` for the deploy repo's seat image.
* **The exec hop** still runs `aterm` on the far side, which every older image has.

## What keeps the old name

These are wire contracts or on-disk state that clients, images or running daemons read. Each moves with a migration that accepts both names until the end date.

* The wire format `aterm.daemon.v1`, the `aterm://` scheme, and the `X-Aterm-Refusal` header.
* The daemon's log and refusal prefix `aterm daemon:`, which the web client parses, and the `[from aterm daemon]` sender line.
* The `ATERM_*` environment variables, the socket under `/tmp/aterm-<uid>/`, the state under `~/.local/state/aterm/`, `~/.config/aterm/daemon.env`, and the launchd label `dev.coilyco.aterm-daemon`.
* Repository paths: `aterm/`, `aterm-client/`, `aterm-android/`, the `just aterm-*` verbs, and the docs and skill file names.

## Closing the window

COI-4022 lists what flips before the aliases go: the deploy image, the exec hop's far-side name, the launchd plist path, the `aterm-*` release copies and the formula links.
