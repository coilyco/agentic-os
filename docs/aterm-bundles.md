# treehouse macOS app bundles

Opening a role from Spotlight, the Dock, or Finder. The window each bundle
opens is [the native agent terminal](aterm.md).

`treehouse bundles` writes one `.app` per live role into `~/Desktop`, so a role opens from Spotlight, the Dock, or Finder with no terminal to type in. Each wraps `treehouse <role>`, so it opens the window above.

```text
just aterm-bundles                   # write them
just aterm-bundles --dry-run         # what would land, rendered
```

**A Finder launch carries none of your shell's PATH.** It starts at `/usr/bin:/bin:/usr/sbin:/sbin`, where none of `aos`, `agent-compose`, kitty, or the harness lives. Pinning the first three through the env vars `treehouse` reads is not enough, since `agent-compose launch` resolves the harness itself, so a bundle stopping there reached shadow init and died on `claude` not found. The wrapper rebuilds `PATH` from a login shell, current as tools move, over a baked copy for a profile exporting none. The baked copy is the half that outlives the shell it was taken from, so a versioned Homebrew Cellar entry in it is a dead directory after the next upgrade of that formula: the bake trades `<prefix>/Cellar/<formula>/<version>` for the `<prefix>/opt/<formula>` symlink Homebrew repoints instead, collapsing two installed versions of one formula to the single path they both stand for. A formula with no `opt` path is unlinked and reachable only through the Cellar, so that one keeps its version rather than losing the only route to it. agentic-os#1440

**A host's daemon settings reach a launch through `~/.config/aterm/daemon.env`.** A Finder launch loads no shell profile, so a variable exported in `.zshenv` never reaches the daemon the launch starts. The launcher reads `${XDG_CONFIG_HOME:-~/.config}/aterm/daemon.env`, one `KEY=VALUE` per line, and exports each `ATERM_*` key before it starts `treehouse`. Lines are read as data and never sourced: a value is literal text with no quoting or expansion, comments and every other key are skipped so the file cannot move `PATH` or the bundle's own binaries, and a missing or unreadable file changes nothing. A host rollout renders it, for example `ATERM_DAEMON_ALLOW_ORIGINS=https://coilyco.dev` for the daemon's `--allow-origins`. It is read when the launcher starts, so a running daemon keeps the environment it began with, and an installed bundle needs one `treehouse bundles` write to carry the reader.

**The daemon can run from a launchd agent that starts at login and revives it after a crash.** `treehouse daemon launchd` prints the plist for this user (label `dev.coilyco.aterm-daemon`), and a host rollout writes it to `~/Library/LaunchAgents` and loads it with `launchctl bootstrap`. It runs `treehouse daemon --idle 0` after reading `daemon.env` as data, the way a launcher does. Its `PATH` starts from a login shell's, as a bundle launcher's does, with `~/.local/bin` as the fallback, since a web launch runs as the daemon's child and `claude` installs only under `~/.local/bin`. `KeepAlive` restarts it after a crash or SIGKILL and leaves it down after a clean stop, `ThrottleInterval` is 10 seconds so a crash loop cannot spin, and `AbandonProcessGroup` keeps launchd from signalling the session holders. A restart is cheap, since the next daemon adopts every session. On macOS the default socket's daemon starts only through this agent, else the client refuses (COI-4103). A daemon from before session holders ends every session when it stops, so stop that one deliberately first: a launchd instance beside a running daemon finds the socket lock held and exits 0, which `KeepAlive` leaves down. `treehouse doctor` reports the agent and whether stopping the daemon would end sessions.

## Daemon internals: launch, holders, and Sentry

**A missing daemon costs messaging, never the session.** `_session` starts one, else runs the harness directly, and [launchd](aterm-bundles.md) can run it.

**The harness starts without agent-compose's Enter gate**, as the window drew its own card (`AGENT_COMPOSE_NO_PAUSE=1`). agent-compose's `ESC ] 7750 ; agent-compose ; degraded=<steps> BEL` becomes the session's `degraded` field.

**A holder owns each session's terminal, so the daemon is replaceable.** `treehouse hold`, this binary once per session, detached, owns the PTY, the child and a 1 MB scrollback ring, and takes its spawn on stdin, since the environment holds credentials. It listens in `hold/` on `aterm.hold.v1`. A daemon exiting by signal or crash leaves every session running. The next one adopts each, drops a socket nobody answers. An adopted session has a typing hold, and pending messages are lost. The holder also keeps the MCP Apps opt-in and the `gateway_add` specs (in memory only), so the next daemon restores the gateway servers of an adopted seat.

**An upgrade that removes the daemon's binary stops it non-zero**, since macOS drops its flows. Holders keep the sessions and launchd restarts it (COI-2628).

**`ATERM_SENTRY_DSN` (SSM `/coilysiren/sentry/dsn/aterm`) turns on a 5-minute check-in and panic capture.** No log quotes the DSN. A cron monitor reads silence as missed and a closed lid is silent (ATERM-1), so a battery host (`pmset -g batt`, `/sys/class/power_supply`) sends no check-ins, logs why, and still captures panics. A failed probe reads as always-on.

**A window belongs to the bundle holding the binary that drew it.** Calling kitty where it lives credited every window to kitty in the Dock, the switcher, and Mission Control. Each bundle links the terminal in beside its launcher and opens through it, so those surfaces read the role, and `LSUIElement` went with it: an accessory app cannot own the front window. A shell launch prefers the role's installed bundle too. The plist names the host's architecture, or LaunchServices runs it translated and every child inherits that. A launch failing before a window opens has nothing to hold the error, so the wrapper alerts through `osascript`.

**`treehouse bundles --check` reports drift and writes nothing, so a convergence tool can gate the write on it.** A write clears each `.app` before rebuilding it, and a bundle launch is what starts the daily local convergence, so an unconditional write would delete the launcher that is running it. `--check` compares each bundle's launcher, `Info.plist`, terminal link, icon, and Finder tag against what a write would produce now, prints `current`, `drifted <path>: <parts>`, or `missing`, and exits 7 when any differs, where a failure exits 1. A stale bundle is listed and never counts as drift. It takes neither `--dry-run` nor `--json`. The build is baked in the plist, so every release shows as drift once.

**A bundle is only as new as the `treehouse` it calls.** Generation writes the wrapper, so a name or `PATH` fix lands on regeneration while every window option comes from the binary it invokes. Generation warns when the builds differ.

**A bundle is named for the role alone**, the roster's display name: `Platform Engineer`. The person moves to Get Info, and the executable stays a plain `aterm-<role>`.

**Roles come from the live roster**, the read the launcher and its completion use, so no second list goes stale. A bundle is recognized by a marker inside it rather than its name, so a renamed scheme reports what the last run wrote instead of orphaning it. What this run no longer writes is reported, and removed only under `--prune` after every write lands, an app it did not write is never overwritten, and every target is checked first, so a refusal cannot half-regenerate the set. Bundles are per-role on the launch profiles' seat, each Finder-tagged `acompose` so one Spotlight word finds them. `--tag` renames it. kitty outlives its last window by macOS convention, which left the bundle registered and the next click reopening nothing, so `treehouse` quits it with the window.

**`treehouse focus <role>` brings a running bundle forward and refuses one that is not running.**
