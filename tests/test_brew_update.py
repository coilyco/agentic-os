"""Tests for the sealed Homebrew update bridge."""

from __future__ import annotations

import importlib.util
import subprocess
from pathlib import Path


def _load_brew_module():
    source = (
        Path(__file__).resolve().parents[1]
        / ".umbra"
        / "guardfiles"
        / "aosguard"
        / "brew_update.py"
    )
    spec = importlib.util.spec_from_file_location("aosguard_brew_update", source)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"cannot load brew module from {source}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


brew_update = _load_brew_module()


class _Runner:
    """Records argv and replays canned stdout for the capturing calls."""

    def __init__(
        self,
        listed: str = "",
        outdated_stdout: list[str] | None = None,
        fail_on: list[str] | None = None,
    ):
        self.calls: list[list[str]] = []
        self.listed = listed
        self.outdated_stdout = outdated_stdout or [""]
        self.fail_on = fail_on
        self._outdated_seen = 0

    def __call__(self, argv, **kwargs):
        self.calls.append(list(argv))
        if self.fail_on is not None and list(argv) == self.fail_on:
            raise subprocess.CalledProcessError(1, list(argv))
        stdout = ""
        if argv[:2] == ["brew", "list"]:
            stdout = self.listed
        elif argv[:2] == ["brew", "outdated"]:
            index = min(self._outdated_seen, len(self.outdated_stdout) - 1)
            stdout = self.outdated_stdout[index]
            self._outdated_seen += 1
        return subprocess.CompletedProcess(argv, 0, stdout=stdout, stderr="")


def test_our_formulae_come_from_brew_not_a_tracked_list():
    runner = _Runner(
        listed="jq\ncoilyco-flight-deck/tap/aos\nripgrep\ncoilyco-flight-deck/tap/umbra\n"
    )
    assert brew_update.ours(runner) == [
        "coilyco-flight-deck/tap/aos",
        "coilyco-flight-deck/tap/umbra",
    ]


def test_metadata_refresh_precedes_every_read_and_upgrade():
    runner = _Runner(listed="coilyco-flight-deck/tap/aos\n")
    brew_update.run(runner, lambda _line: None)
    assert runner.calls[0] == ["brew", "update"]


def test_our_tap_upgrades_before_the_general_upgrade():
    runner = _Runner(listed="coilyco-flight-deck/tap/aos\n")
    brew_update.run(runner, lambda _line: None)
    upgrades = [c for c in runner.calls if c[:2] == ["brew", "upgrade"]]
    assert upgrades == [
        ["brew", "upgrade", "coilyco-flight-deck/tap/aos"],
        ["brew", "upgrade"],
    ]


def test_no_tap_formulae_skips_the_targeted_upgrade():
    runner = _Runner(listed="jq\nripgrep\n")
    brew_update.run(runner, lambda _line: None)
    upgrades = [c for c in runner.calls if c[:2] == ["brew", "upgrade"]]
    assert upgrades == [["brew", "upgrade"]]


def test_formula_left_outdated_after_upgrade_is_a_nonzero_exit():
    runner = _Runner(
        listed="coilyco-flight-deck/tap/aos\n",
        outdated_stdout=[
            "coilyco-flight-deck/tap/aos (0.296.0) < 0.297.0",
            "coilyco-flight-deck/tap/aos (0.296.0) < 0.297.0",
        ],
    )
    assert brew_update.run(runner, lambda _line: None) == 1


def test_everything_current_after_upgrade_is_a_zero_exit():
    runner = _Runner(
        listed="coilyco-flight-deck/tap/aos\n",
        outdated_stdout=["coilyco-flight-deck/tap/aos (0.296.0) < 0.297.0", ""],
    )
    assert brew_update.run(runner, lambda _line: None) == 0


def test_missing_brew_reports_rather_than_traces(monkeypatch, capsys, tmp_path):
    def _absent(*_args, **_kwargs):
        raise FileNotFoundError("brew")

    assert brew_update.main(_absent, tmp_path / "brew.lock") == 2
    assert "brew is not on PATH" in capsys.readouterr().err


def test_a_failed_tap_upgrade_still_runs_the_general_upgrade():
    """One unbuildable formula in our tap must not cost every other update."""
    runner = _Runner(
        listed="coilyco-flight-deck/tap/agent-compose\n",
        fail_on=["brew", "upgrade", "coilyco-flight-deck/tap/agent-compose"],
    )
    exit_code = brew_update.run(runner, lambda _line: None)

    assert ["brew", "upgrade"] in runner.calls
    assert exit_code == 1


def test_a_failed_upgrade_is_nonzero_even_when_nothing_reads_outdated():
    runner = _Runner(
        listed="coilyco-flight-deck/tap/agent-compose\n",
        outdated_stdout=[""],
        fail_on=["brew", "upgrade", "coilyco-flight-deck/tap/agent-compose"],
    )
    assert brew_update.run(runner, lambda _line: None) == 1


def test_a_second_update_during_a_running_one_refuses_and_runs_no_brew(capsys, tmp_path):
    """COI-1962: two interleaved upgrades leave half-upgraded links."""
    lock = tmp_path / "brew.lock"
    second = _Runner(listed="coilyco-flight-deck/tap/aos\n")

    with brew_update.single_instance(lock):
        assert brew_update.main(second, lock) == brew_update.EXIT_ALREADY_RUNNING

    assert second.calls == []
    assert "already running" in capsys.readouterr().err


def test_the_lock_is_held_while_brew_runs_and_free_afterwards(tmp_path):
    lock = tmp_path / "brew.lock"
    seen: list[int] = []

    def _probe(argv, **kwargs):
        if argv[:2] == ["brew", "update"]:
            seen.append(brew_update.main(_Runner(), lock))
        return subprocess.CompletedProcess(argv, 0, stdout="", stderr="")

    assert brew_update.main(_probe, lock) == 0
    assert seen == [brew_update.EXIT_ALREADY_RUNNING]
    assert brew_update.main(_Runner(), lock) == 0


def test_a_failed_run_releases_the_lock(tmp_path):
    lock = tmp_path / "brew.lock"
    failing = _Runner(fail_on=["brew", "update"])

    assert brew_update.main(failing, lock) == 1
    assert brew_update.main(_Runner(), lock) == 0
