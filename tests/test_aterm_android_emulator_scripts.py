"""Tests for the emulator job's host-side helpers (COI-3485), with no emulator."""

from __future__ import annotations

import argparse
import hashlib
import importlib.util
import json
import socket
import tempfile
import threading
import types
from collections.abc import Iterator
from pathlib import Path

import pytest

CI = Path(__file__).resolve().parent.parent / "scripts" / "ci"


def _load(name: str):
    spec = importlib.util.spec_from_file_location(name, CI / f"{name}.py")
    assert spec and spec.loader
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def _rig(tmp_path: Path, written: bytes, typed_path: bool):
    """A socket dir holding one image the daemon 'wrote', and a seat log, as expect-image reads them."""
    folder = tmp_path / "images" / "seat-abc-1"
    folder.mkdir(parents=True)
    file = folder / "x.png"
    file.write_bytes(written)
    log = tmp_path / "seat.log"
    log.write_text(f"{file}\n" if typed_path else "")
    return tmp_path / "d.sock", file, log


def _args(sock: Path, png: Path, log: Path) -> argparse.Namespace:
    return argparse.Namespace(socket=str(sock), seat="seat", png=str(png), log=str(log), timeout=0.2)


def test_expect_image_passes_only_when_the_bytes_match_and_the_path_reached_the_seat(tmp_path: Path) -> None:
    seat = _load("aterm_android_seat")
    seed = tmp_path / "seed.png"
    seed.write_bytes(b"\x89PNG\r\n\x1a\nseed")
    sock, _file, log = _rig(tmp_path, seed.read_bytes(), typed_path=True)
    assert seat.expect_image(_args(sock, seed, log)) == 0


def test_expect_image_fails_for_different_bytes_and_for_a_path_never_typed(tmp_path: Path) -> None:
    seat = _load("aterm_android_seat")
    seed = tmp_path / "seed.png"
    seed.write_bytes(b"\x89PNG\r\n\x1a\nseed")
    sock, _file, log = _rig(tmp_path / "a", b"\x89PNG\r\n\x1a\nother", typed_path=True)
    assert seat.expect_image(_args(sock, seed, log)) == 1
    sock, _file, log = _rig(tmp_path / "b", seed.read_bytes(), typed_path=False)
    assert seat.expect_image(_args(sock, seed, log)) == 1


def test_landed_names_the_file_by_hash_inside_the_seats_own_folder(tmp_path: Path) -> None:
    seat = _load("aterm_android_seat")
    data = b"\x89PNG\r\n\x1a\nzz"
    _sock, file, _log = _rig(tmp_path, data, typed_path=False)
    assert seat.landed(tmp_path, "seat", hashlib.sha256(data).hexdigest()) == file
    assert seat.landed(tmp_path, "other-seat", hashlib.sha256(data).hexdigest()) is None


def test_the_seeded_png_has_the_signature_the_daemon_reads(tmp_path: Path) -> None:
    journey = _load("aterm_android_journey")
    png = tmp_path / "seed.png"
    journey.seed_png(png)
    assert png.read_bytes().startswith(b"\x89PNG\r\n\x1a\n")


@pytest.fixture
def sock_dir() -> Iterator[Path]:
    """A unix socket path caps near 108 bytes, and a seat's `tmp_path` is already past it."""
    with tempfile.TemporaryDirectory(prefix="ad", dir="/tmp") as path:
        yield Path(path)


def _daemon(sock_path: Path, features: list[str]) -> threading.Thread:
    """A stand-in daemon that answers one hello with a welcome listing these features."""
    server = socket.socket(socket.AF_UNIX)
    server.bind(str(sock_path))
    server.listen(1)

    def serve() -> None:
        conn, _ = server.accept()
        with conn, conn.makefile("rb") as reader:
            reader.readline()
            conn.sendall(json.dumps({"type": "welcome", "format": "aterm.daemon.v1", "features": features}).encode() + b"\n")
        server.close()

    thread = threading.Thread(target=serve, daemon=True)
    thread.start()
    return thread


def test_open_facts_say_what_the_daemon_offered_and_whether_an_open_was_asked(tmp_path: Path, sock_dir: Path) -> None:
    journey = _load("aterm_android_journey")
    sock = sock_dir / "d.sock"
    thread = _daemon(sock, ["image-upload", "open-url"])
    (tmp_path / "daemon.log").write_text("x asked to open an address, taken by 1 clients\n")
    me = types.SimpleNamespace(args=argparse.Namespace(socket=str(sock), out=str(tmp_path / "screens")))
    facts = journey.Journey.open_facts(me)
    thread.join(5)
    assert 'welcome features: ["image-upload", "open-url"]' in facts
    assert "daemon open log: x asked to open an address, taken by 1 clients" in facts


def test_open_facts_name_an_open_that_never_reached_the_daemon(tmp_path: Path, sock_dir: Path) -> None:
    journey = _load("aterm_android_journey")
    sock = sock_dir / "d.sock"
    thread = _daemon(sock, [])
    me = types.SimpleNamespace(args=argparse.Namespace(socket=str(sock), out=str(tmp_path)))
    facts = journey.Journey.open_facts(me)
    thread.join(5)
    assert "welcome features: []" in facts
    assert "no open_url was asked of the daemon" in facts


