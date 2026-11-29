"""The connection watch: which device's sockets it counts, and the events between samples."""

from __future__ import annotations

import importlib.util
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent.parent / "scripts" / "aterm_conn_watch.py"


def load():
    spec = importlib.util.spec_from_file_location("conn_watch", SCRIPT)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


watch = load()

STATUS = {"Peer": {
    "a": {"HostName": "phone", "DNSName": "phone.example.ts.net.", "TailscaleIPs": ["100.64.0.2", "fd7a::2"]},
    "b": {"HostName": "laptop", "DNSName": "laptop.example.ts.net.", "TailscaleIPs": ["100.64.0.3"]},
}}

LSOF = """COMMAND PID USER FD TYPE DEVICE SIZE/OFF NODE NAME
aterm 1 u 9u IPv4 0x1 0t0 TCP 100.64.0.1:7419->100.64.0.2:51001 (ESTABLISHED)
aterm 1 u 10u IPv4 0x2 0t0 TCP 100.64.0.1:7419->100.64.0.3:51002 (ESTABLISHED)
aterm 1 u 11u IPv4 0x3 0t0 TCP 127.0.0.1:7419->127.0.0.1:51003 (ESTABLISHED)
aterm 1 u 12u IPv4 0x4 0t0 TCP 100.64.0.1:8080->100.64.0.2:51004 (ESTABLISHED)
"""


def test_the_device_is_found_by_host_name_or_dns_label():
    assert watch.peer_addresses(STATUS, "PHONE") == {"100.64.0.2", "fd7a::2"}
    assert watch.peer_addresses(STATUS, "tablet") == set()


def test_only_that_devices_sockets_on_the_daemon_port_count():
    assert watch.remote_ports(LSOF, 7419, {"100.64.0.2"}) == {"51001"}


def test_a_close_carries_how_long_the_connection_lived():
    held, events = watch.changes({}, {"51001"}, 10.0)
    assert events == ["open :51001"]
    held, events = watch.changes(held, {"51001", "51005"}, 40.0)
    assert events == ["open :51005"]
    held, events = watch.changes(held, {"51005"}, 70.0)
    assert events == ["close :51001 after 60s"]
    assert held == {"51005": 40.0}
