#!/usr/bin/env python3
"""A seat's shell, for what hooks cannot redact: failed commands, and goose (COI-4860).

goose runs it as `$GOOSE_SHELL -c CMD`, Claude's shell prefix as one string. Output goes
to private files and is redacted onward. See references/secret-guard.md
"""
from __future__ import annotations

import os
import re
import shlex
import shutil
import signal
import subprocess
import sys
import tempfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

try:
    from seat_secret_guard import fetch_mode, redact, refusal, secret_values
except Exception as broken:  # noqa: BLE001 - a broken guard fails open
    LOAD_ERROR = broken

    def secret_values(*_: object):
        raise LOAD_ERROR

    fetch_mode = redact = refusal = secret_values

SNAPSHOT_SHELL = re.compile(r"/shell-snapshots/snapshot-(bash|zsh)-")
CHUNK = 1 << 16
LINE_CAP = 1 << 20  # a longer line goes out in pieces
HOLD = 1 << 13  # kept back from each piece, so no secret is cut in two
FORWARDED = (signal.SIGTERM, signal.SIGINT, signal.SIGHUP, signal.SIGQUIT)

# Hooks and MCP starts go to sh and never reach Python. A missing script or python3
# runs the command plain, since a shell that fails would stop every seat.
LAUNCHER = """#!/bin/sh
# Written by seat_redact_shell.py (COI-4860). Named bash, since goose tells the model the name.
s={script}
case "$1" in
  -c|*/shell-snapshots/snapshot-*)
    if [ -f "$s" ] && command -v python3 >/dev/null 2>&1; then exec python3 -I "$s" "$@"; fi ;;
esac
case "$1" in
  -c) exec bash "$@" ;;
  */shell-snapshots/snapshot-zsh-*) exec zsh -c "$1" ;;
  */shell-snapshots/snapshot-*) exec bash -c "$1" ;;
esac
exec /bin/sh -c "$1"
"""


def write_launcher(folder: Path) -> Path:
    folder.mkdir(parents=True, exist_ok=True)
    launcher = folder / "bash"
    staged = folder / f".bash.{os.getpid()}"
    staged.write_text(LAUNCHER.format(script=shlex.quote(str(Path(__file__).resolve()))))
    staged.chmod(0o755)
    staged.replace(launcher)  # a seat may be running the old one
    return launcher


class Stream:
    """One of the command's outputs: a private file it writes, and where its lines go."""

    def __init__(self, sink: int, mode: str) -> None:
        handle, name = tempfile.mkstemp(prefix="seat-shell-")
        os.close(handle)
        # A file, not a pipe: a background child then holds nothing open.
        self.writer = os.open(name, os.O_WRONLY | os.O_APPEND)
        self.reader = os.open(name, os.O_RDONLY)
        os.unlink(name)
        self.sink, self.mode, self.offset, self.held = sink, mode, 0, b""

    def pump(self, values: list[str], final: bool) -> None:
        if os.fstat(self.reader).st_size < self.offset:
            self.offset = 0  # the command truncated its own output
        while chunk := os.pread(self.reader, CHUNK, self.offset):
            self.offset += len(chunk)
            self.held += chunk
            self._send_lines(values)
        if final:
            self._send(_clean(self.held, values, self.mode))
            self.held = b""

    def _send_lines(self, values: list[str]) -> None:
        cut = self.held.rfind(b"\n") + 1
        if cut:
            self._send(_clean(self.held[:cut], values, self.mode))
            self.held = self.held[cut:]
        elif len(self.held) > LINE_CAP:
            cleaned = _clean(self.held, values, self.mode)
            self._send(cleaned[:-HOLD])
            self.held = cleaned[-HOLD:]

    def _send(self, data: bytes) -> None:
        try:
            while data:
                data = data[os.write(self.sink, data):]
        except OSError:
            pass  # the reader left, and the command still has to finish


def _clean(data: bytes, values: list[str], mode: str) -> bytes:
    text = data.decode("utf-8", "surrogateescape")  # binary output survives the round trip
    return redact(text, values, mode).encode("utf-8", "surrogateescape")


def _plain(run: list[str]) -> None:
    # Python ignores these, and an exec would hand that on.
    signal.signal(signal.SIGPIPE, signal.SIG_DFL)
    signal.signal(signal.SIGXFSZ, signal.SIG_DFL)
    os.execv(run[0], run)


def run_redacted(run: list[str]) -> int:
    try:
        values, mode = secret_values(), fetch_mode(run[2])
        out = Stream(1, mode)
        err = out if os.path.samestat(os.fstat(1), os.fstat(2)) else Stream(2, mode)
    except Exception as error:  # noqa: BLE001 - a broken guard fails open
        print(f"seat_redact_shell: ran the command unredacted: {error}", file=sys.stderr, flush=True)
        _plain(run)
    if mode == "all":
        note = "output hidden, this call decrypts an SSM parameter (see secret-guard.md)"
        print(f"seat_redact_shell: {note}", file=sys.stderr, flush=True)
    child = subprocess.Popen(run, stdout=out.writer, stderr=err.writer, close_fds=False)
    for number in FORWARDED:
        signal.signal(number, lambda received, _frame: child.send_signal(received))
    done = False
    while not done:
        try:
            child.wait(0.05)
            done = True
        except subprocess.TimeoutExpired:
            pass
        for stream in {out, err}:
            stream.pump(values, done)
    return child.returncode


def main(argv: list[str]) -> int:
    if len(argv) == 2 and argv[0] == "--launcher":
        print(write_launcher(Path(argv[1])))
        return 0
    if len(argv) >= 2 and argv[0] == "-c":  # goose, which has no hook that can redact
        try:
            why = refusal(argv[1])
        except Exception:  # noqa: BLE001 - a broken guard fails open
            why = ""
        if why:
            print(why, file=sys.stderr)
            return 2
        kind, command, rest = "bash", argv[1], argv[2:]
    elif len(argv) == 1:
        match = SNAPSHOT_SHELL.search(argv[0])
        kind, command, rest = match.group(1) if match else "bash", argv[0], []
    else:
        print("usage: seat_redact_shell.py -c CMD | CMD | --launcher DIR", file=sys.stderr)
        return 64
    code = run_redacted([shutil.which(kind) or "/bin/sh", "-c", command, *rest])
    if code < 0:  # end the way the command did, so the caller reads a kill as a kill
        if -code != signal.SIGKILL:
            signal.signal(-code, signal.SIG_DFL)
        os.kill(os.getpid(), -code)
    return code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
