"""Behavioral coverage for .node-version resolution through mise shims (COI-301)."""

from __future__ import annotations

import os
import shutil
import subprocess
from pathlib import Path

import pytest


REPO_ROOT = Path(__file__).resolve().parent.parent
COMMON_SH = REPO_ROOT / "shell" / "common.sh"
BASH = shutil.which("bash") or "bash"

pytestmark = pytest.mark.skipif(os.name == "nt", reason="mise shims are a POSIX path")


def _script(path: Path, body: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(f"#!/bin/sh\n{body}\n", encoding="utf-8")
    path.chmod(0o755)


def _fresh_shell(tmp_path: Path, command: str, *, with_mise: bool) -> str:
    """Source common.sh as the first shell of a terminal tree and run command."""
    bin_dir = tmp_path / "bin"
    _script(bin_dir / "node", "echo v26.0.0")
    if with_mise:
        _script(bin_dir / "mise", "exit 0")
    env = {
        key: value
        for key, value in os.environ.items()
        if key not in {"_SIREN_SHELL_ENV", "MISE_DATA_DIR"}
    }
    env.update(
        HOME=str(tmp_path / "home"),
        MISE_DATA_DIR=str(tmp_path / "mise-data"),
        PATH=f"{bin_dir}:/usr/bin:/bin",
        PROJECTS_ROOT=str(tmp_path / "projects"),
    )
    result = subprocess.run(
        [BASH, "--noprofile", "--norc", "-c", f"source '{COMMON_SH}' && {command}"],
        cwd=tmp_path,
        env=env,
        capture_output=True,
        text=True,
        check=False,
    )
    assert result.returncode == 0, result.stderr
    return result.stdout.strip()


def test_mise_shim_wins_over_the_system_node(tmp_path: Path) -> None:
    _script(tmp_path / "mise-data" / "shims" / "node", "echo v24.18.0")

    assert _fresh_shell(tmp_path, "node --version", with_mise=True) == "v24.18.0"


def test_idiomatic_node_version_files_are_enabled_for_mise(tmp_path: Path) -> None:
    _script(tmp_path / "mise-data" / "shims" / "node", "echo v24.18.0")

    out = _fresh_shell(
        tmp_path, "printenv MISE_IDIOMATIC_VERSION_FILE_ENABLE_TOOLS", with_mise=True
    )

    assert out == "node"


def test_missing_shims_dir_stays_off_path(tmp_path: Path) -> None:
    # Before mise installs any node there is no shims dir, so the system node stays.
    out = _fresh_shell(tmp_path, 'command -v node; echo "$PATH"', with_mise=True)

    node_path, path = out.splitlines()
    assert "mise-data" not in node_path
    assert "mise-data" not in path
