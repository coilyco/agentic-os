#!/usr/bin/env python3
"""Count the times a seat finds its Playwright profile held by someone else.

As a PostToolUseFailure hook, under Claude Code and goose, it logs who was refused,
who held the profile and for how long after. `--report` prints the log.
tooling-aterm-client references/browser-lockouts.md
"""
from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import time
import uuid
from datetime import datetime, timedelta, timezone
from pathlib import Path

# The words are @playwright/mcp's, and the directory in them spares any per-host config.
REFUSAL = re.compile(r"Browser is already in use for (.+?), use --isolated")
SERVER_PREFIX = "playwright"
POLL_SECONDS = 10
WATCH_LIMIT_SECONDS = 24 * 3600
LOG_ENV = "AOS_BROWSER_LOCKOUT_LOG"
GOOSE_PLUGIN = Path(".agents/plugins/agentic-os-guards")
HINT_START = "The Playwright profile is held by"
# A refusal older than this belongs to an earlier call.
REFUSAL_SECONDS = 60


def account_home() -> Path:
    """The account's home, since a native session's HOME is thrown away."""
    try:
        import pwd

        return Path(pwd.getpwuid(os.getuid()).pw_dir)
    except (ImportError, KeyError):
        return Path.home()


def log_path() -> Path:
    named = os.environ.get(LOG_ENV)
    return Path(named) if named else account_home() / ".local/state/agentic-os/browser-lockouts.jsonl"


def stamp(when: datetime) -> str:
    return when.strftime("%Y-%m-%dT%H:%M:%SZ")


def now() -> datetime:
    return datetime.now(timezone.utc)


def parse(text: str) -> datetime:
    return datetime.strptime(text, "%Y-%m-%dT%H:%M:%SZ").replace(tzinfo=timezone.utc)


def records(path: Path) -> list[dict]:
    try:
        lines = path.read_text().splitlines()
    except FileNotFoundError:
        return []
    found = []
    for line in lines:
        try:
            found.append(json.loads(line))
        except ValueError:
            continue
    return found


def append(path: Path, record: dict) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("a") as handle:
        handle.write(json.dumps(record) + "\n")


def lock_pid(profile: str) -> int:
    """The live pid in the profile's SingletonLock (a "host-pid" symlink), else 0."""
    try:
        pid = int(os.readlink(os.path.join(profile, "SingletonLock")).rsplit("-", 1)[1])
        os.kill(pid, 0)
    except PermissionError:
        return pid
    except (OSError, ValueError, IndexError):
        return 0
    return pid


def output_of(*command: str) -> str:
    try:
        return subprocess.run(command, capture_output=True, text=True, timeout=5, check=True).stdout
    except (OSError, subprocess.SubprocessError):
        return ""


def parent_table() -> dict[int, int]:
    lines = output_of("ps", "-Ao", "pid=,ppid=").splitlines()
    return dict(tuple(map(int, line.split())) for line in lines)


def refusals() -> Path:
    """Where the server wrapper leaves a refusal, one file per harness process."""
    return Path.home() / ".local/state/agentic-os/browser-refusals"


def note_refusal(text: str) -> None:
    """Keep a server's refusal for the hook of the harness that started it."""
    match = REFUSAL.search(text)
    if not match:
        return
    try:
        refusals().mkdir(parents=True, exist_ok=True)
        (refusals() / str(os.getppid())).write_text(match.group(0))
    except OSError as error:
        print(f"seat_browser_lockout: could not keep the refusal: {error}", file=sys.stderr)


def take_refusal() -> str:
    """The fresh refusal left for a process above this one, used once."""
    if not refusals().is_dir():
        return ""
    pid, seen, parents = os.getpid(), set(), parent_table()
    while pid > 1 and pid not in seen:
        path = refusals() / str(pid)
        try:
            if time.time() - path.stat().st_mtime <= REFUSAL_SECONDS:
                text = path.read_text()
                path.unlink()
                return text
        except OSError:
            pass
        seen.add(pid)
        pid = parents.get(pid, 0)
    return ""


def seat_above(pid: int) -> str:
    """The treehouse seat whose process tree holds pid, empty when none does."""
    try:
        sessions = json.loads(output_of("treehouse", "agents", "--json"))["sessions"]
        seats = {view["pid"]: view["name"] for view in sessions}
        parents = parent_table()
    except (ValueError, KeyError, TypeError):
        return ""
    seen: set[int] = set()
    while pid > 1 and pid not in seen:
        if pid in seats:
            return seats[pid]
        seen.add(pid)
        pid = parents.get(pid, 0)
    return ""


def start_watch(event: str, profile: str, holder_pid: int) -> None:
    subprocess.Popen(
        [sys.executable, str(Path(__file__).resolve()), "--watch", event, profile, str(holder_pid)],
        stdin=subprocess.DEVNULL,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        start_new_session=True,
    )


def watch(event: str, profile: str, holder_pid: int, poll: float = POLL_SECONDS) -> None:
    """Record how long the holder kept the profile after the refusal."""
    path = log_path()
    began = next((parse(r["at"]) for r in records(path) if r.get("id") == event), None)
    if began is None:
        return
    while lock_pid(profile) == holder_pid and holder_pid:
        if (now() - began).total_seconds() > WATCH_LIMIT_SECONDS:
            return
        time.sleep(poll)
    waited = int((now() - began).total_seconds())
    append(path, {"kind": "freed", "id": event, "at": stamp(now()), "waited_s": waited})


