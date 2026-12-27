#!/usr/bin/env python3
"""Wait for the Actions runs on one or more commits. Stdlib plus an authed `gh`.

    wait-ci.py OWNER/REPO@FULL_SHA [...] [--interval 60] [--timeout 3600]

Exit 0 all green, 1 any red, 2 still pending at the timeout, 3 could not read.
Seats share one API quota: one call per unfinished commit, never under 60s apart.
"""

from __future__ import annotations

import argparse
import json
import re
import subprocess
import sys
import time

MIN_INTERVAL = 60
MAX_BACKOFF = 900
MAX_ERRORS = 5
PASSING = {"success", "skipped", "neutral"}
TARGET = re.compile(r"^([\w.-]+/[\w.-]+)@([0-9a-f]{40})$")
LIMITED = re.compile(r"rate limit|HTTP 429", re.I)


class RateLimited(Exception):
    pass


class Unreadable(Exception):
    pass


def gh(*args: str) -> str:
    done = subprocess.run(["gh", *args], capture_output=True, text=True, check=False)
    if done.returncode:
        raise (RateLimited if LIMITED.search(done.stderr) else Unreadable)(done.stderr.strip())
    return done.stdout


def fetch(repo: str, sha: str) -> list[dict[str, str]]:
    fields = "workflowName,status,conclusion"
    out = gh("run", "list", "--repo", repo, "--commit", sha, "--limit", "100", "--json", fields)
    return json.loads(out)


def exhausted_for() -> float:
    """Seconds until the quota resets, or 0 when it is not spent. This call is free."""
    try:
        core = json.loads(gh("api", "rate_limit"))["resources"]["core"]
    except (RateLimited, Unreadable):
        return 0
    return 0 if core["remaining"] else max(core["reset"] - time.time(), 0)


def verdict(runs: list[dict[str, str]]) -> str:
    # An empty list is not green, because runs take a moment to register.
    if not runs or any(run["status"] != "completed" for run in runs):
        return "pending"
    failed = [run["workflowName"] for run in runs if run["conclusion"] not in PASSING]
    return f"red: {', '.join(failed)}" if failed else "green"


def wait(targets, interval, timeout, fetch=fetch, reset=exhausted_for,
         sleep=time.sleep, clock=time.monotonic) -> int:
    interval = max(interval, MIN_INTERVAL)
    pending, results, errors, backoff = list(targets), [], 0, interval
    deadline = clock() + timeout
    while pending:
        for target in list(pending):
            name = f"{target[0]}@{target[1][:8]}"
            try:
                result = verdict(fetch(*target))
            except RateLimited:
                pause = max(reset(), backoff)
                print(f"rate limited, waiting {pause:.0f}s", flush=True)
                sleep(pause)
                backoff = min(backoff * 2, MAX_BACKOFF)
                break
            except Unreadable as exc:
                errors += 1
                print(f"{name} unreadable: {exc}", file=sys.stderr, flush=True)
                if errors >= MAX_ERRORS:
                    return 3
                continue
            errors, backoff = 0, interval
            if result != "pending":
                print(f"{name} {result}", flush=True)
                results.append(result)
                pending.remove(target)
        else:
            if pending:
                sleep(interval)
        if pending and clock() >= deadline:
            for repo, sha in pending:
                print(f"{repo}@{sha[:8]} still pending", flush=True)
            break
    if any(result != "green" for result in results):
        return 1
    return 2 if pending else 0


def parse_target(text: str) -> tuple[str, str]:
    match = TARGET.match(text)
    if not match:
        raise argparse.ArgumentTypeError(f"want OWNER/REPO@<40 character sha>, got {text!r}")
    return match[1], match[2]


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("targets", nargs="+", type=parse_target)
    parser.add_argument("--interval", type=int, default=MIN_INTERVAL)
    parser.add_argument("--timeout", type=int, default=3600)
    args = parser.parse_args(argv)
    return wait(args.targets, args.interval, args.timeout)


if __name__ == "__main__":
    raise SystemExit(main())
