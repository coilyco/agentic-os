"""The restart guard blocks on a draft or lost mail, and only prints a prompt."""
from __future__ import annotations

import importlib.util
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def _load():
    spec = importlib.util.spec_from_file_location("aterm_restart_guard", ROOT / "scripts" / "aterm_restart_guard.py")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def seat(name: str, state: str = "idle", pending: int = 0, age: int = 5, drafting: bool = False) -> dict:
    return {"name": name, "state": state, "pending": pending, "state_seconds": age, "operator_drafting": drafting}


def roster(*seats: dict, durable: bool = False) -> dict:
    return {"sessions": list(seats), **({"mail_durable": True} if durable else {})}


def test_a_prompt_is_printed_with_its_age_and_never_blocks() -> None:
    guard = _load()
    held = roster(seat("a"), seat("prod-director", "prompt", age=8000, pending=2), durable=True)

    assert guard.blockers(held) == []
    assert guard.waiting(held) == ["prod-director for 8000s pending=2"]


def test_queued_messages_block_and_name_the_seat_and_count() -> None:
    guard = _load()

    got = guard.blockers(roster(seat("busy", "busy", pending=12), seat("quiet", pending=1), seat("clean")))

    assert got == [
        "busy state=busy for 5s pending=12 would lose 12 queued message(s)",
        "quiet state=idle for 5s pending=1 would lose 1 queued message(s)",
    ]


def test_a_daemon_that_keeps_mail_is_not_blocked_by_it_and_a_draft_still_is() -> None:
    guard = _load()

    got = guard.blockers(roster(seat("busy", "busy", pending=12), seat("typing", drafting=True, age=3), durable=True))

    assert got == ["typing state=idle for 3s pending=0 operator_drafting"]


def test_a_daemon_older_than_the_rename_still_blocks_on_its_draft() -> None:
    guard = _load()
    old = {"name": "typing", "state": "idle", "pending": 0, "state_seconds": 3, "kai_drafting": True}

    assert guard.blockers(roster(old, durable=True)) == ["typing state=idle for 3s pending=0 operator_drafting"]


def test_the_clear_report_names_carried_mail_and_says_merges_are_unseen() -> None:
    guard = _load()
    said: list[str] = []

    code = guard.wait_until_clear(
        lambda: roster(seat("busy", "busy", pending=2), durable=True), reads=1, interval=0, timeout=999, say=said.append, sleep=lambda _s: None
    )

    assert code == 0
    assert said[0] == "queued, kept over the restart: busy pending=2"
    assert "merges in progress are not visible" in said[1]


def test_it_returns_zero_after_the_required_clear_reads_in_a_row() -> None:
    guard = _load()
    reads = iter(
        roster(found) for found in [seat("a", drafting=True), seat("a"), seat("a", pending=1), seat("a"), seat("a"), seat("a")]
    )
    said: list[str] = []

    code = guard.wait_until_clear(lambda: next(reads), reads=3, interval=0, timeout=999, say=said.append, sleep=lambda _s: None)

    assert code == 0
    assert said[-1].startswith("clear: 3 reads")
    assert sum(line.startswith("blocking:") for line in said) == 2


def test_it_gives_up_at_the_timeout_and_names_the_last_blocker() -> None:
    guard = _load()
    clock = iter(range(0, 100, 10))
    said: list[str] = []

    code = guard.wait_until_clear(
        lambda: roster(seat("prod-director", pending=3, age=60)),
        reads=3,
        interval=0,
        timeout=25,
        say=said.append,
        sleep=lambda _s: None,
        now=lambda: float(next(clock)),
    )

    assert code == 1
    assert said[-1] == "timeout, still blocking: prod-director state=idle for 60s pending=3 would lose 3 queued message(s)"


def test_queued_messages_name_who_sent_them() -> None:
    guard = _load()
    owl = {**seat("held", "prompt", pending=3), "pending_from": ["prod-director Owl", "eng-platform Beetle"]}

    assert guard.waiting(roster(owl, durable=True)) == ["held for 5s pending=3 from prod-director Owl, eng-platform Beetle"]
    assert guard.blockers(roster(owl)) == [
        "held state=prompt for 5s pending=3 from prod-director Owl, eng-platform Beetle would lose 3 queued message(s)"
    ]
    assert guard.carried(roster(owl, durable=True)) == ["held pending=3 from prod-director Owl, eng-platform Beetle"]


def test_the_clear_report_names_a_seat_parked_at_a_prompt() -> None:
    guard = _load()
    said: list[str] = []

    code = guard.wait_until_clear(
        lambda: roster(seat("prod-director", "prompt", age=4000), durable=True), reads=1, interval=0, timeout=999, say=said.append, sleep=lambda _s: None
    )

    assert code == 0
    assert said[0] == "at a prompt, kept over the restart: prod-director for 4000s pending=0"


def test_the_binary_is_found_off_path_in_a_package_manager_directory(tmp_path, monkeypatch) -> None:
    guard = _load()
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    tool = bin_dir / "aterm"
    tool.write_text("#!/bin/sh\n")
    tool.chmod(0o755)
    monkeypatch.setenv("PATH", str(tmp_path / "empty"))
    monkeypatch.setattr(guard, "FALLBACK_DIRS", (str(bin_dir),))
    assert guard.resolve_binary() == str(tool)


def test_a_missing_binary_fails_naming_everything_it_searched(tmp_path, monkeypatch) -> None:
    guard = _load()
    monkeypatch.setenv("PATH", str(tmp_path / "empty"))
    monkeypatch.setattr(guard, "FALLBACK_DIRS", (str(tmp_path / "nowhere"),))
    try:
        guard.resolve_binary()
    except RuntimeError as err:
        assert "treehouse, aterm" in str(err) and str(tmp_path / "nowhere") in str(err)
    else:
        raise AssertionError("a missing binary should raise")
