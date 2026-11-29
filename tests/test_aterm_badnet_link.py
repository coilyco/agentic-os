"""The bad-network link: its loss and retransmit model, and what it does to real sockets."""

from __future__ import annotations

import importlib.util
import random
import socket
import sys
import threading
import time
from pathlib import Path

import pytest

SCRIPT = Path(__file__).resolve().parent.parent / "aterm-client" / "scripts" / "badnet_link.py"


def load():
    spec = importlib.util.spec_from_file_location("badnet_link", SCRIPT)
    module = importlib.util.module_from_spec(spec)
    sys.modules["badnet_link"] = module
    spec.loader.exec_module(module)
    return module


link = load()


def test_a_clean_link_never_waits_for_a_retransmit():
    rng = random.Random(1)
    assert all(link.loss_delay(link.Condition(), 64000, rng) == 0 for _ in range(1000))


def test_loss_costs_at_least_one_retransmit_timer_and_backs_off():
    condition = link.Condition(latency_ms=40, loss=0.15)
    rng = random.Random(2)
    waits = [link.loss_delay(condition, 1400, rng) for _ in range(5000)]
    lost = [w for w in waits if w > 0]
    # One segment at 15%: about one write in seven waits.
    assert 0.12 < len(lost) / len(waits) < 0.18
    assert min(lost) == pytest.approx(link.MIN_TIMER_S)
    # A lost retransmit doubles the timer, so some waits are three timers long.
    assert any(w == pytest.approx(3 * link.MIN_TIMER_S) for w in lost)


def test_a_bigger_write_is_more_likely_to_lose_a_segment():
    condition = link.Condition(loss=0.05)
    small = sum(link.loss_delay(condition, 100, random.Random(i)) > 0 for i in range(3000))
    big = sum(link.loss_delay(condition, 100_000, random.Random(i)) > 0 for i in range(3000))
    assert big > 5 * small


def test_data_held_through_an_outage_waits_for_the_next_retransmit():
    # Sent at 0 into a 10 s outage: retries at 0.2, 0.6, 1.4, 3.0, 6.2, 12.6.
    assert link.next_retransmit(0.0, 10.0) == pytest.approx(12.6)
    assert link.next_retransmit(5.0, 5.0) == pytest.approx(5.0)


def echo_server() -> tuple[socket.socket, int]:
    server = socket.socket()
    server.bind(("127.0.0.1", 0))
    server.listen()

    def serve():
        while True:
            try:
                conn, _ = server.accept()
            except OSError:
                return
            threading.Thread(target=lambda c=conn: [c.sendall(d) for d in iter(lambda: c.recv(4096), b"")], daemon=True).start()

    threading.Thread(target=serve, daemon=True).start()
    return server, server.getsockname()[1]


@pytest.fixture
def relay():
    server, port = echo_server()
    one = link.Link(port)
    one.start()
    yield one
    one.stop()
    server.close()


def round_trip(port: int, payload: bytes, timeout: float = 5) -> float:
    with socket.create_connection(("127.0.0.1", port), timeout=timeout) as conn:
        start = time.monotonic()
        conn.sendall(payload)
        got = b""
        while len(got) < len(payload):
            got += conn.recv(4096)
        assert got == payload
        return time.monotonic() - start


def test_a_clean_relay_carries_bytes_and_counts_them(relay):
    assert round_trip(relay.port, b"hello") < 0.5
    counters = relay.snapshot()
    assert (counters.up, counters.down, counters.connections) == (5, 5, 1)


def test_latency_is_paid_each_way(relay):
    relay.set(link.Condition(latency_ms=200))
    assert 0.38 < round_trip(relay.port, b"x") < 0.8


def test_an_outage_holds_data_until_the_link_returns(relay):
    with socket.create_connection(("127.0.0.1", relay.port), timeout=10) as conn:
        conn.sendall(b"a")
        assert conn.recv(1) == b"a"
        relay.drop()
        conn.sendall(b"b")
        conn.settimeout(1)
        with pytest.raises(socket.timeout):
            conn.recv(1)
        relay.restore()
        conn.settimeout(10)
        assert conn.recv(1) == b"b"


def test_a_switch_leaves_old_connections_silent_and_new_ones_working(relay):
    with socket.create_connection(("127.0.0.1", relay.port), timeout=10) as old:
        old.sendall(b"a")
        assert old.recv(1) == b"a"
        relay.switch()
        time.sleep(link.SWITCH_GAP_S + 0.5)
        old.sendall(b"b")
        old.settimeout(1.5)
        # Silent, not closed: no bytes and no end of stream.
        with pytest.raises(socket.timeout):
            old.recv(1)
        assert round_trip(relay.port, b"new", timeout=10) < 5
