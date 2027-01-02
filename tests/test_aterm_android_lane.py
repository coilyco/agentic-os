"""Tests for the CI emulator lane's step runner (COI-3591), with no emulator."""

from __future__ import annotations

import argparse
import importlib.util
import json
from pathlib import Path

import pytest

CI = Path(__file__).resolve().parent.parent / "scripts" / "ci"


def _load():
    spec = importlib.util.spec_from_file_location("aterm_android_lane", CI / "aterm_android_lane.py")
    assert spec and spec.loader
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


class FakePage:
    def __init__(self, answers: list[object] | None = None) -> None:
        self.scripts: list[str] = []
        self.answers = answers or []

    def wait_selector(self, css: str, wait: float = 20) -> None:
        self.waited = css

    def js(self, expression: str) -> object:
        self.scripts.append(expression)
        return self.answers.pop(0) if self.answers else None

    def text(self) -> str:
        return ""


def _lane(tmp_path: Path, page: FakePage):
    lane_mod = _load()
    args = argparse.Namespace(out=str(tmp_path), apk="a.apk", socket="s", seat="x", seat_log="l", refuse_file="r", steps="p")
    lane = lane_mod.Lane(args, {"steps": []})
    lane.page = page
    return lane_mod, lane


def test_fill_sends_a_script_with_balanced_braces_that_ends_in_an_input_event(tmp_path: Path) -> None:
    _, lane = _lane(tmp_path, FakePage())
    lane.op_fill({"selector": "#composer-input", "text": "hello"})
    script = lane.page.scripts[0]
    assert "}}" not in script.replace("}))})()", "")
    assert script.count("{") == script.count("}")
    assert script.count("(") == script.count(")")
    assert script.endswith("e.dispatchEvent(new Event('input',{bubbles:true}))})()")
    assert json.dumps("hello") in script


def test_a_saved_value_is_put_into_a_later_script(tmp_path: Path) -> None:
    _, lane = _lane(tmp_path, FakePage(["915"]))
    lane.op_eval({"js": "innerHeight", "save": "closed"})
    assert lane.saved == {"closed": "915"}
    assert lane.sub("innerHeight < $closed - 150") == "innerHeight < 915 - 150"
    assert lane.sub("a $missing b") == "a $missing b"


