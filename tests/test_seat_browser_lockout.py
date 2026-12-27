"""Tests for the browser lockout counter (COI-1007).

The profile and its lock are made in a temp directory, so no case starts a browser.
"""

from __future__ import annotations

import importlib.util
import json
import os
from datetime import timedelta
from pathlib import Path

import pytest

SCRIPT = Path(__file__).parents[1] / "scripts" / "seat_browser_lockout.py"
SPEC = importlib.util.spec_from_file_location("seat_browser_lockout", SCRIPT)
assert SPEC and SPEC.loader
COUNTER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(COUNTER)

pytestmark = pytest.mark.skipif(os.name == "nt", reason="no SingletonLock symlink on Windows")


@pytest.fixture(autouse=True)
def seat(monkeypatch: pytest.MonkeyPatch, tmp_path: Path) -> list[tuple]:
    watched: list[tuple] = []
    monkeypatch.setenv(COUNTER.LOG_ENV, str(tmp_path / "lockouts.jsonl"))
    monkeypatch.setenv("ATERM_SESSION", "role-second")
    monkeypatch.setattr(COUNTER, "account_home", lambda: tmp_path)
    monkeypatch.setattr(COUNTER, "seat_above", lambda pid: "role-first")
    monkeypatch.setattr(COUNTER, "start_watch", lambda *args: watched.append(args))
    return watched


def held_profile(tmp_path: Path) -> str:
    profile = tmp_path / "profile"
    profile.mkdir()
    (profile / "SingletonLock").symlink_to(f"host-{os.getpid()}")
    return str(profile)


def refusal(profile: str, server: str = "playwright_director") -> dict:
    error = f"### Error\nError: Browser is already in use for {profile}, use --isolated to run multiple instances"
    tool = f"mcp__{server}__browser_navigate"
    return {"hook_event_name": "PostToolUseFailure", "tool_name": tool, "error": error}


def lockouts() -> list[dict]:
    return [r for r in COUNTER.records(COUNTER.log_path()) if r["kind"] == "lockout"]


def test_a_refusal_is_logged_with_its_holder_and_tells_the_seat_who(tmp_path: Path, seat: list) -> None:
    profile = held_profile(tmp_path)

    hint = COUNTER.handle(refusal(profile))

    [event] = lockouts()
    assert (event["role"], event["seat"], event["holder"]) == ("director", "role-second", "role-first")
    assert event["holder_pid"] == os.getpid()
    assert seat == [(event["id"], profile, os.getpid())]
    assert "role-first" in hint and "treehouse browser holders director" in hint


def test_a_retry_against_the_same_holder_counts_once(tmp_path: Path) -> None:
    profile = held_profile(tmp_path)

    assert COUNTER.handle(refusal(profile))
    assert COUNTER.handle(refusal(profile))

    assert len(lockouts()) == 1


def test_other_failures_and_other_servers_are_not_counted(tmp_path: Path) -> None:
    profile = held_profile(tmp_path)

    assert COUNTER.handle({**refusal(profile), "error": "Timeout 30000ms"}) == ""
    assert COUNTER.handle(refusal(profile, server="linear")) == ""

    assert lockouts() == []


def test_the_watch_records_the_wait_once_the_lock_goes(tmp_path: Path) -> None:
    profile = held_profile(tmp_path)
    COUNTER.handle(refusal(profile))
    [event] = lockouts()
    (Path(profile) / "SingletonLock").unlink()

    COUNTER.watch(event["id"], profile, os.getpid(), poll=0)

    assert "1 lockouts in the last 7 days" in COUNTER.report(7)
    assert "role-second refused, role-first held it, 0m0" in COUNTER.report(7)


def test_the_report_separates_a_lock_still_held_from_an_end_it_never_saw(tmp_path: Path) -> None:
    profile = held_profile(tmp_path)
    earlier = COUNTER.stamp(COUNTER.now() - timedelta(minutes=12))
    base = {"kind": "lockout", "role": "director", "holder": "", "profile": profile, "at": earlier}
    COUNTER.append(COUNTER.log_path(), {**base, "id": "a", "seat": "one", "holder_pid": os.getpid()})
    COUNTER.append(COUNTER.log_path(), {**base, "id": "b", "seat": "two", "holder_pid": 0})

    out = COUNTER.report(7)

    assert "longest 12m0" in out
    assert "so far, still held" in out
    assert "held it, end not recorded" in out


def test_the_report_says_when_the_host_is_not_counting(tmp_path: Path) -> None:
    assert "NOT WIRED" in COUNTER.report(7)

    settings = tmp_path / ".claude" / "settings.json"
    settings.parent.mkdir()
    group = {"matcher": "x", "hooks": [{"command": str(SCRIPT)}]}
    settings.write_text(json.dumps({"hooks": {"PostToolUseFailure": [group]}}))

    assert "hook: wired" in COUNTER.report(7)


def goose_failure(server: str = "playwright_director") -> dict:
    return {"event": "PostToolUseFailure", "tool_name": f"{server}__browser_navigate", "session_id": "s-1"}


@pytest.fixture
def goose_home(monkeypatch: pytest.MonkeyPatch, tmp_path: Path) -> Path:
    monkeypatch.setenv("HOME", str(tmp_path))
    return tmp_path


def test_a_goose_failure_takes_its_words_from_the_wrapper_once(goose_home: Path) -> None:
    profile = held_profile(goose_home)
    assert COUNTER.handle(goose_failure()) == "", "a failure with no refusal behind it"

    # This process's parent stands in for goose, which starts the wrapper and the hook.
    COUNTER.note_refusal(refusal(profile)["error"])
    assert "role-first" in COUNTER.handle(goose_failure())
    [event] = lockouts()
    assert (event["role"], event["profile"]) == ("director", profile)
    assert COUNTER.handle(goose_failure()) == "", "the refusal is used up"


def test_a_stale_refusal_is_not_charged_to_a_later_failure(goose_home: Path) -> None:
    COUNTER.note_refusal(refusal(held_profile(goose_home))["error"])
    [left] = COUNTER.refusals().iterdir()
    os.utime(left, (0, 0))
    assert COUNTER.handle(goose_failure()) == ""
    assert lockouts() == []


def test_another_tools_failure_leaves_the_refusal_alone(goose_home: Path) -> None:
    COUNTER.note_refusal(refusal(held_profile(goose_home))["error"])
    assert COUNTER.handle(goose_failure("linear")) == ""
    assert len(list(COUNTER.refusals().iterdir())) == 1


def test_a_seat_whose_error_already_names_the_holder_is_not_told_twice(tmp_path: Path) -> None:
    payload = refusal(held_profile(tmp_path))
    payload["error"] += "\n" + COUNTER.held_by(payload["error"])

    assert payload["error"].count("held by role-first") == 1
    assert COUNTER.handle(payload) == ""
    assert len(lockouts()) == 1
