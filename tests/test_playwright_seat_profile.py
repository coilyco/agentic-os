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

# Answers every request with its id, name and the arguments it was started with.
SERVER = """
import json, sys
for line in sys.stdin:
    message = json.loads(line)
    if "id" not in message:
        continue
    name = (message.get("params") or {}).get("name")
    reply = {"jsonrpc": "2.0", "id": message["id"], "result": name, "argv": sys.argv[1:]}
    print(json.dumps(reply), flush=True)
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


def ask(seat: subprocess.Popen, message: dict) -> dict:
    seat.stdin.write(json.dumps(message) + "\n")
    seat.stdin.flush()
    return json.loads(seat.stdout.readline())


def test_a_seat_claims_a_profile_on_its_first_call_and_the_second_gets_its_own(tmp_path: Path) -> None:
    first, second = start(tmp_path, "--slots"), start(tmp_path, "--slots")
    hello = {"jsonrpc": "2.0", "id": 0, "method": "initialize"}

    assert ask(first, hello)["argv"] == ask(second, hello)["argv"] == [
        "--config", str(tmp_path / "role.json")]
    assert "--user-data-dir" not in ask(first, call(1, "browser_navigate"))["argv"]
    moved = ask(second, call(1, "browser_navigate"))

    assert moved["argv"][-2:] == ["--user-data-dir", f"{tmp_path / 'profile'}-slot2"]
    first.communicate(timeout=30)
    out, _ = second.communicate(timeout=30)
    assert out == "" and (first.returncode, second.returncode) == (0, 0)


def test_a_seat_that_never_browses_holds_no_profile(tmp_path: Path) -> None:
    idle, browsing = start(tmp_path, "--slots"), start(tmp_path, "--slots")
    ask(idle, {"jsonrpc": "2.0", "id": 0, "method": "initialize"})

    assert "--user-data-dir" not in ask(browsing, call(1, "browser_navigate"))["argv"]
    idle.communicate(timeout=30)
    browsing.communicate(timeout=30)


def test_a_second_seat_takes_the_profile_the_first_freed(tmp_path: Path) -> None:
    profile = str(tmp_path / "role")
    first, second = WRAPPER.Slot(profile), WRAPPER.Slot(profile)

    assert first.acquire() == profile
    assert second.acquire() == f"{profile}-slot2"
    second.release()
    first.release()
    assert second.acquire() == profile, "the logged-in profile is free again, no restart needed"
    assert first.acquire() == f"{profile}-slot2"
    first.release()
    second.release()


class Child:
    """A server that records what it is sent."""

    def __init__(self, directory: str) -> None:
        self.directory, self.stdin, self.stopped = directory, io.BytesIO(), False

    def terminate(self) -> None:
        self.stopped = True

    def wait(self) -> int:
        return 0

    def sent(self) -> list[dict]:
        return [json.loads(line) for line in self.stdin.getvalue().splitlines()]


def seat(tmp_path: Path, clock: Clock, profile: str) -> tuple:
    started: list[Child] = []

    def spawn(directory: str) -> Child:
        started.append(Child(directory))
        return started[-1]

    first = spawn(profile)
    slot = WRAPPER.Slot(profile)
    link = WRAPPER.Relay(first, WRAPPER.Traffic(600, clock), io.BytesIO(), slot, spawn, profile)
    return link, slot, started


def test_the_server_moves_only_when_the_claimed_profile_is_not_the_one_it_runs(tmp_path: Path) -> None:
    profile = str(tmp_path / "role")
    holder = WRAPPER.Slot(profile)
    holder.acquire()
    link, slot, started = seat(tmp_path, Clock(), profile)
    link.client_line(b'{"jsonrpc":"2.0","id":0,"method":"initialize"}\n')
    link.client_line(b'{"jsonrpc":"2.0","method":"notifications/initialized"}\n')
    link.client_line(json.dumps(call(1, "browser_navigate")).encode() + b"\n")

    assert [child.directory for child in started] == [profile, f"{profile}-slot2"]
    assert started[0].stopped and not started[1].stopped
    assert [m.get("method") for m in started[1].sent()] == [
        "initialize", "notifications/initialized", "tools/call"]

    link.client_line(json.dumps(call(2, "browser_snapshot")).encode() + b"\n")
    assert len(started) == 2, "a held profile is not claimed again on every call"


def test_a_replayed_handshake_answer_never_reaches_the_harness(tmp_path: Path) -> None:
    profile = str(tmp_path / "role")
    holder = WRAPPER.Slot(profile)
    holder.acquire()
    link, _, _ = seat(tmp_path, Clock(), profile)
    link.client_line(b'{"jsonrpc":"2.0","id":0,"method":"initialize"}\n')
    link.server_line(b'{"jsonrpc":"2.0","id":0,"result":"first"}\n')
    link.client_line(json.dumps(call(1, "browser_navigate")).encode() + b"\n")
    link.server_line(b'{"jsonrpc":"2.0","id":0,"result":"replayed"}\n')
    link.server_line(b'{"jsonrpc":"2.0","id":1,"result":"ok"}\n')

    assert link.out.getvalue().splitlines() == [
        b'{"jsonrpc":"2.0","id":0,"result":"first"}', b'{"jsonrpc":"2.0","id":1,"result":"ok"}']


def test_the_profile_is_freed_only_after_the_browser_is_closed_and_quiet(tmp_path: Path) -> None:
    clock, profile = Clock(), str(tmp_path / "role")
    link, slot, _ = seat(tmp_path, clock, profile)
    link.client_line(json.dumps(call(1, "browser_navigate")).encode() + b"\n")
    link.server_line(b'{"id": 1, "result": {}}\n')

    clock.now += 599
    assert not link.close_if_idle() and slot.claimed, "not idle yet"
    clock.now += 2
    assert link.close_if_idle() and slot.claimed, "close sent, answer pending"
    assert not link.close_if_idle() and slot.claimed
    link.server_line(json.dumps({"id": WRAPPER.CLOSE_ID, "result": {}}).encode() + b"\n")
    assert not link.close_if_idle() and not slot.claimed
    assert WRAPPER.Slot(profile).acquire() == profile


def test_a_close_the_seat_asked_for_also_frees_the_profile(tmp_path: Path) -> None:
    clock, profile = Clock(), str(tmp_path / "role")
    link, slot, _ = seat(tmp_path, clock, profile)
    link.client_line(json.dumps(call(1, "browser_navigate")).encode() + b"\n")
    link.server_line(b'{"id": 1, "result": {}}\n')
    link.client_line(json.dumps(call(2, "browser_close")).encode() + b"\n")
    link.server_line(b'{"id": 2, "result": {}}\n')

    clock.now += 601
    link.close_if_idle()
    assert not slot.claimed


def test_an_idle_browser_is_closed_and_the_harness_sees_only_its_own_answers(tmp_path: Path) -> None:
    quiet = start(tmp_path, "--idle-minutes", "0.005")
    assert ask(quiet, call(1, "browser_navigate"))["id"] == 1

    time.sleep(1.5)
    out, _ = quiet.communicate(json.dumps(call(2, "browser_snapshot")) + "\n", timeout=30)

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
