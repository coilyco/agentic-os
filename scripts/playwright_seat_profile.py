#!/usr/bin/env python3
"""Run a seat's Playwright MCP server on a profile that frees itself.

playwright_seat_profile.py [--slots] [--idle-minutes N] -- <server command>

The server's stdio passes through. After N minutes with no browser call the
browser is closed, which releases the profile. With --slots a seat claims a
profile on its first browser call and frees it when idle. tooling-aterm-client
references/browser-profiles.md
"""
from __future__ import annotations

import argparse
import json
import os
import shutil
import signal
import subprocess
import sys
import threading
import time
from pathlib import Path

from seat_browser_lockout import REFUSAL, held_by, lock_pid, note_refusal

try:
    import fcntl
except ImportError:  # Windows
    fcntl = None

SLOT_LIMIT = 32
CLOSE_ID = "seat-profile-idle-close"
# How long a browser call waits behind our own close before going through anyway.
CLOSE_WAIT_SECONDS = 30
CDP_ENV = "PLAYWRIGHT_MCP_CDP_ENDPOINT"
# Replayed to a restarted server, so the harness never sees a second handshake.
HANDSHAKE = ("initialize", "notifications/initialized")


def config_profile(command: list[str]) -> str:
    """The userDataDir the server's --config names, empty when it keeps none."""
    for index, argument in enumerate(command):
        if argument.startswith("--config="):
            named = argument.partition("=")[2]
        elif argument == "--config" and index + 1 < len(command):
            named = command[index + 1]
        else:
            continue
        try:
            browser = json.loads(Path(named).read_text())["browser"]
            if browser.get("isolated"):
                return ""
            return str(browser.get("userDataDir") or "")
        except (OSError, ValueError, KeyError, AttributeError):
            return ""
    return ""


def host_profile(named: str, platform: str = sys.platform) -> str:
    """Where this host keeps a profile the config names by its macOS path."""
    _, found, rest = named.partition("/Library/Application Support/")
    if not (found and named.startswith("/Users/") and platform.startswith("linux")):
        return named
    data = os.environ.get("XDG_DATA_HOME") or os.path.expanduser("~/.local/share")
    return os.path.join(data, rest)


def claim_slot(profile: str) -> tuple[str, object]:
    """The first free profile directory of the role, and the open lock that holds it.

    Chromium locks a profile only at first use, so two seats starting together
    would both read the first one as free.
    """
    os.makedirs(os.path.dirname(profile), exist_ok=True)
    for slot in range(1, SLOT_LIMIT + 1):
        directory = profile if slot == 1 else f"{profile}-slot{slot}"
        handle = open(f"{directory}.lock", "a")
        try:
            fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except OSError:
            handle.close()
            continue
        # A browser this script did not start, such as the streamed one.
        if lock_pid(directory):
            handle.close()
            continue
        return directory, handle
    return profile, None


class Slot:
    """The profile this seat holds, claimed on a browser call and freed when idle."""

    def __init__(self, profile: str, claim=claim_slot) -> None:
        self.profile, self.claim = profile, claim
        self.directory, self.handle, self.claimed = profile, None, False

    def acquire(self) -> str:
        if not self.claimed:
            try:
                self.directory, self.handle = self.claim(self.profile)
            except OSError as error:
                print(f"playwright_seat_profile: no slot, using the role's profile: {error}", file=sys.stderr)
                self.directory, self.handle = self.profile, None
            self.claimed = True
        return self.directory

    def release(self) -> None:
        if self.handle:
            self.handle.close()
        self.handle, self.claimed = None, False


class Traffic:
    """Which browser calls are open, and how long since the last one."""

    def __init__(self, idle_seconds: float, clock=time.monotonic) -> None:
        self.idle_seconds, self.clock = idle_seconds, clock
        self.calls: set = set()
        self.used = False
        self.last = clock()

    def from_client(self, message: dict) -> None:
        if message.get("method") == "tools/call":
            self.calls.add(message.get("id"))
            self.used = (message.get("params") or {}).get("name") != "browser_close"
            self.last = self.clock()
        elif message.get("method") == "notifications/cancelled":
            self.calls.discard((message.get("params") or {}).get("requestId"))
            self.last = self.clock()

    def from_server(self, message: dict) -> None:
        if "method" not in message and message.get("id") in self.calls:
            self.calls.discard(message.get("id"))
            self.last = self.clock()

    def quiet(self) -> bool:
        return not self.calls and self.clock() - self.last >= self.idle_seconds

    def due(self) -> bool:
        return self.used and self.quiet()


def decoded(line: bytes) -> dict:
    try:
        message = json.loads(line)
    except ValueError:
        return {}
    return message if isinstance(message, dict) else {}


def error_text(message: dict) -> str:
    """What a failed tool call said, empty for anything else."""
    result = message.get("result")
    if not isinstance(result, dict) or not result.get("isError"):
        return ""
    parts = result.get("content") or []
    return " ".join(str(part.get("text", "")) for part in parts if isinstance(part, dict))


def told(message: dict, hint: str) -> bytes:
    """The response line with hint added to the text part that carries the refusal."""
    for part in message["result"]["content"]:
        if isinstance(part, dict) and REFUSAL.search(str(part.get("text", ""))):
            part["text"] = f"{part['text']}\n{hint}"
            break
    return json.dumps(message).encode() + b"\n"