def test_the_stub_seat_is_told_which_socket_its_daemon_listens_on(tmp_path: Path) -> None:
    """The spawn frame carries ATERM_DAEMON_SOCKET, or the seat's `treectl open` misses this daemon (COI-3559)."""
    seat = _load("aterm_android_seat")
    sent: list[dict] = []

    def fake_talk(_sock: str):
        def send(frame: dict, reply: bool = True) -> dict:
            sent.append(frame)
            return {"type": "spawned", "session": frame["session"], "pid": 1}

        return send, {}

    seat.talk = fake_talk
    args = argparse.Namespace(socket=str(tmp_path / "d.sock"), seat="seat", log=str(tmp_path / "seat.log"))
    assert seat.start(args) == 0
    assert sent[0]["env"] == [f"ATERM_DAEMON_SOCKET={tmp_path / 'd.sock'}"]


def _journey(tmp_path: Path, **stubs):
    journey = _load("aterm_android_journey")
    me = journey.Journey(argparse.Namespace(out=str(tmp_path)))
    me.page = types.SimpleNamespace(tap=lambda *_a, **_k: tapped.append(1), text=lambda: "", js=lambda script: scripts.append(script))
    tapped: list[int] = []
    scripts: list[str] = []
    me.tapped = tapped
    me.scripts = scripts
    for name, value in stubs.items():
        setattr(me, name, value)
    return journey, me


def test_open_seat_in_the_seat_view_waits_for_the_box_and_never_taps_for_a_row(tmp_path: Path) -> None:
    waited: list[float] = []
    _, me = _journey(tmp_path, seat_view_showing=lambda: True, seat_row_present=lambda: False, wait_composer=waited.append)
    me.open_seat()
    assert waited == [20]
    assert me.tapped == []


def test_a_covered_message_box_fails_with_where_it_is_and_what_covers_it(tmp_path: Path) -> None:
    journey, me = _journey(tmp_path, composer_visible=lambda: False, composer_cover=lambda: "top element div.toast")
    with pytest.raises(journey.Fail, match="message box is not on top. top element div.toast"):
        me.wait_composer(0.2)


def test_open_seat_still_taps_the_row_when_one_is_there(tmp_path: Path) -> None:
    _, me = _journey(tmp_path, seat_view_showing=lambda: True, seat_row_present=lambda: True, composer_visible=lambda: True)
    me.open_seat()
    assert me.tapped == [1]


def test_open_seat_chooses_all_seats_before_it_taps_the_row(tmp_path: Path) -> None:
    journey, me = _journey(tmp_path, seat_view_showing=lambda: False, composer_visible=lambda: True)
    me.open_seat()
    assert me.scripts == [journey.SHOW_ALL]
    assert me.tapped == [1]


def _spawned(seat, tmp_path: Path, **opts) -> dict:
    sent: list[dict] = []

    def fake_talk(_sock: str):
        def send(frame: dict, reply: bool = True) -> dict:
            sent.append(frame)
            return {"type": "spawned", "session": frame["session"], "pid": 1}

        return send, {}

    seat.talk = fake_talk
    args = argparse.Namespace(socket=str(tmp_path / "d.sock"), seat="seat", log=str(tmp_path / "seat.log"), **opts)
    assert seat.start(args) == 0
    return sent[0]


def test_the_stub_seat_is_a_plain_seat_unless_its_step_file_has_it_reply(tmp_path: Path) -> None:
    """Only a transcript seat passes for claude, so no other step file's seat changes (COI-6511)."""
    seat = _load("aterm_android_seat")
    plain = _spawned(seat, tmp_path)
    assert "seat" not in plain
    kept = _spawned(seat, tmp_path, transcript=True)
    assert kept["seat"] == "claude" and "--session-id" in kept["argv"]
    assert seat.stub_transcript(str(tmp_path / "d.sock")).is_file()
    assert f"CLAUDE_CONFIG_DIR={seat.stub_transcript(str(tmp_path / 'd.sock')).parents[2]}" in kept["env"]


def _says(seat, tmp_path: Path, text: str) -> None:
    assert seat.say_seat(argparse.Namespace(socket=str(tmp_path / "d.sock"), seat="seat", text=text)) == 0


def test_each_reply_is_a_later_finished_turn_the_daemon_can_tell_apart(tmp_path: Path) -> None:
    """A reply's `last_reply_at` is its line's timestamp, so two calls in one instant must still differ."""
    seat = _load("aterm_android_seat")
    _spawned(seat, tmp_path, transcript=True)
    for text in ("first", "second", "third"):
        _says(seat, tmp_path, text)
    lines = [json.loads(each) for each in seat.stub_transcript(str(tmp_path / "d.sock")).read_text().splitlines()]
    assert [each["type"] for each in lines] == ["user", "assistant"] * 3
    assert len({each["uuid"] for each in lines}) == 6
    replies = [each for each in lines if each["type"] == "assistant"]
    assert [each["message"]["content"][0]["text"] for each in replies] == ["first", "second", "third"]
    assert all(each["message"]["stop_reason"] == "end_turn" for each in replies)
    stamps = [each["timestamp"] for each in replies]
    assert stamps == sorted(set(stamps))


def test_a_reply_asked_of_a_seat_with_no_transcript_says_so(tmp_path: Path) -> None:
    seat = _load("aterm_android_seat")
    with pytest.raises(SystemExit, match="--transcript"):
        _says(seat, tmp_path, "nobody listens")
