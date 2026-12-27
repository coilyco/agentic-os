"""Behavior tests for the SessionStart banner and its bundle fingerprint line (COI-222)."""
from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent.parent / "docker" / "dev-base" / "session-name.sh"
RECORD = '{"format":"agent-compose.whoami.v1","seat":"Beetle ab12","role":"eng-platform","bundle":"sha256:abc"}'
PAYLOAD = json.dumps({"workspace": {"project_dir": "/work/project"}})

# Stands in for agent-compose: logs its argv, refuses --json when told it is an old build.
FAKE = """#!/bin/sh
printf '%s\\n' "$*" >> "$FAKE_LOG"
if [ "$1 $2" = "whoami --json" ]; then
  [ -n "$FAKE_OLD" ] && exit 2
  printf '%s\\n' "$FAKE_RECORD"
  exit 0
fi
printf 'Beetle ab12\\n'
"""


def _run(tmp: Path, *, install: bool = True, env: dict[str, str] | None = None) -> tuple[str, list[str]]:
    bindir = tmp / "bin"
    bindir.mkdir()
    if install:
        fake = bindir / "agent-compose"
        fake.write_text(FAKE)
        fake.chmod(0o755)
    (bindir / "acompose").write_text("#!/bin/sh\nexit 9\n")
    (bindir / "acompose").chmod(0o755)
    base = {"PATH": f"{bindir}:/usr/bin:/bin", "FAKE_LOG": str(tmp / "log"), "FAKE_RECORD": RECORD}
    out = subprocess.run(
        [str(SCRIPT)], input=PAYLOAD, capture_output=True, text=True, check=True, env={**base, **(env or {})}
    ).stdout
    log = (tmp / "log").read_text().splitlines() if (tmp / "log").exists() else []
    return out, log


def test_prints_the_name_then_the_fingerprint_record(tmp_path: Path) -> None:
    out, log = _run(tmp_path)
    lines = out.splitlines()
    assert "Beetle ab12" in lines[0]
    assert lines[1] == RECORD
    assert log == ["whoami --target /work/project", "whoami --json --target /work/project"]


def test_a_native_launch_binding_takes_the_empty_target(tmp_path: Path) -> None:
    bound = {"AGENT_COMPOSE_SESSION_BUNDLE": "/b", "AGENT_COMPOSE_SESSION_LAYOUT": "claude"}
    out, log = _run(tmp_path, env=bound)
    assert RECORD in out.splitlines()
    assert log == ["whoami --target ", "whoami --json --target "]


def test_a_half_set_binding_keeps_the_project_walk(tmp_path: Path) -> None:
    _, log = _run(tmp_path, env={"AGENT_COMPOSE_SESSION_BUNDLE": "/b"})
    assert log[0] == "whoami --target /work/project"


def test_an_older_binary_without_json_still_names_the_session(tmp_path: Path) -> None:
    out, _ = _run(tmp_path, env={"FAKE_OLD": "1"})
    assert out.count("\n") == 1 and "Beetle ab12" in out


def test_a_record_of_another_shape_is_not_printed(tmp_path: Path) -> None:
    out, _ = _run(tmp_path, env={"FAKE_RECORD": "warning: something else"})
    assert "warning" not in out


def test_without_agent_compose_nothing_is_printed_and_acompose_is_never_used(tmp_path: Path) -> None:
    out, log = _run(tmp_path, install=False)
    assert out == "" and log == []
    assert os.access(tmp_path / "bin" / "acompose", os.X_OK)
