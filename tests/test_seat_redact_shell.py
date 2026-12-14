"""The seat shell redacts what hooks cannot: failed commands, and goose (COI-4860)."""

from __future__ import annotations

import os
import shutil
import subprocess
import time
from pathlib import Path

import pytest

SCRIPT = Path(__file__).resolve().parents[1] / "scripts" / "seat_redact_shell.py"
# Joined at run time, so no scanner reads it as a real credential.
FAKE = "-".join(["made", "up", "seat", "value", "4860"])
# How a Claude Bash call opens, which tells it apart from a hook or an MCP start.
BASH_CALL = "source /x/shell-snapshots/snapshot-bash-1.sh 2>/dev/null || true\n"
# Prints the value from inside a program, which no reading of the command can refuse.
LEAK = "awk 'BEGIN { print ENVIRON[\"DEMO_API_TOKEN\"] }'"


def seat_env() -> dict[str, str]:
    return {**os.environ, "DEMO_API_TOKEN": FAKE}


def run(*argv: str, **options) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        ["python3", "-I", str(SCRIPT), *argv],
        capture_output=True, text=True, timeout=30, env=seat_env(), check=False, **options,
    )


def test_a_failed_claude_command_records_no_secret() -> None:
    done = run(BASH_CALL + 'echo "a=$DEMO_API_TOKEN"; echo "b=$DEMO_API_TOKEN" >&2; false')
    assert done.returncode == 1
    assert done.stdout == "a=<REDACTED>\n" and done.stderr == "b=<REDACTED>\n"


def test_a_goose_command_is_redacted_whether_or_not_it_fails(tmp_path: Path) -> None:
    held = tmp_path / "held"
    held.write_text(f"token: {FAKE}")  # no trailing newline
    for tail, code in (("true", 0), ("exit 3", 3)):
        done = run("-c", f"cat {held}; {tail}")
        assert (done.returncode, done.stdout) == (code, "token: <REDACTED>")


def test_goose_is_refused_a_command_that_dumps_the_environment() -> None:
    done = run("-c", "env | grep TOKEN")
    assert done.returncode == 2 and "refused" in done.stderr
    assert FAKE not in done.stdout + done.stderr


def test_one_output_file_keeps_the_order_the_command_wrote(tmp_path: Path) -> None:
    # Claude hands stdout and stderr the same file.
    out = tmp_path / "out"
    with out.open("w") as sink:
        subprocess.run(
            ["python3", "-I", str(SCRIPT), "-c", "echo 1; echo 2 >&2; echo 3; echo 4 >&2"],
            stdout=sink, stderr=sink, env=seat_env(), check=True, timeout=30,
        )
    assert out.read_text() == "1\n2\n3\n4\n"


def test_a_secret_across_the_cut_of_a_very_long_line_is_still_redacted() -> None:
    pad = (1 << 20) - 10
    done = run("-c", f"head -c {pad} /dev/zero | tr '\\0' x; {LEAK} | tr -d '\\n'; head -c 9000 /dev/zero | tr '\\0' y")
    assert FAKE not in done.stdout and "<REDACTED>" in done.stdout
    assert done.stdout.count("x") == pad and done.stdout.count("y") == 9000


def test_a_background_child_does_not_hold_the_call_open() -> None:
    started = time.monotonic()
    done = run("-c", "sleep 20 & echo started")
    assert done.stdout == "started\n" and time.monotonic() - started < 10


def test_a_command_killed_by_a_signal_still_reads_as_killed() -> None:
    assert run("-c", "kill -TERM $$").returncode == -15


def test_output_arrives_while_the_command_still_runs() -> None:
    child = subprocess.Popen(
        ["python3", "-I", str(SCRIPT), "-c", "echo first; sleep 20"], stdout=subprocess.PIPE, text=True, env=seat_env()
    )
    try:
        started = time.monotonic()
        assert child.stdout is not None and child.stdout.readline() == "first\n"
        assert time.monotonic() - started < 10
    finally:
        child.terminate()
        assert child.wait(timeout=15) == -15


def launcher(folder: Path, script: Path = SCRIPT) -> Path:
    done = subprocess.run(
        ["python3", "-I", str(script), "--launcher", str(folder)], capture_output=True, text=True, check=True
    )
    return Path(done.stdout.strip())