def test_a_saved_value_reaches_an_adb_argument(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    lane_mod, lane = _lane(tmp_path, FakePage())
    calls: list[tuple] = []
    monkeypatch.setattr(lane_mod, "adb", lambda *args, check=False: calls.append(args) or "ok")
    lane.saved["state"] = "abc_1-2"
    lane.op_adb({"args": ["shell", "am start -d 'x:/y?state=$state'"]})
    assert calls == [("shell", "am start -d 'x:/y?state=abc_1-2'")]


def test_an_adb_step_can_expect_its_output(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    lane_mod, lane = _lane(tmp_path, FakePage())
    monkeypatch.setattr(lane_mod, "adb", lambda *args, check=False: "isForeground=true")
    assert lane.op_adb({"args": ["shell", "x"], "expect": "isForeground=true"}) == "isForeground=true"
    with pytest.raises(lane_mod.Fail, match="expected"):
        lane.op_adb({"args": ["shell", "x"], "expect": "Stop listening"})


def test_an_assert_that_is_false_fails_with_its_reason(tmp_path: Path) -> None:
    lane_mod, lane = _lane(tmp_path, FakePage(["False"]))
    with pytest.raises(lane_mod.Fail, match="the page did not shrink"):
        lane.op_assert({"js": "false", "message": "the page did not shrink"})


def test_an_assert_that_is_true_passes_in_any_case(tmp_path: Path) -> None:
    _, lane = _lane(tmp_path, FakePage(["True"]))
    assert lane.op_assert({"js": "true"}) == "True"


def test_eval_expect_matches_case_insensitively(tmp_path: Path) -> None:
    lane_mod, lane = _lane(tmp_path, FakePage(["True", "False"]))
    lane.op_eval({"js": "x", "expect": "true"})
    with pytest.raises(lane_mod.Fail):
        lane.op_eval({"js": "x", "expect": "true"})


def test_every_op_in_every_sample_step_file_exists() -> None:
    lane_mod = _load()
    for path in sorted((CI / "lane-steps").glob("*.json")):
        plan = json.loads(path.read_text())
        assert plan["start"] in ("seat", "launch", "none"), path.name
        pending = list(plan["steps"])
        while pending:
            step = pending.pop()
            pending.extend(step.get("steps", []))
            assert hasattr(lane_mod.Lane, f"op_{step['op'].replace('-', '_')}"), f"{path.name}: no op {step['op']!r}"


def test_retry_runs_its_steps_again_until_they_pass(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    lane_mod, lane = _lane(tmp_path, FakePage())
    monkeypatch.setattr(lane_mod.time, "sleep", lambda _seconds: None)
    calls: list[int] = []

    def flaky(spec: dict) -> None:
        calls.append(1)
        if len(calls) < 3:
            raise lane_mod.Fail("not yet")

    monkeypatch.setattr(lane_mod.Lane, "op_flaky", lambda self, spec: flaky(spec), raising=False)
    assert lane.op_retry({"times": 5, "every": 1, "steps": [{"op": "flaky"}]}) == "passed on attempt 3"
    assert len(calls) == 3


def test_retry_gives_up_after_its_attempts_and_says_the_last_reason(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    lane_mod, lane = _lane(tmp_path, FakePage())
    monkeypatch.setattr(lane_mod.time, "sleep", lambda _seconds: None)

    def never(self, spec: dict) -> None:
        raise lane_mod.Fail("still no pack")

    monkeypatch.setattr(lane_mod.Lane, "op_never", never, raising=False)
    with pytest.raises(lane_mod.Fail, match="all 2 attempts failed, the last: still no pack"):
        lane.op_retry({"times": 2, "every": 1, "steps": [{"op": "never"}]})


def test_repeat_counts_passes_and_failures_without_stopping_the_run(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    lane_mod, lane = _lane(tmp_path, FakePage())
    seen: list[str] = []

    def flaky(self, spec: dict) -> None:
        seen.append(self.saved["i"])
        if self.saved["i"] in ("2", "4"):
            raise lane_mod.Fail("lost")

    monkeypatch.setattr(lane_mod.Lane, "op_flaky", flaky, raising=False)
    assert lane.op_repeat({"times": 5, "save": "rate", "steps": [{"op": "flaky"}]}) == "3/5 passed"
    assert seen == ["1", "2", "3", "4", "5"]
    assert lane.saved["rate"] == "3/5 passed"
    assert "round 2: lost" in lane.saved["rate_failures"]
    assert "round 4: lost" in lane.saved["rate_failures"]


def test_a_round_number_reaches_fill_and_the_value_wait(tmp_path: Path) -> None:
    _, lane = _lane(tmp_path, FakePage([None, "draft number 3"]))
    lane.saved["i"] = "3"
    lane.op_fill({"selector": "#composer-input", "text": "draft number $i"})
    assert json.dumps("draft number 3") in lane.page.scripts[0]
    assert lane.op_wait_value({"selector": "#composer-input", "pattern": "draft number $i$", "timeout": 1}) == "draft number 3"


def test_the_vosk_recognizer_names_its_missing_model(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    lane_mod, lane = _lane(tmp_path, FakePage())
    monkeypatch.delenv("ATERM_VOSK_MODEL", raising=False)
    with pytest.raises(lane_mod.J.Fail, match="no Vosk model"):
        lane.op_recognizer({"service": "vosk"})


def test_menu_input_passes_a_menu_that_got_only_its_cards_keys(tmp_path: Path) -> None:
    _, lane = _lane(tmp_path, FakePage())
    (tmp_path / "menu-input.bin").write_bytes(b"\r\x1b[B\r")
    lane.op_menu_input({"contains": "\r", "lacks": "a message"})


@pytest.mark.parametrize("spec", [{"empty": True}, {"lacks": "a message"}, {"contains": "\r"}])
def test_menu_input_fails_a_menu_that_was_typed_the_message(tmp_path: Path, spec: dict) -> None:
    lane_mod, lane = _lane(tmp_path, FakePage())
    (tmp_path / "menu-input.bin").write_bytes(b"a message")
    with pytest.raises(lane_mod.J.Fail):
        lane.op_menu_input(spec)


def test_seat_reply_hands_its_text_to_the_seat_and_fails_the_run_when_the_seat_refuses(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    lane_mod, lane = _lane(tmp_path, FakePage())
    lane.saved["n"] = "one"
    calls: list[list[str]] = []

    def run(cmd, **_kw):
        calls.append(cmd)
        return type("Done", (), {"returncode": 0, "stdout": "seat x replied, turn 1\n", "stderr": ""})()

    monkeypatch.setattr(lane_mod.subprocess, "run", run)
    assert lane.op_seat_reply({"text": "Reply $n."}).startswith("seat x replied")
    assert calls[0][-4:] == ["say", "s", "x", "Reply one."]
    monkeypatch.setattr(lane_mod.subprocess, "run", lambda *_a, **_k: type("Done", (), {"returncode": 1, "stdout": "", "stderr": "no transcript"})())
    with pytest.raises(lane_mod.Fail, match="no transcript"):
        lane.op_seat_reply({"text": "again"})
