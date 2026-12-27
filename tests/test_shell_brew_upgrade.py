"""Behavioral coverage for the shared-shell brew upgrade refresh (COI-955)."""

from __future__ import annotations

import os
from pathlib import Path
import shlex
import subprocess


REPO_ROOT = Path(__file__).resolve().parent.parent
COMMON_SH = REPO_ROOT / "shell" / "common.sh"


def _run_brew(
    tmp_path: Path, *args: str, update_exit: int = 0
) -> tuple[subprocess.CompletedProcess[str], list[str]]:
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    log = tmp_path / "calls.log"
    stub = bin_dir / "brew"
    stub.write_text(
        "#!/bin/sh\n"
        f'echo "$*" >> {shlex.quote(str(log))}\n'
        f'[ "$1" = update ] && exit {update_exit}\n'
        "exit 0\n",
        encoding="utf-8",
    )
    stub.chmod(0o755)
    env = os.environ.copy()
    env.update(
        {
            "HOME": str(tmp_path / "home"),
            "PATH": f"{bin_dir}:/usr/bin:/bin",
            "_SIREN_SHELL_ENV": "1",
        }
    )
    command = " ".join(
        [
            f"source {shlex.quote(str(COMMON_SH))}",
            "&&",
            "brew",
            *(shlex.quote(arg) for arg in args),
        ]
    )
    result = subprocess.run(
        ["/bin/bash", "--noprofile", "--norc", "-c", command],
        cwd=REPO_ROOT,
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )
    calls = log.read_text(encoding="utf-8").splitlines() if log.exists() else []
    return result, calls


def test_upgrade_refreshes_tap_metadata_first(tmp_path: Path) -> None:
    result, calls = _run_brew(tmp_path, "upgrade", "coilyco-flight-deck/tap/aos")

    assert result.returncode == 0, result.stderr
    assert calls == ["update", "upgrade coilyco-flight-deck/tap/aos"]


def test_upgrade_fails_loudly_when_the_refresh_fails(tmp_path: Path) -> None:
    result, calls = _run_brew(tmp_path, "upgrade", "aos", update_exit=1)

    assert result.returncode == 1
    assert calls == ["update"]
    assert "stale tap metadata" in result.stderr


def test_other_subcommands_pass_straight_through(tmp_path: Path) -> None:
    result, calls = _run_brew(tmp_path, "list", "--versions", "aos")

    assert result.returncode == 0, result.stderr
    assert calls == ["list --versions aos"]
