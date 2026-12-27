"""Tests for the seat profile wrapper (COI-1007).

A small script stands in for the Playwright MCP server, so no case starts a browser.
"""

from __future__ import annotations

import importlib.util
import io
import json
import os
import subprocess
import sys
import time
from pathlib import Path

import pytest

SCRIPTS = Path(__file__).parents[1] / "scripts"
sys.path.insert(0, str(SCRIPTS))
SPEC = importlib.util.spec_from_file_location("playwright_seat_profile", SCRIPTS / "playwright_seat_profile.py")
assert SPEC and SPEC.loader
WRAPPER = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(WRAPPER)

pytestmark = pytest.mark.skipif(os.name == "nt", reason="no flock on Windows")

# Echoes its arguments on start, then answers every request with its id and name.
SERVER = """
import json, sys
print(json.dumps({"argv": sys.argv[1:]}), flush=True)
for line in sys.stdin:
    message = json.loads(line)
    name = (message.get("params") or {}).get("name")
    print(json.dumps({"jsonrpc": "2.0", "id": message.get("id"), "result": name}), flush=True)
"""


def call(ident, name: str) -> dict:
    return {"jsonrpc": "2.0", "id": ident, "method": "tools/call", "params": {"name": name}}


class Clock:
    now = 0.0

    def __call__(self) -> float:
        return self.now


def test_only_a_quiet_browser_that_was_used_is_due() -> None:
    clock = Clock()
    traffic = WRAPPER.Traffic(600, clock)
    clock.now = 10_000
    assert not traffic.due(), "a browser never used holds nothing"

    traffic.from_client(call(1, "browser_navigate"))
    clock.now += 601
    assert not traffic.due(), "a call still running is not idle"
    traffic.from_server({"id": 1, "result": {}})
    assert not traffic.due()
    clock.now += 600
    assert traffic.due()

    traffic.from_client(call(2, "browser_close"))
    traffic.from_server({"id": 2, "result": {}})
    clock.now += 601
    assert not traffic.due()


def test_a_cancelled_call_does_not_hold_the_browser_open_forever() -> None:
    clock = Clock()
    traffic = WRAPPER.Traffic(600, clock)
    traffic.from_client(call(7, "browser_wait_for"))
    traffic.from_client({"method": "notifications/cancelled", "params": {"requestId": 7}})
    clock.now = 600

    assert traffic.due()


def test_the_close_is_sent_once_and_its_answer_never_reaches_the_harness() -> None:
    sent, out = io.BytesIO(), io.BytesIO()
    child = type("Child", (), {"stdin": sent})()
    link = WRAPPER.Relay(child, WRAPPER.Traffic(0, Clock()), out)
    link.client_line(json.dumps(call(1, "browser_navigate")).encode() + b"\n")
    link.server_line(b'{"id": 1, "result": {}}\n')

    assert link.close_if_idle() is True
    assert link.close_if_idle() is False
    assert not link.open_for_calls.is_set()

    close = json.loads(sent.getvalue().splitlines()[-1])
    assert close["params"]["name"] == "browser_close"
    link.server_line(json.dumps({"id": close["id"], "result": {}}).encode() + b"\n")
    assert link.open_for_calls.is_set()
    assert out.getvalue().splitlines() == [b'{"id": 1, "result": {}}']


def test_each_seat_gets_the_first_profile_nothing_holds(tmp_path: Path) -> None:
    profile = str(tmp_path / "role")

    first, first_lock = WRAPPER.claim_slot(profile)
    second, second_lock = WRAPPER.claim_slot(profile)
    assert (first, second) == (profile, f"{profile}-slot2")

    first_lock.close()
    again, _ = WRAPPER.claim_slot(profile)
    assert again == profile
    second_lock.close()


def test_a_browser_started_outside_the_wrapper_keeps_its_slot(tmp_path: Path) -> None:
    profile = tmp_path / "role"
    profile.mkdir()
    (profile / "SingletonLock").symlink_to(f"host-{os.getpid()}")

    directory, lock = WRAPPER.claim_slot(str(profile))

    assert directory == f"{profile}-slot2"
    lock.close()