class Relay:
    def __init__(self, child, traffic: Traffic, out, slot=None, spawn=None, directory="") -> None:
        self.child, self.traffic, self.out = child, traffic, out
        self.slot, self.spawn, self.directory = slot, spawn, directory
        self.handshake: list[bytes] = []
        self.replayed: set = set()
        self.state = threading.Lock()
        self.open_for_calls = threading.Event()
        self.open_for_calls.set()

    def send(self, line: bytes) -> None:
        self.child.stdin.write(line)
        self.child.stdin.flush()

    def take_slot(self) -> None:
        """Claim a profile for this call, and move the server onto it if it differs."""
        directory = self.slot.acquire()
        if directory != self.directory:
            self.restart(directory)

    def restart(self, directory: str) -> None:
        # Only reached with no browser open, so nothing is lost but the process.
        old = self.child
        old.terminate()
        old.wait()
        self.child, self.directory = self.spawn(directory), directory
        for line in self.handshake:
            message = decoded(line)
            if "id" in message:
                self.replayed.add(message["id"])
            self.send(line)

    def client_line(self, line: bytes) -> None:
        message = decoded(line)
        method = message.get("method")
        if method == "tools/call":
            self.open_for_calls.wait(CLOSE_WAIT_SECONDS)
        browses = method == "tools/call" and (message.get("params") or {}).get("name") != "browser_close"
        with self.state:
            if method in HANDSHAKE:
                self.handshake.append(line)
            if browses and self.slot:
                self.take_slot()
            self.traffic.from_client(message)
            self.send(line)

    def server_line(self, line: bytes) -> None:
        message = decoded(line)
        with self.state:
            if message.get("id") == CLOSE_ID and "method" not in message:
                self.open_for_calls.set()
                return
            if "method" not in message and message.get("id") in self.replayed:
                self.replayed.discard(message["id"])
                return
            self.traffic.from_server(message)
        said = error_text(message)
        # Before the harness reads the line, so its failure hook finds it.
        note_refusal(said)
        # In the result itself, since not every harness lets a hook add to it.
        if hint := held_by(said):
            line = told(message, hint)
        self.out.write(line)
        self.out.flush()

    def close_if_idle(self) -> bool:
        with self.state:
            if not self.traffic.due():
                self.free_slot()
                return False
            self.traffic.used = False
            self.open_for_calls.clear()
            call = {"name": "browser_close", "arguments": {}}
            request = {"jsonrpc": "2.0", "id": CLOSE_ID, "method": "tools/call", "params": call}
            self.send(json.dumps(request).encode() + b"\n")
        return True

    def free_slot(self) -> None:
        """Let another seat have the profile once this one's browser is closed and quiet."""
        closed = self.open_for_calls.is_set() and not self.traffic.used
        if self.slot and self.slot.claimed and closed and self.traffic.quiet():
            self.slot.release()


def relay(spawn, directory: str, idle_seconds: float, slot: Slot | None = None) -> int:
    link = Relay(spawn(directory), Traffic(idle_seconds), sys.stdout.buffer, slot, spawn, directory)
    for signum in (signal.SIGTERM, signal.SIGINT):
        signal.signal(signum, lambda *_: link.child.terminate())

    def from_client() -> None:
        # Unbuffered, so a thread still reading cannot wedge the interpreter's exit.
        with os.fdopen(0, "rb", buffering=0, closefd=False) as client:
            pending = b""
            while chunk := client.read(65536):
                pending += chunk
                *lines, pending = pending.split(b"\n")
                for line in lines:
                    link.client_line(line + b"\n")
        with link.state:
            link.child.stdin.close()

    def from_server() -> None:
        child = link.child
        while True:
            for line in iter(child.stdout.readline, b""):
                link.server_line(line)
            with link.state:
                if link.child is child:
                    return
                child = link.child

    def watch_idle() -> None:
        while link.child.poll() is None:
            time.sleep(min(idle_seconds, 5))
            if link.close_if_idle():
                print("playwright_seat_profile: closed an idle browser", file=sys.stderr, flush=True)

    reader = threading.Thread(target=from_server)
    reader.start()
    for target in (from_client, watch_idle):
        threading.Thread(target=target, daemon=True).start()
    while True:
        child = link.child
        code = child.wait()
        with link.state:
            if link.child is child:
                break
    reader.join(timeout=5)
    return code


def main() -> int:
    parser = argparse.ArgumentParser(description=(__doc__ or "").split("\n", 1)[0])
    parser.add_argument("--slots", action="store_true", help="give each further seat its own profile")
    parser.add_argument("--idle-minutes", type=float, default=10)
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    command = args.command[1:] if args.command[:1] == ["--"] else args.command
    if not command:
        parser.error("name the server command after --")
    # Windows finds `npx.cmd` only through PATHEXT, which subprocess does not read.
    command = [shutil.which(command[0]) or command[0], *command[1:]]

    # A browser reached over CDP belongs to someone else, so it is left alone.
    named = config_profile(command)
    shared = os.environ.get(CDP_ENV) or any(a.startswith("--cdp-endpoint") for a in command)
    if fcntl is None or shared or not named:
        return subprocess.call(command)

    profile = host_profile(named)

    def spawn(directory: str) -> subprocess.Popen:
        argv = command
        if directory != named:
            argv = [*command, "--user-data-dir", directory]
            print(f"playwright_seat_profile: profile {directory}", file=sys.stderr, flush=True)
        return subprocess.Popen(argv, stdin=subprocess.PIPE, stdout=subprocess.PIPE)

    return relay(spawn, profile, args.idle_minutes * 60, Slot(profile) if args.slots else None)


if __name__ == "__main__":
    sys.exit(main())