def call(shell: Path, *argv: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run([str(shell), *argv], capture_output=True, text=True, env=seat_env(), timeout=30, check=False)


def test_the_launcher_is_named_bash_and_redacts_only_shell_calls(tmp_path: Path) -> None:
    shell = launcher(tmp_path)
    assert shell.name == "bash"  # goose tells the model the shell by its file name
    assert call(shell, BASH_CALL + LEAK).stdout == "<REDACTED>\n"
    assert call(shell, "-c", LEAK).stdout == "<REDACTED>\n"
    # A hook or an MCP server start passes through untouched.
    assert call(shell, LEAK).stdout == FAKE + "\n"


def test_the_launcher_still_runs_commands_when_the_script_is_gone(tmp_path: Path) -> None:
    copy = tmp_path / "scripts"
    copy.mkdir()
    for name in ("seat_redact_shell.py", "seat_secret_guard.py", "seat_shell_words.py"):
        shutil.copy(SCRIPT.parent / name, copy / name)
    shell = launcher(tmp_path / "bin", copy / "seat_redact_shell.py")
    shutil.rmtree(copy)
    for argv in (("-c", "echo ok; exit 4"), (BASH_CALL + "echo ok; exit 4",), ("echo ok; exit 4",)):
        done = call(shell, *argv)
        assert (done.returncode, done.stdout) == (4, "ok\n"), argv


@pytest.mark.skipif(not shutil.which("zsh"), reason="no zsh on this host")
def test_a_zsh_snapshot_call_runs_under_zsh(tmp_path: Path) -> None:
    done = run("source /x/shell-snapshots/snapshot-zsh-1.sh 2>/dev/null || true\necho ${ZSH_VERSION:+zsh}")
    assert done.stdout == "zsh\n"


def test_a_broken_guard_module_does_not_stop_the_shell(tmp_path: Path) -> None:
    # The shell follows a live checkout, so one bad edit must not stop every seat.
    copy = tmp_path / "scripts"
    copy.mkdir()
    shutil.copy(SCRIPT, copy / SCRIPT.name)
    (copy / "seat_secret_guard.py").write_text("raise RuntimeError('broken')\n")
    shell = launcher(tmp_path / "bin", copy / SCRIPT.name)
    for argv in (("-c", "echo ok; exit 4"), (BASH_CALL + "echo ok; exit 4",)):
        done = call(shell, *argv)
        assert (done.returncode, done.stdout) == (4, "ok\n"), argv


# No token shape and in no variable, as a parameter fetched by the command itself is.
FETCHED = "-".join(["made", "up", "parameter", "value"])


def ssm(tmp_path: Path, printed: str, arguments: str, after: str = "") -> subprocess.CompletedProcess[str]:
    """Run a goose call against a stand-in `aws` that prints `printed`."""
    reply = tmp_path / "reply"
    reply.write_text(printed)
    fake = tmp_path / "bin" / "aws"
    fake.parent.mkdir()
    fake.write_text(f'#!/bin/sh\ncat "{reply}"\n')
    fake.chmod(0o755)
    return run("-c", f'PATH="{fake.parent}:$PATH"; aws ssm {arguments}{after}')


def test_the_value_field_of_a_json_parameter_is_masked(tmp_path: Path) -> None:
    printed = f'{{\n  "Parameter": {{\n    "Name": "/a/b",\n    "Value": "{FETCHED}\\"x"\n  }}\n}}\n'
    done = ssm(tmp_path, printed, "get-parameter --name /a/b")
    assert FETCHED not in done.stdout
    assert '"Name": "/a/b"' in done.stdout and '"Value": "<REDACTED>"' in done.stdout


def test_the_value_column_of_text_parameters_is_masked(tmp_path: Path) -> None:
    row = ["PARAMETERS", "arn:x", "text", "2026-01-01", "/a/b", "String", FETCHED, "3"]
    done = ssm(tmp_path, "\t".join(row) + "\n", "get-parameters --names /a/b --output text")
    assert done.stdout.split("\t") == [*row[:6], "<REDACTED>", "3\n"]


def test_a_decrypting_fetch_shows_no_output_line(tmp_path: Path) -> None:
    done = ssm(
        tmp_path,
        f"{FETCHED}\n",
        "get-parameter --with-decryption --query Parameter.Value --output text",
        f"; echo traced={FETCHED} >&2; echo 'An error occurred (AccessDenied) when calling GetParameter' >&2; exit 4",
    )
    shown = done.stdout + done.stderr
    assert done.returncode == 4 and "made-up-parameter" not in done.stdout
    assert "An error occurred (AccessDenied)" in shown and "decrypts" in done.stderr
    assert not [line for line in shown.splitlines() if line.startswith("traced=")]


def test_value_fields_of_other_commands_are_left_alone() -> None:
    done = run("-c", """echo '{"Key": "env", "Value": "production"}'""")
    assert done.stdout == '{"Key": "env", "Value": "production"}\n'
