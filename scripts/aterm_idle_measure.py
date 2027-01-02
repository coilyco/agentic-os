#!/usr/bin/env python3
"""Measure what idle treehouse seats cost a Linux host, from /proc alone (COI-5888).

Samples every `treehouse hold` process (the holder), each holder's claude child, and the
`treectl daemon` over one window, then prints each group's share of one core (median,
mean, max), the groups' context switches a second, and the 1-minute load at both ends.
The load is reported because every figure inflates with it. Only processes alive at both
ends of the window count. Read-only, standard library only, no build and no spawned child.
Usage: aterm_idle_measure.py [--window SECONDS] [--json]
"""
from __future__ import annotations

import argparse
import json
import os
import statistics
import sys
import time
from pathlib import Path

PROC = Path("/proc")
DEFAULT_WINDOW = 10.3
TREE_NAMES = ("treectl", "treehouse", "aterm")


def classify(comm: str, argv: list[str]) -> str | None:
    """Which group a process belongs to: holder, claude, daemon, or none."""
    args = argv[1:]
    if comm in TREE_NAMES and "hold" in args:
        return "holder"
    if comm in TREE_NAMES and "daemon" in args:
        return "daemon"
    if comm == "claude":
        return "claude"
    return None


def cpu_ticks(stat: str) -> int:
    """utime plus stime from one /proc/<pid>/stat line. comm may hold spaces and parens."""
    rest = stat[stat.rindex(")") + 2 :].split()
    return int(rest[11]) + int(rest[12])


def parent_pid(stat: str) -> int:
    return int(stat[stat.rindex(")") + 2 :].split()[1])


def switches(pid: int) -> int:
    """Voluntary plus involuntary context switches over every thread of one process."""
    total = 0
    for status in (PROC / str(pid) / "task").glob("*/status"):
        try:
            text = status.read_text()
        except OSError:
            continue
        for line in text.splitlines():
            if line.startswith(("voluntary_ctxt_switches:", "nonvoluntary_ctxt_switches:")):
                total += int(line.split()[1])
    return total


def snapshot() -> dict[int, dict]:
    found: dict[int, dict] = {}
    for entry in PROC.iterdir():
        if not entry.name.isdigit():
            continue
        pid = int(entry.name)
        try:
            stat = (entry / "stat").read_text()
            comm = stat[stat.index("(") + 1 : stat.rindex(")")]
            argv = (entry / "cmdline").read_bytes().decode(errors="replace").split("\0")
            group = classify(comm, argv)
            if group is None:
                continue
            found[pid] = {"group": group, "ppid": parent_pid(stat), "ticks": cpu_ticks(stat), "switches": switches(pid)}
        except (OSError, ValueError, IndexError):
            continue
    return found


def load1() -> float:
    return float((PROC / "loadavg").read_text().split()[0])


def summarize(values: list[float]) -> dict[str, float]:
    if not values:
        return {"n": 0, "median": 0.0, "mean": 0.0, "max": 0.0}
    return {
        "n": len(values),
        "median": statistics.median(values),
        "mean": statistics.fmean(values),
        "max": max(values),
    }


def measure(before: dict[int, dict], after: dict[int, dict], seconds: float, hz: int) -> dict[str, dict]:
    """Per-group CPU (percent of one core) and context switches a second, over the survivors."""
    cpu: dict[str, list[float]] = {}
    ctx: dict[str, list[float]] = {}
    for pid, then in before.items():
        now = after.get(pid)
        if now is None or now["group"] != then["group"]:
            continue
        cpu.setdefault(then["group"], []).append((now["ticks"] - then["ticks"]) / hz / seconds * 100)
        ctx.setdefault(then["group"], []).append((now["switches"] - then["switches"]) / seconds)
    return {
        group: {"cpu_percent": summarize(cpu[group]), "switches_per_second": summarize(ctx[group])}
        for group in cpu
    }


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--window", type=float, default=DEFAULT_WINDOW, help="seconds between the two samples")
    parser.add_argument("--json", action="store_true", help="print one JSON object")
    args = parser.parse_args()
    hz = os.sysconf("SC_CLK_TCK")
    load_start, start, first = load1(), time.monotonic(), snapshot()
    time.sleep(args.window)
    second, seconds = snapshot(), time.monotonic() - start
    report = {
        "window_seconds": round(seconds, 2),
        "load1_start": load_start,
        "load1_end": load1(),
        "groups": measure(first, second, seconds, hz),
    }
    if args.json:
        json.dump(report, sys.stdout, indent=2)
        print()
        return 0
    print(f"window {report['window_seconds']} s, 1-minute load {load_start} to {report['load1_end']}")
    for group in ("holder", "claude", "daemon"):
        row = report["groups"].get(group)
        if row is None:
            print(f"{group}: none alive at both ends")
            continue
        cpu, ctx = row["cpu_percent"], row["switches_per_second"]
        print(
            f"{group}: n={cpu['n']} cpu% of a core median {cpu['median']:.2f} mean {cpu['mean']:.2f} "
            f"max {cpu['max']:.2f}, ctx switches/s median {ctx['median']:.0f} mean {ctx['mean']:.0f} max {ctx['max']:.0f}"
        )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
