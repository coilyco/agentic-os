#!/usr/bin/env python3
"""Run the aterm Go tests as several processes at once (COI-4834). Stdlib only.

The tests mostly wait, so one serial process ran close to Go's 10 minute limit.
They share env and package variables, which rules out t.Parallel. So the binary
is built once and run as shards, each a process with its own state and timeout.

With arguments this is plain `go test`, so `just aterm-test -run X -v` is unchanged.
ATERM_TEST_SHARDS, _SHARD (one, from 1), _COUNT (repeats) and _RACE=1 tune a run.
"""

from __future__ import annotations

import os
import subprocess
import sys
import tempfile
import time
from pathlib import Path

ATERM = Path(__file__).resolve().parent.parent / "aterm"
SHARDS = 4
def binary_flags(count: int) -> list[str]:
    """What `go test` passes its binary. Each repeat gets its own 10 minutes."""
    # Without paniconexit0 a test calling os.Exit(0) ends its shard early and green.
    return ["-test.paniconexit0", f"-test.timeout={10 * count}m", f"-test.count={count}"]


def number(name: str, default: int) -> int:
    """A whole number of 1 or more from the environment, or default when unset."""
    value = int(os.environ.get(name) or default)
    if value < 1:
        raise SystemExit(f"aterm tests: {name} must be 1 or more")
    return value


def chosen(shards: list[list[str]]) -> list[list[str]]:
    """Every shard, or the one ATERM_TEST_SHARD names, as a CI matrix job runs it."""
    if not os.environ.get("ATERM_TEST_SHARD"):
        return shards
    only = number("ATERM_TEST_SHARD", 1)
    if only > len(shards):
        raise SystemExit(f"aterm tests: there is no shard {only} of {len(shards)}")
    return [shards[only - 1]]


def race_flags() -> list[str]:
    return ["-race"] if os.environ.get("ATERM_TEST_RACE") else []


def split(names: list[str], count: int) -> list[list[str]]:
    """Deal names into at most count shards. Neighbours in one file tend to cost alike."""
    return [names[i::count] for i in range(count) if names[i::count]]


def pattern(names: list[str]) -> str:
    return "^(" + "|".join(names) + ")$"


def runnable(listing: str) -> list[str]:
    """The names -test.run selects from a -test.list listing, which also prints benchmarks."""
    return [line for line in listing.split() if line.startswith(("Test", "Fuzz", "Example"))]


def run_shards(binary: str, shards: list[list[str]], logs: Path, count: int = 1) -> int:
    started = time.monotonic()
    running = {}
    for number, names in enumerate(shards, 1):
        log = (logs / f"shard-{number}.log").open("w+b")
        argv = [binary, *binary_flags(count), f"-test.run={pattern(names)}"]
        running[number] = (
            subprocess.Popen(argv, cwd=ATERM, stdin=subprocess.DEVNULL, stdout=log, stderr=subprocess.STDOUT),
            log,
        )
    failed = 0
    while running:
        time.sleep(0.2)
        for number, (process, log) in list(running.items()):
            code = process.poll()
            if code is None:
                continue
            del running[number]
            label = f"shard {number}/{len(shards)}, {len(shards[number - 1])} tests, {time.monotonic() - started:.0f}s"
            if code:
                failed += 1
                log.seek(0)
                sys.stdout.write(log.read().decode(errors="replace"))
                print(f"FAIL {label}, exit {code}", flush=True)
            else:
                print(f"ok   {label}", flush=True)
            log.close()
    return 1 if failed else 0


def main(argv: list[str]) -> int:
    if argv:
        return subprocess.call(["go", "test", "-C", str(ATERM), "./...", *argv])
    total = number("ATERM_TEST_SHARDS", SHARDS)
    repeats = number("ATERM_TEST_COUNT", 1)
    with tempfile.TemporaryDirectory(prefix="aterm-shards-") as tmp:
        binary = str(Path(tmp) / "aterm.test")
        code = subprocess.call(["go", "test", "-C", str(ATERM), *race_flags(), "-c", "-o", binary, "."])
        if code:
            return code
        names = runnable(subprocess.check_output([binary, "-test.list=."], cwd=ATERM, text=True))
        if not names:
            print("aterm tests: the test binary lists no tests", file=sys.stderr)
            return 1
        code = run_shards(binary, chosen(split(names, total)), Path(tmp), repeats)
    if number("ATERM_TEST_SHARD", 1) != 1:
        return code
    # Shards cover the root package only, so any package added beside it runs here.
    listed = subprocess.check_output(["go", "list", "-C", str(ATERM), "./..."], text=True).split()
    root = subprocess.check_output(["go", "list", "-C", str(ATERM), "."], text=True).strip()
    others = [package for package in listed if package != root]
    if others:
        argv = ["go", "test", "-C", str(ATERM), *race_flags(), f"-count={repeats}", *others]
        code = subprocess.call(argv) or code
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
