# The aterm to Treehouse rename

The command is `treectl`. The product and service are Treehouse. It was `aterm`, then `treehouse` (COI-3950), and Kai chose `treectl` for the command on 2026-12-11 (COI-3338).

## The names

`treectl` is the command. The release binary and the formula's `bin/treehouse` keep the name `treehouse`, and `bin/treectl` links to it. The `aterm` name is gone (COI-4022): the formula no longer links `bin/aterm`, the release has no `aterm-<os>-<arch>` assets, and the binary no longer logs or announces an old name. A host that still runs `aterm` gets command not found.

* **On a Mac**, the executable inside the signed `Treehouse.app` is still named `treehouse`, and `treectl` links to it. The identifier `dev.coilyco.treehouse` and the certificate are unchanged, so privacy grants survive.
* **The launchd agent** is written with the `treectl` path. A plist installed earlier that still names `/opt/homebrew/bin/aterm` stops starting after the upgrade, so regenerate it with `treectl daemon launchd`.
* **Release assets** are `treehouse-<os>-<arch>`.
* **The exec hop** runs `treehouse` on the far side. An image older than the rename carries only `aterm` and cannot be a far side.

## What keeps the old name

These are wire contracts or on-disk state that clients, images or running daemons read. Renaming any of them needs its own migration that keeps old clients and running daemons working, and none has been decided (COI-4022).

* The wire format `aterm.daemon.v1`, the `aterm://` scheme, and the `X-Aterm-Refusal` header.
* The daemon's log and refusal prefix `aterm daemon:`, which the web client parses, and the `[from aterm daemon]` sender line.
* The `ATERM_*` environment variables, the socket under `/tmp/aterm-<uid>/`, the state under `~/.local/state/aterm/`, `~/.config/aterm/daemon.env`, and the launchd label `dev.coilyco.aterm-daemon`.
* Repository paths: `aterm/`, `aterm-client/`, `aterm-android/`, the `just aterm-*` verbs, and the docs and skill file names.
