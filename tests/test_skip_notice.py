"""A hook that repo config turned off must read differently from one that passed."""
from __future__ import annotations

import tomllib
from pathlib import Path

import pytest
import yaml

from agentic_os.config import skip_notice
from agentic_os.pre_commit import check_issue_references, check_leak_guard

ROOT = Path(__file__).resolve().parent.parent


def test_skip_notice_says_nothing_was_checked(capsys: pytest.CaptureFixture[str]) -> None:
    assert skip_notice("some-hook") == 0
    assert capsys.readouterr().out == "some-hook: SKIPPED, disabled by repo config, nothing was checked\n"


def test_a_disabled_hook_prints_the_notice_and_exits_zero(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    (tmp_path / "pyproject.toml").write_text("[tool.agentic-os.leak-guard]\nenabled = false\n")
    monkeypatch.setattr("agentic_os.config.REPO_ROOT", tmp_path)
    assert check_leak_guard.main([]) == 0
    assert "leak-guard: SKIPPED" in capsys.readouterr().out


def test_an_unconfigured_opt_in_hook_says_why(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    monkeypatch.setattr("agentic_os.config.REPO_ROOT", tmp_path)
    assert check_issue_references.main([]) == 0
    assert "not configured for this repo" in capsys.readouterr().out


def test_every_shipped_hook_that_can_skip_is_verbose() -> None:
    # pre-commit hides a passing hook's stdout unless the hook is verbose.
    scripts = tomllib.loads((ROOT / "pyproject.toml").read_text())["project"]["scripts"]
    modules = {
        path.stem
        for path in (ROOT / "agentic_os" / "pre_commit").glob("*.py")
        if "skip_notice(" in path.read_text()
    }
    quiet = [
        hook["id"]
        for hook in yaml.safe_load((ROOT / ".pre-commit-hooks.yaml").read_text())
        if scripts.get(hook.get("entry", ""), "").split(":")[0].rsplit(".", 1)[-1] in modules
        and not hook.get("verbose")
    ]
    assert quiet == []
