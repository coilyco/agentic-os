# The seat secret guard

A pod seat ran a grep over `env`, and the shared GitHub token landed in its
transcript (COI-4854, COI-4855). [`scripts/seat_secret_guard.py`](../../../../scripts/seat_secret_guard.py)
is a Claude hook on the Bash tool, wired on both events.

## What it decides

* **Refused before running** - `env` with no command, `printenv` with no name or a
  secret one, a bare `set`, `export` or `declare -p` listing variables,
  `echo` or `printf` of an upper-case secret variable to the output, and reading
  `/proc/<pid>/environ`. It reads through `sh -c`, `eval`, `ssh`, `$(...)`,
  `kubectl exec ... --` and heredocs fed to a shell.
* **Redacted after running** - the value of any variable the seat holds whose name
  has `TOKEN`, `SECRET`, `PASSWORD`, `KEY`, `AUTHORIZATION` or `CREDENTIAL`, plus
  GitHub, AWS, Anthropic and JWT token shapes.
* **Use instead** - `[ -n "$NAME" ] && echo set`, `compgen -e` for names, and
  `printenv NAME` for a plain setting.
* **`env | cut -d= -f1` is refused too**, on purpose. `cut` passes a line with no
  `=` through whole, so a multi-line value's later lines would print.

## What it does not stop

* **A command that exits non-zero.** Claude lets a hook replace output only after
  success, so `cat token-file; false` still records the value. Measured on 2.1.346.
* **Indirect reads** - a script file, or a program that reads its own environment,
  is caught only by the redaction, and only when the command succeeds.
* **Other harnesses.** Goose and Codex seats run no Claude hooks.
* **Telemetry**, which Claude's docs say captures output before the hook runs.

This stops an accident, not a seat that means to print a secret. It fails open.

## Rollout

`apply-base-claude-settings.py` wires it beside the [login guard](login-guard.md),
which infrastructure runs from `treehouse-linux` on server-class seat hosts and
from `claude-hooks` on the others. The pod has neither, so its managed settings
in deploy name the script.

## Tests

`tests/test_seat_secret_guard.py`, with made-up values.