def holder_hint(holder: str, holder_pid: int, role: str = "") -> str:
    who = holder or (f"process {holder_pid}" if holder_pid else "a process that has since exited")
    command = f"treehouse browser holders {role}".strip()
    return (
        f"{HINT_START} {who}. `{command}` says since when and whether that seat is idle."
        " Ask the holding seat to run browser_close. A retry before then fails the same way."
    )


def held_by(text: str) -> str:
    """What to tell a seat about the refusal in text, empty when there is none."""
    match = REFUSAL.search(text)
    if not match:
        return ""
    holder_pid = lock_pid(match.group(1))
    return holder_hint(seat_above(holder_pid) if holder_pid else "", holder_pid)


def handle(payload: dict) -> str:
    """Log a refusal and return what to tell the seat, empty for any other failure."""
    # "mcp__<server>__<tool>" from Claude Code, "<server>__<tool>" from goose.
    server = str(payload.get("tool_name") or "").removeprefix("mcp__").split("__")[0]
    if not server.startswith(SERVER_PREFIX):
        return ""
    # goose names the event "event" and sends no error text.
    error = take_refusal() if "event" in payload else payload.get("error")
    match = REFUSAL.search(str(error or ""))
    if not match:
        return ""
    profile = match.group(1)
    role = server[len(SERVER_PREFIX):].lstrip("_")
    seat = os.environ.get("ATERM_SESSION") or str(payload.get("session_id") or "")
    holder_pid = lock_pid(profile)
    holder = seat_above(holder_pid) if holder_pid else ""

    path = log_path()
    logged = records(path)
    ended = {r.get("id") for r in logged if r.get("kind") == "freed"}
    # A retry against the same holder is the same lockout.
    repeat = any(
        r.get("kind") == "lockout" and r.get("id") not in ended and r.get("seat") == seat
        and r.get("profile") == profile and r.get("holder_pid") == holder_pid
        for r in logged
    )
    if not repeat:
        event = uuid.uuid4().hex[:12]
        append(path, {
            "kind": "lockout", "id": event, "at": stamp(now()), "role": role, "seat": seat,
            "profile": profile, "holder": holder, "holder_pid": holder_pid,
        })
        start_watch(event, profile, holder_pid)

    # The wrapper may have put it in the error already.
    return "" if HINT_START in str(error) else holder_hint(holder, holder_pid, role)


def span(seconds: int) -> str:
    minutes, seconds = divmod(seconds, 60)
    return f"{minutes}m{seconds:02d}s"


def wired(settings: Path) -> bool:
    try:
        groups = json.loads(settings.read_text())["hooks"]["PostToolUseFailure"]
        return any(Path(__file__).name in h.get("command", "") for g in groups for h in g["hooks"])
    except (OSError, ValueError, KeyError, TypeError, AttributeError):
        return False


def report(days: int) -> str:
    path, settings = log_path(), account_home() / ".claude/settings.json"
    goose = account_home() / GOOSE_PLUGIN / "hooks/hooks.json"
    logged = records(path)
    waits = {r["id"]: r["waited_s"] for r in logged if r.get("kind") == "freed"}
    since = now() - timedelta(days=days)
    rows, longest = [], 0
    for r in logged:
        if r.get("kind") != "lockout" or parse(r["at"]) < since:
            continue
        holder_pid = r.get("holder_pid") or 0
        if r["id"] in waits:
            waited, note = waits[r["id"]], ""
        elif holder_pid and lock_pid(r["profile"]) == holder_pid:
            waited, note = int((now() - parse(r["at"])).total_seconds()), " so far, still held"
        else:
            waited, note = None, ""
        longest = max(longest, waited or 0)
        length = "end not recorded" if waited is None else span(waited) + note
        holder = r.get("holder") or f"pid {holder_pid}"
        rows.append(f"{r['at']}  {r.get('role') or '-'}  {r['seat']} refused, {holder} held it, {length}")
    summary = f"{len(rows)} lockouts in the last {days} days, longest {span(longest)}"
    # A zero from an unwired host is not a zero.
    hooks = [
        f"{name}: {'wired' if wired(file) else 'NOT WIRED, so it is not counting'} ({file})"
        for name, file in (("hook", settings), ("goose hook", goose))
    ]
    return "\n".join([summary, *rows, f"log: {path}", *hooks])


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--report", action="store_true")
    parser.add_argument("--days", type=int, default=7)
    parser.add_argument("--watch", nargs=3, metavar=("EVENT", "PROFILE", "HOLDER_PID"))
    args = parser.parse_args()
    if args.report:
        print(report(args.days))
        return 0
    if args.watch:
        watch(args.watch[0], args.watch[1], int(args.watch[2]))
        return 0
    # Windows keeps no SingletonLock symlink to read.
    if os.name == "nt":
        return 0
    try:
        hint = handle(json.load(sys.stdin))
    except Exception as error:  # noqa: BLE001 - a broken counter stops no seat
        print(f"seat_browser_lockout: did not count this failure: {error}", file=sys.stderr)
        return 0
    if hint:
        output = {"hookEventName": "PostToolUseFailure", "additionalContext": hint}
        print(json.dumps({"hookSpecificOutput": output}))
    return 0


if __name__ == "__main__":
    sys.exit(main())
