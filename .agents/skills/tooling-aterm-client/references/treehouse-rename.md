# The aterm to treehouse rename

The host command is `treehouse`. It was `aterm`, and Kai renamed it on 2026-11-29 (COI-3950). The phone and Mac app is the Treehouse client, and the host side is the same product reached from a terminal, so there is one name, with no separate host-variant name.

## The alias window

`aterm` keeps working for one release window. The formula installs `bin/treehouse` and links `bin/aterm` to it, so every script, skill and seat that types `aterm` still runs. Run as `aterm`, the binary prints one line on stderr saying it is the old name, and stdout is unchanged, so a caller that parses output keeps working.

* **On a Mac**, `bin/treehouse` links into the signed `Treehouse.app`, whose executable is now `treehouse`. The bundle identifier `dev.coilyco.treehouse` and the certificate are unchanged, so privacy grants survive.
* **The launchd agent** runs the binary path it recorded at install, usually `/opt/homebrew/bin/aterm`. That link stays, so the agent keeps starting the daemon on the new build.
* **Release assets** are `treehouse-<os>-<arch>`, plus a copy of each linux binary as `aterm-<os>-<arch>`, because the deploy repo's seat image fetches that name.
* **The `ATERM_DAEMON_EXEC` hop** runs `aterm` on the far side, which every image has, and sets `ATERM_EXEC_HOP=1` there so the far side stays quiet about a name the caller never typed.

## What keeps the old name

These are wire contracts or on-disk state that clients, images or running daemons read, so they move only with their own migration.

* The wire format `aterm.daemon.v1`, the `aterm://` scheme, and the `X-Aterm-Refusal` header.
* The daemon's log and refusal prefix `aterm daemon:`, which the web client parses, and the `[from aterm daemon]` sender line.
* The `ATERM_*` environment variables, the socket under `/tmp/aterm-<uid>/`, the state under `~/.local/state/aterm/`, `~/.config/aterm/daemon.env`, and the launchd label `dev.coilyco.aterm-daemon`.
* Repository paths: `aterm/`, `aterm-client/`, `aterm-android/`, the `just aterm-*` verbs, and the docs and skill file names.

## Closing the window

The alias goes once every consumer calls `treehouse`. COI-4022 lists what flips after the doctrine and skill sweep: the deploy image installing `treehouse`, the exec hop's far-side name, the launchd plist path, the `aterm-*` release copies, and the formula link.
