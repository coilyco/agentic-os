"""Tests for the rule-claim Stop guard and its matcher (COI-5144).

Every case feeds a final assistant message to the hook and reads its verdict. Nothing
here reads a transcript or touches a settings file.
"""

from __future__ import annotations

import importlib.util
import json
import subprocess
import sys
from pathlib import Path

import pytest

SCRIPTS = Path(__file__).parents[1] / "scripts"
SCRIPT = SCRIPTS / "seat_rule_claim_guard.py"
sys.path.insert(0, str(SCRIPTS))
SPEC = importlib.util.spec_from_file_location("seat_rule_claim_guard", SCRIPT)
assert SPEC and SPEC.loader
GUARD = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(GUARD)


def run_hook(payload: object) -> subprocess.CompletedProcess:
    return subprocess.run(
        [sys.executable, "-I", str(SCRIPT)],
        input=payload if isinstance(payload, str) else json.dumps(payload),
        capture_output=True,
        text=True,
        timeout=30,
    )


def stop(message: object, **extra: object) -> dict:
    return {"hook_event_name": "Stop", "last_assistant_message": message, **extra}


@pytest.mark.parametrize(
    "message",
    [
        "From now on I check inboxes before any daemon restart.",
        "Going forward, tests run on ser8 or CI.",
        "The rule now is one scheduled restart live.",
        "I adopted this as the rule on the record.",
        "That is a standing rule for the fleet.",
        "I'll make it the rule. Done otherwise.",
        "I’ll make that the standing rule.",
        "Done.\n\nThe rule going forward is to ask first.",
    ],
)
def test_a_rule_claim_with_no_written_home_is_refused(message: str) -> None:
    assert GUARD.refusal(message)


@pytest.mark.parametrize(
    "message",
    [
        "From now on I check inboxes. Written in AGENTS.md.",
        "Going forward, ask first. See docs/native-shadow.md.",
        "Standing rule, landed in e939d038.",
        "Going forward the guard runs, merged in coilyco/agentic-os#947.",
        "Going forward the guard runs, https://github.com/coilyco/agentic-os/pull/947.",
        "From now on, see .agents/skills/tooling-aosguard for why.",
    ],
)
def test_a_claim_that_names_a_commit_a_pull_request_or_a_path_passes(message: str) -> None:
    assert GUARD.refusal(message) == ""


def test_the_citation_may_sit_anywhere_in_the_message() -> None:
    assert GUARD.refusal("Opened #947 first.\n\nFrom now on every guard has a page.") == ""


@pytest.mark.parametrize(
    ("message", "refused"),
    [
        ("COI-4931 says going forward.", True),
        ("A word like defaced is no commit, and 1234567 is none either. From now on.", True),
        ("I fixed the bug in the parser.", False),
        ("", False),
    ],
)
def test_a_tracker_ref_or_a_look_alike_is_not_a_written_home(message: str, refused: bool) -> None:
    assert bool(GUARD.refusal(message)) is refused


@pytest.mark.parametrize(
    "message",
    [
        "The hook matches `from now on` and `going forward`.",
        "```\nfrom now on\n```\nNothing else.",
        "> Kai wrote: from now on ask first.\n\nUnderstood.",
    ],
)
def test_a_phrase_in_code_or_in_someone_elses_quote_is_not_a_claim(message: str) -> None:
    assert GUARD.refusal(message) == ""


def test_the_reason_names_the_phrase_and_both_ways_out() -> None:
    reason = GUARD.refusal("Going forward I will run the tests.")
    assert "going forward" in reason
    assert "AGENTS.md or skill" in reason
    assert "Reword" in reason


def test_the_hook_blocks_once_with_the_reason_in_json() -> None:
    run = run_hook(stop("From now on I check first."))
    assert run.returncode == 0
    verdict = json.loads(run.stdout)
    assert verdict["decision"] == "block"
    assert "from now on" in verdict["reason"]


def test_a_continuation_the_hook_caused_is_never_blocked_again() -> None:
    run = run_hook(stop("From now on I check first.", stop_hook_active=True))
    assert (run.returncode, run.stdout) == (0, "")


@pytest.mark.parametrize("payload", [stop(None), stop(7), {"hook_event_name": "Stop"}, stop("All done.")])
def test_a_message_it_has_nothing_to_say_about_passes_silently(payload: dict) -> None:
    run = run_hook(payload)
    assert (run.returncode, run.stdout, run.stderr) == (0, "", "")


@pytest.mark.parametrize("payload", ["not json", "[]", "null"])
def test_input_it_cannot_read_fails_open(payload: str) -> None:
    run = run_hook(payload)
    assert (run.returncode, run.stdout) == (0, "")
    assert "passed the stop" in run.stderr
