"""A throwaway aterm daemon for a test, on its own state, ending with everything it started.

A holder leads its own session and outlives its daemon by design (COI-5121), and a
daemon with no state dir of its own loads and rewrites the live one's (COI-5110).
"""

from __future__ import annotations

import os
import shutil
import signal
import subprocess
import sys
import time
from collections.abc import Iterator
from contextlib import contextmanager
from pathlib import Path


def processes() -> dict[int, tuple[int, str]]:
    """pid -> (ppid, command) for every process, from one ps read."""
    shown = subprocess.run(["ps", "-axo", "pid=,ppid=,command="], capture_output=True, text=True, check=False).stdout
    table = {}
    for line in shown.splitlines():
        parts = line.split(None, 2)
        if len(parts) == 3:
            table[int(parts[0])] = (int(parts[1]), parts[2])
    return table


def holds_under(root: Path) -> list[int]:
    """Holds serving a socket under root, whatever name the binary runs as."""
    marker = f" hold --socket {root}/"
    return [pid for pid, (_, command) in processes().items() if marker in command]


def kill_tree(roots: list[int]) -> None:
    table = processes()
    todo, doomed = list(roots), []
    while todo:
        pid = todo.pop()
        doomed.append(pid)
        todo += [child for child, (parent, _) in table.items() if parent == pid]
    for pid in reversed(doomed):
        try:
            os.kill(pid, signal.SIGKILL)
        except ProcessLookupError:
            pass


def settled_holds(root: Path, settle: float = 5.0) -> list[int]:
    """Holds left under root, after giving a seat that was just closed time to exit."""
    deadline = time.monotonic() + settle
    while True:
        found = holds_under(root)
        if not found or time.monotonic() >= deadline:
            return found
        time.sleep(0.25)


@contextmanager
def throwaway_daemon(root: Path, env: dict[str, str]) -> Iterator[subprocess.Popen]:
    """Run `treectl daemon` with its socket and state under root, and remove both afterwards."""
    env["ATERM_DAEMON_SOCKET"] = str(root / "d.sock")
    env["ATERM_STATE_DIR"] = str(root / "state" / "sessions")
    # Settings and links are read from home, so it gets its own as well.
    env["HOME"] = str(root / "home")
    (root / "home").mkdir(exist_ok=True)
    if shutil.which("treectl", path=env.get("PATH")) is None and (older := shutil.which("treehouse", path=env.get("PATH"))):
        # A host on an older aos has the binary only as treehouse.
        (root / "bin").mkdir(exist_ok=True)
        (root / "bin" / "treectl").symlink_to(older)
        env["PATH"] = f"{root / 'bin'}:{env['PATH']}"
    daemon = subprocess.Popen(["treectl", "daemon", "--tailnet-port", ""], env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    # Teardown does not run when pytest is killed, as by `timeout`, so a watcher in
    # its own session, which that signal does not reach, ends the daemon instead.
    watcher = subprocess.Popen(
        [sys.executable, __file__, str(os.getpid()), str(daemon.pid), str(root)],
        stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True,
    )
    try:
        yield daemon
    finally:
        daemon.terminate()
        daemon.wait(timeout=10)
        leaked = settled_holds(root)
        kill_tree(leaked)
        watcher.kill()
        watcher.wait(timeout=10)
        shutil.rmtree(root, ignore_errors=True)
        assert not leaked, f"{len(leaked)} aterm holds outlived the test daemon (COI-3636), now killed"


def watch(owner: int, daemon: int, root: Path) -> None:
    """Wait for owner to die, then end the daemon and every hold under root."""
    while True:
        try:
            os.kill(owner, 0)
        except ProcessLookupError:
            break
        time.sleep(0.25)
    kill_tree(([daemon] if "daemon" in processes().get(daemon, (0, ""))[1] else []) + holds_under(root))
    shutil.rmtree(root, ignore_errors=True)


if __name__ == "__main__":
    watch(int(sys.argv[1]), int(sys.argv[2]), Path(sys.argv[3]))
