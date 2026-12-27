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
* **Judged where it runs** - a shell array used only as `"${name[@]}"`, so
  `base=(env -i A=1); "${base[@]}" make` runs.
* **Not a read** - the environ path in `treehouse send` text or a `git` or `gh`
  message flag, only when the whole command expands nothing: no `$` or backtick
  outside single quotes, no heredoc, no comment.
* **Redacted after running** - the value of any variable the seat holds whose name
  has `TOKEN`, `SECRET`, `PASSWORD`, `KEY`, `AUTHORIZATION` or `CREDENTIAL`, plus
  GitHub, Linear, AWS, Anthropic and JWT token shapes.
* **Use instead** - `[ -n "$NAME" ] && echo set`, `compgen -e` for names, and
  `printenv NAME` for a plain setting.
* **`env | cut -d= -f1` is refused too**, on purpose. `cut` passes a line with no
  `=` through whole, so a multi-line value's later lines would print.

## A parameter the command fetches

The value of an SSM parameter is in no variable and may have no token shape.

* **`ssm get-parameter*`** - the `Value` field is masked, in JSON and text output.
* **With `--with-decryption`** - every output line of the call is masked, since a
  `--query` prints the bare value. AWS error lines and the exit status remain.
  Fetch and use the value in one call, and read the result in a later one.

## The shell

Claude replaces a tool's output only after success, and goose has no hook that
replaces it at all (COI-4860). So both run shell calls through this script:

* **Claude** - `CLAUDE_CODE_SHELL_PREFIX` names a generated launcher. Bash calls
  are redacted, failed ones too. Hooks and MCP server starts pass through.
* **Goose** - `GOOSE_SHELL` names the same launcher, which also applies the
  refusals above. Its file is named `bash`, since goose tells the model the name.
  `aos` sets it for goose seats where the launcher is installed.
* **A missing script or `python3`** runs the command plain.

## What it does not stop

Accepted by prod-director on 2026-12-14 (COI-4860). The backstop is doctrine:
**never echo a decrypted value.**

* **Codex seats**, parked until one is planned (COI-4893).
* **A value the command fetches itself** with no token shape, other than the SSM
  calls above: a file read, another secret store, `boto3`, or a fetch inside a script.
* **Tools other than the shell**, such as a file read of a token file.
* **Changed values** - encoded, split or reversed output matches nothing.
* **A command built at run time** - an array walked as a `for` list, or named
  through `${!ref}`.
* **Telemetry** of a successful call, which Claude's docs say captures output
  before the hook runs.

**Goose outside the pod** is redacted when `aos` launched it on a host that has the
launcher. A `goose` started by hand is not.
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
