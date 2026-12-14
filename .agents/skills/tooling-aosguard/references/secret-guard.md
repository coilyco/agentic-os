# The seat secret guard

A pod seat ran a grep over `env`, and the shared GitHub token landed in its
transcript (COI-4854, COI-4855). Two pieces guard the shell tool:

* [`scripts/seat_secret_guard.py`](../../../../scripts/seat_secret_guard.py),
  a Claude hook on the Bash tool, wired on both events.
* [`scripts/seat_redact_shell.py`](../../../../scripts/seat_redact_shell.py),
  a shell that redacts output as it arrives, for what the hook cannot reach.

## What it decides

* **Refused before running** - `env` with no command, `printenv` with no name or a
  secret one, a bare `set`, `export` or `declare -p` listing variables,
  `echo` or `printf` of an upper-case secret variable to the output, and reading
  `/proc/<pid>/environ`. It reads through `sh -c`, `eval`, `ssh`, `$(...)`,
  `kubectl exec ... --` and heredocs fed to a shell.
* **Redacted after running** - the value of any variable the seat holds whose name
  has `TOKEN`, `SECRET`, `PASSWORD`, `KEY`, `AUTHORIZATION` or `CREDENTIAL`, plus
  GitHub, Linear, AWS, Anthropic and JWT token shapes.
* **Use instead** - `[ -n "$NAME" ] && echo set`, `compgen -e` for names, and
  `printenv NAME` for a plain setting.
* **`env | cut -d= -f1` is refused too**, on purpose. `cut` passes a line with no
  `=` through whole, so a multi-line value's later lines would print.

## The shell

Claude replaces a tool's output only after success, and goose has no hook that
replaces it at all (COI-4860). So both run shell calls through this script:

* **Claude** - `CLAUDE_CODE_SHELL_PREFIX` names a generated launcher. Bash calls
  are redacted, failed ones too. Hooks and MCP server starts pass through.
* **Goose** - `GOOSE_SHELL` names the same launcher, which also applies the
  refusals above. Its file is named `bash`, since goose tells the model the name.
* **A missing script or `python3`** runs the command plain.

## What it does not stop

* **Codex seats**, and **goose seats outside the pod**, where nothing sets
  `GOOSE_SHELL`.
* **Tools other than the shell**, such as a file read of a token file.
* **A value the command fetches itself**, from a file or SSM, unless it has one of
  those shapes.
* **Changed values** - encoded, split or reversed output matches nothing.
* **Telemetry** of a successful call, which Claude's docs say captures output
  before the hook runs.

This stops an accident, not a seat that means to print a secret. It fails open.

## Rollout

`apply-base-claude-settings.py` wires it beside the [login guard](login-guard.md),
which infrastructure runs from `treehouse-linux` on server-class seat hosts and
from `claude-hooks` on the others. It writes the launcher and sets the prefix
too. The pod has neither role, so deploy's managed settings name the hook, and
its seat startup script writes the launcher.

## Tests

`tests/test_seat_secret_guard.py` and `tests/test_seat_redact_shell.py`, with
made-up values. **A live harness run starts from `env -i`.** Its control run has
no guard, and one sent a seat's real tokens to a model.