def start(tmp_path: Path, *flags: str) -> subprocess.Popen:
    config = tmp_path / "role.json"
    config.write_text(json.dumps({"browser": {"userDataDir": str(tmp_path / "profile")}}))
    server = tmp_path / "server.py"
    server.write_text(SERVER)
    env = {k: v for k, v in os.environ.items() if k != WRAPPER.CDP_ENV}
    command = [sys.executable, str(SCRIPTS / "playwright_seat_profile.py"), *flags, "--",
               sys.executable, str(server), "--config", str(config)]
    return subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE, env=env, text=True)


def test_the_wrapper_relays_both_ways_and_gives_a_second_seat_its_own_profile(tmp_path: Path) -> None:
    first = start(tmp_path, "--slots")
    first_argv = json.loads(first.stdout.readline())["argv"]
    second = start(tmp_path, "--slots")
    second_argv = json.loads(second.stdout.readline())["argv"]

    assert "--user-data-dir" not in first_argv
    assert second_argv[-2:] == ["--user-data-dir", f"{tmp_path / 'profile'}-slot2"]

    out, _ = first.communicate(json.dumps(call(1, "browser_navigate")) + "\n", timeout=30)
    assert json.loads(out)["result"] == "browser_navigate"
    second.communicate(timeout=30)
    assert (first.returncode, second.returncode) == (0, 0)


def test_an_idle_browser_is_closed_and_the_harness_sees_only_its_own_answers(tmp_path: Path) -> None:
    seat = start(tmp_path, "--idle-minutes", "0.005")
    seat.stdout.readline()
    seat.stdin.write(json.dumps(call(1, "browser_navigate")) + "\n")
    seat.stdin.flush()
    assert json.loads(seat.stdout.readline())["id"] == 1

    time.sleep(1.5)
    out, _ = seat.communicate(json.dumps(call(2, "browser_snapshot")) + "\n", timeout=30)

    assert [json.loads(line)["id"] for line in out.splitlines()] == [2]


def test_a_mac_profile_path_moves_to_the_data_home_on_linux(monkeypatch, tmp_path: Path) -> None:
    monkeypatch.setenv("XDG_DATA_HOME", str(tmp_path))
    named = "/Users/someone/Library/Application Support/app/role"

    assert WRAPPER.host_profile(named, "linux") == str(tmp_path / "app" / "role")
    assert WRAPPER.host_profile(named, "darwin") == named
    assert WRAPPER.host_profile("/srv/profiles/role", "linux") == "/srv/profiles/role"


def test_a_refused_call_is_kept_before_the_harness_reads_it(monkeypatch: pytest.MonkeyPatch) -> None:
    seen: list = []
    out = io.BytesIO()
    monkeypatch.setattr(WRAPPER, "note_refusal", lambda text: seen.append((text, out.getvalue())))
    link = WRAPPER.Relay(None, WRAPPER.Traffic(0, Clock()), out)
    failed = {"id": 1, "result": {"isError": True, "content": [{"type": "text", "text": "held"}]}}
    link.server_line(json.dumps(failed).encode() + b"\n")

    assert seen == [("held", b"")]
    assert WRAPPER.error_text({"id": 2, "result": {"content": [{"type": "text", "text": "held"}]}}) == ""


def test_a_refusal_reaches_the_harness_naming_the_holder(monkeypatch: pytest.MonkeyPatch, tmp_path: Path) -> None:
    profile = tmp_path / "role"
    profile.mkdir()
    (profile / "SingletonLock").symlink_to(f"host-{os.getpid()}")
    monkeypatch.setenv("HOME", str(tmp_path))
    monkeypatch.setitem(WRAPPER.held_by.__globals__, "seat_above", lambda pid: "role-first")
    out = io.BytesIO()
    link = WRAPPER.Relay(None, WRAPPER.Traffic(0, Clock()), out)
    refused = f"Error: Browser is already in use for {profile}, use --isolated"
    parts = [{"type": "text", "text": "### Error"}, {"type": "text", "text": refused}]
    link.server_line(json.dumps({"id": 1, "result": {"isError": True, "content": parts}}).encode() + b"\n")

    [first, second] = json.loads(out.getvalue())["result"]["content"]
    assert first["text"] == "### Error"
    assert second["text"].startswith(f"{refused}\nThe Playwright profile is held by role-first.")


def test_any_other_failure_passes_through_untouched() -> None:
    out = io.BytesIO()
    link = WRAPPER.Relay(None, WRAPPER.Traffic(0, Clock()), out)
    line = b'{"id":1,"result":{"isError":true,"content":[{"type":"text","text":"no such element"}]}}\n'
    link.server_line(line)

    assert out.getvalue() == line
