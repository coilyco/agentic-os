"""Tests for the rule-claim transcript audit (COI-5144).

Fixtures are transcripts written under tmp_path, so no case reads a real store.
"""

from __future__ import annotations

import importlib.util
import json
import subprocess
import sys
from datetime import datetime, timedelta, timezone
from pathlib import Path

SCRIPTS = Path(__file__).parents[1] / "scripts"
SCRIPT = SCRIPTS / "rule_claim_audit.py"
sys.path.insert(0, str(SCRIPTS))
SPEC = importlib.util.spec_from_file_location("rule_claim_audit", SCRIPT)
assert SPEC and SPEC.loader
AUDIT = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(AUDIT)

LONG_AGO = datetime(2020, 1, 1, tzinfo=timezone.utc)


def at(days_ago: int) -> str:
    return (datetime.now(timezone.utc) - timedelta(days=days_ago)).strftime("%Y-%m-%dT%H:%M:%S.000Z")


def prompt(text: str = "go") -> dict:
    return {"type": "user", "message": {"role": "user", "content": text}}


def tool_result() -> dict:
    return {"type": "user", "message": {"content": [{"type": "tool_result", "content": "ok"}]}}


def said(text: str, when: str | None = None, **extra: object) -> dict:
    return {
        "type": "assistant",
        "timestamp": when or at(1),
        "message": {"content": [{"type": "text", "text": text}]},
        **extra,
    }


def transcript(store: Path, name: str, *entries: dict) -> Path:
    path = store / "-project" / f"{name}.jsonl"
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("\n".join(json.dumps(entry) for entry in entries) + "\nnot json\n")
    return path


def test_a_claim_comes_back_as_its_sentence_its_day_and_whether_it_was_cited(tmp_path: Path) -> None:
    transcript(tmp_path, "a", prompt(), said("Context I will not repeat. From now on I check inboxes first. More context."))
    [record] = AUDIT.claims([tmp_path], LONG_AGO)
    assert record == {
        "date": at(1)[:10],
        "sentence": "From now on I check inboxes first.",
        "cited": False,
    }


def test_a_citation_anywhere_in_the_turn_marks_every_claim_in_it_cited(tmp_path: Path) -> None:
    transcript(
        tmp_path,
        "a",
        prompt(),
        said("Going forward, ask first."),
        tool_result(),
        said("Written up in docs/native-shadow.md."),
    )
    [record] = AUDIT.claims([tmp_path], LONG_AGO)
    assert record["cited"] is True


def test_a_prompt_ends_the_turn_so_a_later_citation_does_not_rescue_an_earlier_claim(tmp_path: Path) -> None:
    transcript(tmp_path, "a", prompt(), said("Going forward, ask first."), prompt(), said("See AGENTS.md."))
    [record] = AUDIT.claims([tmp_path], LONG_AGO)
    assert record["cited"] is False


def test_the_same_sentence_on_the_same_day_counts_once_and_cited_wins(tmp_path: Path) -> None:
    transcript(tmp_path, "a", prompt(), said("Going forward, ask first."))
    transcript(tmp_path, "b", prompt(), said("Going forward,  ask first. See AGENTS.md."))
    [record] = AUDIT.claims([tmp_path], LONG_AGO)
    assert record["cited"] is True


def test_subagent_lines_and_old_turns_are_left_out(tmp_path: Path) -> None:
    transcript(
        tmp_path,
        "a",
        prompt(),
        said("From now on sidechain.", isSidechain=True),
        prompt(),
        said("From now on too old.", at(60)),
    )
    assert AUDIT.claims([tmp_path], datetime.now(timezone.utc) - timedelta(days=30)) == []


def test_a_secret_shaped_value_in_a_sentence_is_redacted(tmp_path: Path) -> None:
    transcript(tmp_path, "a", prompt(), said("From now on pass --api-key=hunter2hunter2 and ghp_" + "a" * 30 + " along."))
    [record] = AUDIT.claims([tmp_path], LONG_AGO)
    assert "hunter2" not in record["sentence"]
    assert "ghp_" not in record["sentence"]


def test_a_store_reached_through_a_link_is_read_once(tmp_path: Path) -> None:
    real = tmp_path / "real"
    transcript(real, "a", prompt(), said("Going forward, ask first."))
    link = tmp_path / "link"
    link.symlink_to(real)
    stores = AUDIT.real_stores([real, link, tmp_path / "absent"])
    assert stores == [real.resolve()]
    assert len(AUDIT.claims(stores, LONG_AGO)) == 1


def test_the_verb_prints_json_lines_and_a_count_line_naming_the_store(tmp_path: Path) -> None:
    transcript(tmp_path, "a", prompt(), said("Going forward, ask first."))
    run = subprocess.run(
        [sys.executable, "-I", str(SCRIPT), "--root", str(tmp_path)],
        capture_output=True,
        text=True,
        timeout=30,
    )
    assert run.returncode == 0
    assert json.loads(run.stdout)["sentence"] == "Going forward, ask first."
    assert "1 claims, 1 uncited, from 1 store(s)" in run.stderr
