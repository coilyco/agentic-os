# The seat login guard

A `claude` with no login offers one, and picking it runs the host opener and reaches
for a Keychain item that does not exist, on Kai's own screen (COI-3682). Seats testing
a login flow ran `env -i HOME=<scratch> claude`. That is a fresh config directory,
and a fresh directory is a login nobody has done ([credentials](../../../../docs/native-claude-credentials.md)).
`env -i` also drops `PATH` and the `BROWSER` shim of
[open-url](../../tooling-aterm-client/references/open-url.md), so no shim
could catch it.

[`scripts/seat_login_guard.py`](../../../../scripts/seat_login_guard.py) is a PreToolUse Bash
hook that reads the command and refuses before the process starts. The doctrine it
backs is in the `tooling-aterm-client` skill: login flows are tested from captured
screens, the dev Mock host, or the emulator lane.

## Rollout

`apply-base-claude-settings.py` registers the hook in `~/.claude/settings.json`,
beside the attribution hook and repointing a copy wired from another checkout. The
infrastructure runs it from `treehouse-linux` on server-class seat hosts and from
`claude-hooks` on the others. A host is guarded once its role has converged it. Until then the doctrine is the
only layer.

## What it decides

* **Refused** - a `claude`, `codex` or `goose` launched with `env -i`, or with one of
  its login variables set to anything but the seat's own value: `HOME`,
  `CLAUDE_CONFIG_DIR` and `XDG_CONFIG_HOME` for claude, `HOME` and `CODEX_HOME` for
  codex, `HOME` and `XDG_CONFIG_HOME` for goose. It reads through `env`, `export`,
  `sh -c`, `eval` and tmux command strings. Exit 2 names the record and the safe alternatives.
* **Passes** - plain `claude`, the seats directory itself, `--version` and `--help`,
  and any command that only mentions the word.
* **Fails open** on input it cannot read, so a broken guard stops no seat.

## Per harness (COI-3687)

The guard matches the command a seat types, so any seat that has the hook refuses a
`codex` or `goose` launch as it refuses `claude`. Whether a harness's own seats run
the hook is separate, and read from each harness's docs on 2026-12-27.

* **claude** - guarded. The hook is in `~/.claude/settings.json`.
* **codex** - the command is guarded. A fresh `CODEX_HOME` offers a browser sign-in, and
  the credential store may be the OS one (`cli_auth_credentials_store`). Codex runs a
  `PreToolUse` hook matched `Bash` from `$CODEX_HOME/hooks.json`, sends `tool_name` and
  `tool_input.command` on stdin, and denies on exit 2, so the script reads it as is.
  **Not yet hosted:** aos trusts only the git attribution hook there, and a non-managed
  hook waits for review and trust, so a codex seat runs no guard until a rollout writes
  and trusts it. That rollout belongs to infrastructure.
* **goose** - the command is guarded. Goose 1.63.0 keeps secrets in the OS keyring unless
  that is disabled, which is the Keychain path. It runs `PreToolUse` plugin hooks
  matched on tool name, calls its shell tool `shell`, and denies on exit 2.
  `apply-base-claude-settings.py` registers the guard in its plugin, so a converged
  host hosts it. A hook that fails to run lets the call proceed, as the guard does.
* **opencode** - **not covered.** Its extension point is a TypeScript plugin
  (`@opencode/plugin`), not a command hook, so the script has no seat there without a
  shim aos does not ship. What a fresh home starts there is not confirmed.

## What it does not stop

A script file that runs a harness, a launch that never goes through a shell tool
whose seat has the hook, opencode, and a person at a plain terminal. A sandbox or a separate
seat user would stop them, and COI-3013 rules both out. Heredoc text that spells the
refused form reads as a command, so pass such text through a file.

## Tests

`tests/test_seat_login_guard.py` feeds command strings to the hook and never runs
`claude`. `tests/test_apply_base_claude_settings.py` holds the registration.
