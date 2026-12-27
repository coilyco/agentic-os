"""The shared CI wait helper keeps its floor and backs off on a spent quota."""

from __future__ import annotations

import importlib.util
from pathlib import Path

import pytest

SCRIPT = Path(__file__).resolve().parent.parent / ".agents/composed/coding-core-git/scripts/wait-ci.py"
spec = importlib.util.spec_from_file_location("wait_ci", SCRIPT)
assert spec and spec.loader
wait_ci = importlib.util.module_from_spec(spec)
spec.loader.exec_module(wait_ci)

A = ("owner/a", "a" * 40)
B = ("owner/b", "b" * 40)


def run(conclusion: str, status: str = "completed") -> dict[str, str]:
    return {"workflowName": "ci", "status": status, "conclusion": conclusion}


def drive(replies, targets=(A,), interval=60, timeout=3600, reset=0):
    """Feed each target its queued replies, and record every sleep on a fake clock."""
    queues = {target: list(values) for target, values in replies.items()}
    now, sleeps, calls = [0.0], [], []

    def fetch(repo, sha):
        calls.append(repo)
        value = queues[(repo, sha)].pop(0)
        if isinstance(value, Exception):
            raise value
        return value

    def sleep(seconds):
        sleeps.append(seconds)
        now[0] += seconds

    code = wait_ci.wait(
        targets, interval, timeout, fetch=fetch, reset=lambda: reset,
        sleep=sleep, clock=lambda: now[0],
    )
    return code, sleeps, calls


def test_a_settled_commit_is_not_asked_again() -> None:
    code, sleeps, calls = drive(
        {A: [[run("success")]], B: [[run("", "queued")], [run("skipped")]]}, targets=(A, B)
    )
    assert (code, sleeps, calls) == (0, [60], ["owner/a", "owner/b", "owner/b"])


def test_the_interval_never_goes_under_the_floor() -> None:
    _, sleeps, _ = drive({A: [[], [run("success")]]}, interval=3)
    assert sleeps == [60]


def test_red_outranks_green() -> None:
    code, _, _ = drive({A: [[run("success")]], B: [[run("failure")]]}, targets=(A, B))
    assert code == 1


def test_an_empty_list_is_pending_until_the_timeout() -> None:
    code, _, _ = drive({A: [[], []]}, timeout=120)
    assert code == 2


def test_a_rate_limit_waits_for_the_reset_then_doubles() -> None:
    limited = wait_ci.RateLimited("HTTP 403: API rate limit exceeded")
    code, sleeps, _ = drive({A: [limited, limited, [run("success")]]}, reset=0)
    assert (code, sleeps) == (0, [60, 120])
    _, sleeps, _ = drive({A: [limited, [run("success")]]}, reset=500)
    assert sleeps == [500]


def test_it_gives_up_on_a_commit_it_cannot_read() -> None:
    denied = wait_ci.Unreadable("HTTP 403: Resource not accessible")
    code, _, calls = drive({A: [denied] * 5})
    assert (code, len(calls)) == (3, 5)


def test_a_short_sha_is_refused() -> None:
    with pytest.raises(SystemExit):
        wait_ci.main(["owner/a@abc1234"])
