"""Tests for the seat native tool guard (COI-4299)."""

from __future__ import annotations

import json
import subprocess
import sys
from pathlib import Path

import pytest

SCRIPT = Path(__file__).parents[1] / "scripts" / "seat_native_tool_guard.py"


def run(tool: str, env: dict[str, str]) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(SCRIPT)],
        input=json.dumps({"tool_name": tool, "tool_input": {"path": "/tmp/x.png"}}),
        capture_output=True,
        text=True,
        env=env,
        check=False,
    )


def test_a_treehouse_seat_is_steered_from_senduserfile_to_show_media() -> None:
    result = run("SendUserFile", {"ATERM_SESSION_TOKEN": "t"})
    assert result.returncode == 2
    assert "mcp__treehouse__show_media" in result.stderr


def test_a_session_outside_treehouse_is_untouched() -> None:
    assert run("SendUserFile", {}).returncode == 0
    assert run("SendUserFile", {"ATERM_SESSION_TOKEN": ""}).returncode == 0


@pytest.mark.parametrize("tool", ["Bash", "Read", "mcp__treehouse__show_media", "PushNotification"])
def test_every_other_tool_passes_inside_a_seat(tool: str) -> None:
    assert run(tool, {"ATERM_SESSION_TOKEN": "t"}).returncode == 0


def test_unreadable_input_fails_open() -> None:
    result = subprocess.run(
        [sys.executable, str(SCRIPT)], input="not json", capture_output=True, text=True,
        env={"ATERM_SESSION_TOKEN": "t"}, check=False,
    )
    assert result.returncode == 0
