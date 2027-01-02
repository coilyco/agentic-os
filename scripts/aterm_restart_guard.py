#!/usr/bin/env python3
"""Wait until no seat would lose anything to an aterm daemon restart (COI-3615). Stdlib only.

A restart keeps every seat alive and keeps the question a seat is waiting on, so a seat
parked at a prompt for hours is printed with its age and who is queued behind it, never
waited on. What a restart can cost is a draft Kai is typing and queued messages on a
daemon that keeps them only in memory (COI-4266). A daemon that reports `mail_durable`
carries them over, so they print and do not block. The guard exits 0 after several clear
reads in a row. It cannot see a seat mid-merge. Usage: docs/aterm-daemon.md.
"""

from __future__ import annotations

import argparse
import json
import os
import shutil
import subprocess
import sys
import time
from collections.abc import Callable
from typing import Any

PROMPT = "prompt"
UNSEEN = "merges in progress are not visible to this guard"


def _from(seat: dict[str, Any]) -> str:
    """Who sent what is queued, so whoever must send again can be told."""
    return f" from {', '.join(seat['pending_from'])}" if seat.get("pending_from") else ""


def blockers(roster: dict[str, Any]) -> list[str]:
    """One line per seat a restart would hurt: its name, state, how long, and what is waiting."""
    durable = bool(roster.get("mail_durable"))
    lines = []
    for seat in roster.get("sessions", []):
        drafting = bool(seat.get("operator_drafting", seat.get("kai_drafting")))
        queued = int(seat.get("pending") or 0)
        lost = queued > 0 and not durable
        if not drafting and not lost:
            continue
        age = int(seat.get("state_seconds") or 0)
        note = " operator_drafting" if drafting else ""
        note += f" would lose {queued} queued message(s)" if lost else ""
        lines.append(f"{seat.get('name', '?')} state={seat.get('state', '?')} for {age}s pending={queued}{_from(seat)}{note}")
    return lines


def waiting(roster: dict[str, Any]) -> list[str]:
    """Each seat at a prompt, with its age and who is queued behind it. A restart keeps the ask."""
    return [
        f"{seat.get('name', '?')} for {int(seat.get('state_seconds') or 0)}s pending={int(seat.get('pending') or 0)}{_from(seat)}"
        for seat in roster.get("sessions", [])
        if seat.get("state") == PROMPT
    ]


def carried(roster: dict[str, Any]) -> list[str]:
    """Each seat whose queued messages a durable daemon takes over the restart."""
    if not roster.get("mail_durable"):
        return []
    return [f"{seat.get('name', '?')} pending={seat['pending']}{_from(seat)}" for seat in roster.get("sessions", []) if seat.get("pending")]


# A seat's PATH can leave out where a package manager put the binary, so the lookup tries
# these after PATH and, failing, names every place it looked (COI-3929).
FALLBACK_DIRS = ("/opt/homebrew/bin", "/usr/local/bin", "~/.local/bin", "/home/linuxbrew/.linuxbrew/bin")
BINARY_NAMES = ("treectl", "treehouse", "aterm")


def resolve_binary(named: str | None = None) -> str:
    wanted = (named,) if named else BINARY_NAMES
    dirs = [os.path.expanduser(d) for d in FALLBACK_DIRS]
    for name in wanted:
        if os.sep in name:
            if os.access(name, os.X_OK):
                return name
            continue
        found = shutil.which(name) or shutil.which(name, path=os.pathsep.join(dirs))
        if found:
            return found
    searched = ", ".join(wanted) + " on PATH and in " + ", ".join(dirs)
    raise RuntimeError(f"no aterm binary found, looked for {searched}. Pass --aterm with its path")


def read_roster(aterm: str | None = None) -> dict[str, Any]:
    aterm = resolve_binary(aterm)
    out = subprocess.run([aterm, "agents", "--json"], capture_output=True, text=True, check=False)
    if out.returncode != 0:
        raise RuntimeError(f"{aterm} agents failed with exit {out.returncode}: {out.stderr.strip()[:200]}")
    return json.loads(out.stdout)


def wait_until_clear(
    read: Callable[[], dict[str, Any]],
    reads: int,
    interval: float,
    timeout: float,
    say: Callable[[str], None] = print,
    sleep: Callable[[float], None] = time.sleep,
    now: Callable[[], float] = time.monotonic,
) -> int:
    """0 once `reads` clear reads run in a row, 1 when the timeout passes with a blocker."""
    deadline = now() + timeout
    clear = 0
    last: list[str] = []
    while True:
        roster = read()
        found = blockers(roster)
        if found:
            clear = 0
            last = found
            say("blocking: " + "; ".join(found))
        else:
            clear += 1
            if clear >= reads:
                if parked := waiting(roster):
                    say("at a prompt, kept over the restart: " + "; ".join(parked))
                if kept := carried(roster):
                    say("queued, kept over the restart: " + "; ".join(kept))
                say(f"clear: {reads} reads in a row with no draft and no message a restart would lose. {UNSEEN}")
                return 0
        if now() >= deadline:
            say("timeout, still blocking: " + ("; ".join(last) or "none seen"))
            return 1
        sleep(interval)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=(__doc__ or "").splitlines()[0])
    parser.add_argument("--reads", type=int, default=3, help="clear reads in a row (default 3)")
    parser.add_argument("--interval", type=float, default=10.0, help="seconds between reads (default 10)")
    parser.add_argument("--timeout", type=float, default=900.0, help="seconds before giving up (default 900)")
    parser.add_argument("--aterm", default=None, help="the aterm binary, found on PATH when absent")
    args = parser.parse_args(argv)
    try:
        return wait_until_clear(lambda: read_roster(args.aterm), args.reads, args.interval, args.timeout)
    except (RuntimeError, ValueError) as err:
        print(f"error: {err}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
