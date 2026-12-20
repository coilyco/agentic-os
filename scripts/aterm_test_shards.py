#!/usr/bin/env python3
"""Run the aterm Go tests as several processes at once (COI-4834). Stdlib only.

The tests mostly wait, so one serial process ran close to Go's 10 minute limit.
They share env and package variables, which rules out t.Parallel. So the binary
is built once and run as shards, each a process with its own state and timeout.

With arguments this is plain `go test`, so `just aterm-test -run X -v` is unchanged.
ATERM_TEST_SHARDS sets the shard count. ATERM_TEST_RACE=1 adds the race detector.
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
# What `go test` passes its binary. paniconexit0 fails a test that calls os.Exit(0),
# which would otherwise end its shard early and green.
BINARY_FLAGS = ["-test.paniconexit0", "-test.timeout=10m"]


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


def run_shards(binary: str, shards: list[list[str]], logs: Path) -> int:
    started = time.monotonic()
    running = {}
    for number, names in enumerate(shards, 1):
        log = (logs / f"shard-{number}.log").open("w+b")
        argv = [binary, *BINARY_FLAGS, f"-test.run={pattern(names)}"]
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
    count = int(os.environ.get("ATERM_TEST_SHARDS") or SHARDS)
    if count < 1:
        print("aterm tests: ATERM_TEST_SHARDS must be 1 or more", file=sys.stderr)
        return 2
    with tempfile.TemporaryDirectory(prefix="aterm-shards-") as tmp:
        binary = str(Path(tmp) / "aterm.test")
        code = subprocess.call(["go", "test", "-C", str(ATERM), *race_flags(), "-c", "-o", binary, "."])
        if code:
            return code
        names = runnable(subprocess.check_output([binary, "-test.list=."], cwd=ATERM, text=True))
        if not names:
            print("aterm tests: the test binary lists no tests", file=sys.stderr)
            return 1
        code = run_shards(binary, split(names, count), Path(tmp))
    # Shards cover the root package only, so any package added beside it runs here.
    listed = subprocess.check_output(["go", "list", "-C", str(ATERM), "./..."], text=True).split()
    root = subprocess.check_output(["go", "list", "-C", str(ATERM), "."], text=True).strip()
    others = [package for package in listed if package != root]
    if others:
        code = subprocess.call(["go", "test", "-C", str(ATERM), *race_flags(), *others]) or code
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
