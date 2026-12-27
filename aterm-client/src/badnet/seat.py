"""A seat that stands in for claude on a test daemon, for the bad-network harness.

It turns bracketed paste on, as claude does, so the client sends a paste. Each message it
takes is one line in a received log, which is how the harness counts a message lost or
taken twice, and one prompt and one reply in a transcript the daemon reads as claude's.
A pasted image path becomes `[Image #N]`, as claude records it (COI-3964).
Reference: tooling-aterm-client, references/bad-network.md (COI-5890).
"""

from __future__ import annotations

import json
import os
import re
import select
import sys
import termios
import time
import tty
import uuid
from datetime import UTC, datetime
from pathlib import Path

PASTE_OPEN, PASTE_CLOSE = b"\x1b[200~", b"\x1b[201~"
IMAGE_PATH = re.compile(r"^/\S+\.(png|jpe?g|gif|webp)$", re.IGNORECASE)
# One pixel, so an image block has the shape claude writes without the bytes.
PIXEL = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFBQIAX8jx0gAAAABJRU5ErkJggg=="


def now() -> str:
    return datetime.now(UTC).isoformat(timespec="milliseconds").replace("+00:00", "Z")


class Seat:
    def __init__(self, transcript: Path, received: Path, label: str):
        self.transcript, self.received, self.label = transcript, received, label
        self.images = 0
        self.parent = ""
        transcript.parent.mkdir(parents=True, exist_ok=True)
        transcript.touch()

    def write(self, line: dict) -> None:
        line.setdefault("uuid", str(uuid.uuid4()))
        line["parentUuid"], self.parent = self.parent, line["uuid"]
        with self.transcript.open("a") as out:
            out.write(json.dumps(line) + "\n")

    def take(self, parts: list[tuple[bool, str]]) -> None:
        """One submitted message: its pastes and typed runs, in order."""
        words, blocks = [], []
        for pasted, text in parts:
            if pasted and IMAGE_PATH.match(text.strip()):
                self.images += 1
                words.append(f"[Image #{self.images}] ")
                blocks.append({"type": "image", "source": {"type": "base64", "media_type": "image/png", "data": PIXEL}})
            else:
                words.append(text)
        text = "".join(words).strip()
        if not text:
            return
        with self.received.open("a") as log:
            log.write(json.dumps({"at": time.time(), "text": text}) + "\n")
        self.write({"type": "user", "timestamp": now(), "message": {"role": "user", "content": blocks + [{"type": "text", "text": text}]}})
        reply = f"Took it: {text[:80]}"
        self.write({"type": "assistant", "timestamp": now(), "message": {
            "id": f"msg_{uuid.uuid4().hex[:12]}", "role": "assistant", "model": "claude-fixture", "stop_reason": "end_turn",
            "content": [{"type": "text", "text": reply}],
        }})
        sys.stdout.write(f"\r\n> {text}\r\n{reply}\r\n")
        sys.stdout.flush()


def main() -> int:
    transcript, received, label = Path(sys.argv[1]), Path(sys.argv[2]), sys.argv[3]
    seat = Seat(transcript, received, label)
    fd = sys.stdin.fileno()
    old = termios.tcgetattr(fd)
    tty.setraw(fd)
    # Bracketed paste on, then the mark the daemon reads as a claude prompt being ready.
    sys.stdout.write(f"\x1b[?2004h{label} seat, ready\r\nTry \"anything\"\r\n")
    sys.stdout.flush()
    buf, parts, typed = b"", [], b""
    try:
        while True:
            # An idle claude draws nothing, and output would read as busy to the client.
            select.select([fd], [], [])
            chunk = os.read(fd, 65536)
            if not chunk:
                return 0
            buf += chunk
            while buf:
                if buf.startswith(PASTE_OPEN):
                    end = buf.find(PASTE_CLOSE)
                    if end < 0:
                        break
                    if typed:
                        parts.append((False, typed.decode(errors="replace")))
                        typed = b""
                    parts.append((True, buf[len(PASTE_OPEN):end].decode(errors="replace")))
                    buf = buf[end + len(PASTE_CLOSE):]
                    continue
                if buf[:1] in (b"\r", b"\n"):
                    buf = buf[1:]
                    if typed:
                        parts.append((False, typed.decode(errors="replace")))
                        typed = b""
                    if "".join(text for _, text in parts).strip() == "/exit":
                        return 0
                    seat.take(parts)
                    parts = []
                    continue
                if buf[:1] == b"\x1b" and len(buf) < len(PASTE_OPEN) and PASTE_OPEN.startswith(buf):
                    break
                if buf[:1] == b"\x7f":
                    typed, buf = typed[:-1], buf[1:]
                    continue
                typed, buf = typed + buf[:1], buf[1:]
    finally:
        termios.tcsetattr(fd, termios.TCSADRAIN, old)


if __name__ == "__main__":
    sys.exit(main())
