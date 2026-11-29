#!/usr/bin/env -S uv run
# /// script
# requires-python = ">=3.12"
# dependencies = []
# ///
"""Wait for a tailnet device to reach this host's aterm daemon, then record its connections.

Read only: `tailscale status --json` names the device's address, `lsof` lists the daemon's
established sockets from it. When one first shows, every second for `--minutes` logs each
connection's open and close with its lifetime, beside the daemon log's reconnect lines
from the same window. No address is written, only the device name (COI-3981).
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import time
from datetime import UTC, datetime
from pathlib import Path

DAEMON_LINES = re.compile(r"remote device|stopped$|serving /|refused|tailnet listener")


def now() -> str:
    return datetime.now(UTC).strftime("%Y-%m-%dT%H:%M:%SZ")


def peer_addresses(status: dict, peer: str) -> set[str]:
    """The device's tailnet addresses, by its host name or the first label of its DNS name."""
    found = set()
    for node in (status.get("Peer") or {}).values():
        names = {node.get("HostName", "").lower(), node.get("DNSName", "").split(".")[0].lower()}
        if peer.lower() in names:
            found.update(node.get("TailscaleIPs") or [])
    return found


def remote_ports(lsof_output: str, port: int, addresses: set[str]) -> set[str]:
    """Source ports of established sockets from those addresses to the daemon's port."""
    ports = set()
    for line in lsof_output.splitlines():
        match = re.search(r"(\S+):(\d+)->(\S+):(\d+) \(ESTABLISHED\)", line)
        if match and int(match.group(2)) == port and match.group(3) in addresses:
            ports.add(match.group(4))
    return ports


def changes(before: dict[str, float], ports: set[str], at: float) -> tuple[dict[str, float], list[str]]:
    """Open and close events between two samples, each close with how long it lived."""
    events = [f"open :{p}" for p in sorted(ports - before.keys())]
    events += [f"close :{p} after {at - before[p]:.0f}s" for p in sorted(before.keys() - ports)]
    after = {p: before.get(p, at) for p in ports}
    return after, events


def sample(port: int, addresses: set[str]) -> set[str]:
    out = subprocess.run(["lsof", "-nP", f"-iTCP:{port}", "-sTCP:ESTABLISHED"], capture_output=True, text=True).stdout
    return remote_ports(out, port, addresses)


def tailscale_status() -> dict:
    return json.loads(subprocess.run(["tailscale", "status", "--json"], capture_output=True, text=True, check=True).stdout)


def capture(args, out, addresses: set[str]) -> None:
    log = Path(args.daemon_log)
    offset = log.stat().st_size if log.exists() else 0
    out.write(f"{now()} capture starts, {args.peer} connected, every 1s for {args.minutes} min\n")
    held: dict[str, float] = {}
    end = time.monotonic() + args.minutes * 60
    while time.monotonic() < end:
        held, events = changes(held, sample(args.port, addresses), time.monotonic())
        for event in events:
            out.write(f"{now()} {args.peer} {event}\n")
        out.flush()
        time.sleep(1)
    if log.exists():
        with log.open() as daemon:
            daemon.seek(offset)
            for line in daemon:
                if DAEMON_LINES.search(line.strip()):
                    out.write(f"daemon log: {line.strip()}\n")
    out.write(f"{now()} capture ends, {len(held)} connection(s) still open\n")
    out.flush()


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=(__doc__ or "").split("\n\n")[0])
    parser.add_argument("--peer", required=True, help="the device's tailnet name, e.g. its phone")
    parser.add_argument("--port", type=int, default=7419)
    parser.add_argument("--minutes", type=float, default=10)
    parser.add_argument("--captures", type=int, default=3)
    parser.add_argument("--wait-hours", type=float, default=24)
    parser.add_argument("--out", default=os.path.expanduser("~/Library/Logs/aterm-conn-watch.log"))
    parser.add_argument("--daemon-log", default=os.path.expanduser("~/Library/Logs/aterm-daemon.log"))
    args = parser.parse_args(argv)
    deadline = time.monotonic() + args.wait_hours * 3600
    taken = 0
    with open(args.out, "a") as out:
        out.write(f"{now()} watching for {args.peer} on port {args.port}, up to {args.captures} capture(s) in {args.wait_hours}h\n")
        out.flush()
        while taken < args.captures and time.monotonic() < deadline:
            try:
                addresses = peer_addresses(tailscale_status(), args.peer)
            except (OSError, subprocess.CalledProcessError, ValueError):
                addresses = set()
            if addresses and sample(args.port, addresses):
                capture(args, out, addresses)
                taken += 1
            time.sleep(5)
        out.write(f"{now()} watch ends after {taken} capture(s)\n")
    return 0


if __name__ == "__main__":
    sys.exit(main())
