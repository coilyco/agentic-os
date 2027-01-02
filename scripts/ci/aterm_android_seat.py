#!/usr/bin/env python3
"""The daemon half of the Android emulator journey: a stub seat and the host-side assertions.

The emulated app sends an image to a real `treectl daemon` on the runner. This
script starts the stub seat that daemon serves, and afterwards reads what the
daemon did: the file it wrote beside its socket and the path the app typed into
the seat. `upload` plays the client, so the same assertion has a positive
control that needs no emulator. Design: tooling-aterm-client references/android.md.
Standard library only.
"""
from __future__ import annotations

import argparse
import base64
import hashlib
import json
import shlex
import socket
import sys
import time
from datetime import datetime, timedelta, timezone
from pathlib import Path

ROLE = "frontend-eng"


def talk(sock_path: str):
    """Return (send, recv) over the daemon's unix socket, one JSON object per line."""
    sock = socket.socket(socket.AF_UNIX)
    sock.settimeout(10)
    sock.connect(sock_path)
    reader = sock.makefile("rb")

    def recv() -> dict:
        line = reader.readline()
        if not line:
            raise SystemExit("the daemon closed the socket")
        return json.loads(line)

    def send(frame: dict, reply: bool = True) -> dict:
        """Send a frame and return the reply that echoes its id, skipping pushed frames."""
        frame = {**frame, "id": frame.get("id", "1")}
        sock.sendall(json.dumps(frame).encode() + b"\n")
        if not reply:
            return {}
        while True:
            reply = recv()
            if reply.get("id") == frame["id"]:
                return reply

    sock.sendall(json.dumps({"type": "hello", "format": "aterm.daemon.v1", "version": "ci"}).encode() + b"\n")
    welcome = recv()
    if welcome.get("type") != "welcome" or welcome.get("error"):
        raise SystemExit(f"expected a welcome frame, got {welcome.get('type')!r}")
    return send, welcome


def start(args: argparse.Namespace) -> int:
    """Spawn a seat that appends each line typed into it to args.log."""
    send, _ = talk(args.socket)
    # A trigger file makes the seat run its own opener, which carries its token.
    trigger = f"{args.log}.open"
    # A busy file holds a count of seconds the seat prints a line a second, so the screen
    # is not blank and the daemon reads the seat as working (Stop needs both, COI-5954).
    busy = f"{args.log}.busy"
    work = 'i=0; while [ "$i" -lt "$n" ]; do printf "Working on it (%ss)\\r\\n" "$i"; i=$((i+1)); sleep 1; done'
    watcher = (
        f'while sleep 1; do [ -f "{trigger}" ] && {{ "$BROWSER" "$(cat "{trigger}")"; rm -f "{trigger}"; }}; '
        f'[ -f "{busy}" ] && {{ n=$(cat "{busy}"); rm -f "{busy}"; ({work}) & }}; done'
    )
    keep = f'printf %s "$ATERM_SESSION_TOKEN" > "{args.log}.token"'
    script = f'{keep}; ({watcher}) & while IFS= read -r line; do printf "%s\\n" "$line" >> "{args.log}"; done'
    # `treectl open` finds a daemon on its own socket only through this variable.
    env = [f"ATERM_DAEMON_SOCKET={args.socket}"]
    frame = {"type": "spawn", "session": args.seat, "role": ROLE, "argv": ["/bin/sh", "-c", script], "env": env, "rows": 24, "cols": 80}
    if getattr(args, "transcript", False):
        # A reply is read only from a harness transcript, so the seat passes for claude
        # with one it can append to. Other step files keep the plain seat (COI-6511).
        path = stub_transcript(args.socket)
        path.parent.mkdir(parents=True, exist_ok=True)
        path.touch()
        frame.update({
            "seat": "claude", "cwd": "/", "argv": ["/bin/sh", "-c", PROMPT + script, args.seat, "--session-id", STUB_CONVERSATION],
            "env": env + [f"CLAUDE_CONFIG_DIR={path.parents[2]}"],
        })
    reply = send(frame)
    if reply.get("type") != "spawned":
        raise SystemExit(f"spawn refused: {reply}")
    print(f"seat {reply.get('session')} running as pid {reply.get('pid')}")
    return 0


def widget(args: argparse.Namespace) -> int:
    """Save a push widget as the stub seat, or set the data of the one already saved."""
    send, _ = talk(args.socket)
    token = Path(f"{args.log}.token").read_text()
    kept = Path(f"{args.log}.widget")
    if not kept.exists():
        blocks = [{"type": "stat", "label": "Open", "value": "{count}"}, {"type": "progress", "label": "Reviewed", "value": "{done}", "of": "{count}"}]
        definition = {"format": "treehouse.widget.v1", "title": "CI pull requests", "source": {"kind": "push"}, "blocks": blocks}
        saved = send({"type": "widget_save", "token": token, "definition": definition})
        if saved.get("type") != "widget_saved":
            raise SystemExit(f"widget save refused: {saved}")
        kept.write_text(saved["widget_id"])
    reply = send({"type": "widget_data", "token": token, "widget_id": kept.read_text(), "widget_data": {"count": int(args.count), "done": 2}})
    if reply.get("type") != "widget_data_set":
        raise SystemExit(f"widget data refused: {reply}")
    print(f"widget {kept.read_text()} has count {args.count}")
    return 0


def upload(args: argparse.Namespace) -> int:
    """Act as a client: attach to the seat, send the image, and type the returned path in."""
    send, welcome = talk(args.socket)
    if "image-upload" not in (welcome.get("features") or []):
        raise SystemExit("this daemon does not offer image-upload")
    attached = send({"type": "attach", "session": args.seat, "rows": 24, "cols": 80})
    if attached.get("type") == "error":
        raise SystemExit(f"attach refused: {attached}")
    data = base64.b64encode(Path(args.png).read_bytes()).decode()
    reply = send({"type": "image_upload", "session": args.seat, "data": data})
    print(json.dumps({k: v for k, v in reply.items() if k != "data"}))
    if reply.get("type") != "image_uploaded":
        return 1
    send({"type": "input", "session": args.seat, "data": base64.b64encode((reply["path"] + "\n").encode()).decode()}, reply=False)
    return 0


# A claude seat is ready at its prompt mark, as in aterm_fixture_seats.py.
PROMPT = r"""printf 'Try "\r\033[2K'; """
CONVERSATION = "e1e1e1e1-0000-4000-8000-000000000001"
# The stub seat's own conversation, when it is started with `--transcript`.
STUB_CONVERSATION = "e2e2e2e2-0000-4000-8000-000000000001"


def stub_transcript(socket_path: str) -> Path:
    """Where the stub seat's claude transcript lives, beside the daemon's socket."""
    return Path(socket_path).parent / "lane-stub-claude" / "projects" / "lane" / f"{STUB_CONVERSATION}.jsonl"


def say_seat(args: argparse.Namespace) -> int:
    """Append one finished turn, a prompt and the reply in args.text, to the stub seat's transcript.

    The daemon keys a reply's `last_reply_at` on the reply line's timestamp, so each call stamps
    one later than the last line. A shared second would read as the same reply."""
    path = stub_transcript(args.socket)
    if not path.exists():
        raise SystemExit(f"{path} does not exist: start the stub seat with --transcript first")
    written = [json.loads(line) for line in path.read_text().splitlines() if line.strip()]
    stamp = datetime.now(timezone.utc)
    if written:
        last = datetime.fromisoformat(written[-1]["timestamp"].replace("Z", "+00:00"))
        stamp = max(stamp, last + timedelta(milliseconds=1))
    turn = len(written) // 2 + 1
    # The transcript reader keys items by uuid, so a line with none is dropped.
    asked, answered = (f"e2e2e2e2-0000-4000-8000-{turn * 2 + offset:012d}" for offset in (0, 1))
    at = stamp.strftime("%Y-%m-%dT%H:%M:%S.%f")[:-3] + "Z"
    lines = [
        {"type": "user", "uuid": asked, "parentUuid": written[-1]["uuid"] if written else None, "timestamp": at, "isSidechain": False,
         "origin": {"kind": "human"}, "promptSource": "typed", "message": {"role": "user", "content": f"Voice turn {turn}."}},
        {"type": "assistant", "uuid": answered, "parentUuid": asked, "timestamp": at, "isSidechain": False, "message": {
            "id": f"msg_stub_{turn}", "role": "assistant", "model": "claude-fixture", "stop_reason": "end_turn",
            "content": [{"type": "text", "text": args.text}],
        }},
    ]
    with path.open("a") as out:
        out.write("".join(json.dumps(line) + "\n" for line in lines))
    print(f"seat {args.seat} replied, turn {turn}, at {at}")
    return 0


def reply_seat(args: argparse.Namespace) -> int:
    """Spawn a claude seat whose transcript holds one finished turn: the reply in args.text."""
    claude = Path(args.socket).parent / "lane-claude"
    path = claude / "projects" / "lane" / f"{CONVERSATION}.jsonl"
    path.parent.mkdir(parents=True, exist_ok=True)
    now = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime())
    # The transcript reader keys items by uuid, so a line with none is dropped.
    asked, answered = "e1e1e1e1-0000-4000-8000-000000000011", "e1e1e1e1-0000-4000-8000-000000000012"
    lines = [
        {"type": "user", "uuid": asked, "parentUuid": None, "timestamp": now, "isSidechain": False, "origin": {"kind": "human"},
         "promptSource": "typed", "message": {"role": "user", "content": "Show me the command."}},
        {"type": "assistant", "uuid": answered, "parentUuid": asked, "timestamp": now, "isSidechain": False, "message": {
            "id": "msg_lane", "role": "assistant", "model": "claude-fixture", "stop_reason": "end_turn",
            "content": [{"type": "text", "text": Path(args.text).read_text()}],
        }},
    ]
    path.write_text("".join(json.dumps(line) + "\n" for line in lines))
    send, _ = talk(args.socket)
    script = PROMPT + "while sleep 5; do :; done"
    reply = send({
        "type": "spawn", "session": args.seat, "role": "fixture", "identity": "Reply", "seat": "claude",
        "argv": ["/bin/sh", "-c", script, args.seat, "--session-id", CONVERSATION],
        "env": [f"CLAUDE_CONFIG_DIR={claude}"], "cwd": "/", "rows": 24, "cols": 80,
    })
    if reply.get("type") != "spawned":
        raise SystemExit(f"spawn refused: {reply}")
    print(f"reply seat {reply.get('session')} running as pid {reply.get('pid')}")
    return 0


def menu_seat(args: argparse.Namespace) -> int:
    """Spawn a claude seat that draws the captured menu in args.text and keeps every byte typed at it."""
    home = Path(args.socket).parent
    screen = home / "lane-menu.screen"
    rows = Path(args.text).read_text().rstrip("\n").split("\n")
    screen.write_text("\x1b[2J\x1b[H" + "\r\n".join(rows))
    log = Path(args.log).resolve()
    log.write_bytes(b"")
    # Raw mode keeps a key with no Enter after it. A new size draws the menu again.
    script = (
        f'stty raw -echo; cat "{screen}"; '
        f'(last=$(stty size </dev/tty); while sleep 1; do now=$(stty size </dev/tty); '
        f'[ "$now" = "$last" ] || {{ last=$now; cat "{screen}"; }}; done) & exec cat >> "{log}"'
    )
    send, _ = talk(args.socket)
    reply = send({"type": "spawn", "session": args.seat, "role": "fixture", "identity": "Menu", "seat": "claude", "argv": ["/bin/sh", "-c", script], "cwd": "/", "rows": 24, "cols": 80})
    if reply.get("type") != "spawned":
        raise SystemExit(f"spawn refused: {reply}")
    print(f"menu seat {reply.get('session')} running as pid {reply.get('pid')}")
    return 0


def cards_seat(args: argparse.Namespace) -> int:
    """Spawn a seat that shows one picture and then keeps a three-option question open (COI-3865)."""
    script = f'"{args.bin}" show "{args.text}" --title "A picture to see" || true; while :; do "{args.bin}" ask --header Fixture "Pick one" "red::the first option" green blue || true; sleep 2; done'
    send, _ = talk(args.socket)
    env = [f"ATERM_DAEMON_SOCKET={args.socket}"]
    reply = send({"type": "spawn", "session": args.seat, "role": ROLE, "identity": "Cards", "argv": ["/bin/sh", "-c", script], "env": env, "cwd": str(Path(args.text).parent), "rows": 24, "cols": 80})
    if reply.get("type") != "spawned":
        raise SystemExit(f"spawn refused: {reply}")
    print(f"cards seat {reply.get('session')} running as pid {reply.get('pid')}")
    return 0


def opens_seat(args: argparse.Namespace) -> int:
    """Spawn a seat that asks the app to open each address in args.text (a JSON list), as `/login` does."""
    # The daemon counts the app once it subscribes, and `open` has no native browser here,
    # so each address is retried until the app takes it.
    opens = "; ".join(
        f'n=0; until "{args.bin}" open {shlex.quote(url)}; do n=$((n+1)); [ $n -ge 30 ] && break; sleep 4; done'
        for url in json.loads(args.text)
    )
    send, _ = talk(args.socket)
    env = [f"ATERM_DAEMON_SOCKET={args.socket}"]
    reply = send({"type": "spawn", "session": args.seat, "role": ROLE, "identity": "Opens", "argv": ["/bin/sh", "-c", f"{opens}; while :; do sleep 60; done"], "env": env, "cwd": "/", "rows": 24, "cols": 80})
    if reply.get("type") != "spawned":
        raise SystemExit(f"spawn refused: {reply}")
    print(f"opens seat {reply.get('session')} running as pid {reply.get('pid')}")
    return 0


def features(args: argparse.Namespace) -> int:
    """Print the features this daemon's welcome lists, one JSON array, as a client would see them."""
    _, welcome = talk(args.socket)
    print(json.dumps(welcome.get("features") or []))
    return 0


def landed(socket_dir: Path, seat: str, digest: str) -> Path | None:
    """The file the daemon wrote for this seat whose bytes hash to digest, if any."""
    for path in sorted(socket_dir.glob(f"images/{seat}-*/*")):
        if hashlib.sha256(path.read_bytes()).hexdigest() == digest:
            return path
    return None


def expect_image(args: argparse.Namespace) -> int:
    """Wait for the image to land and its path to reach the seat. Exit 1 names what is missing."""
    digest = hashlib.sha256(Path(args.png).read_bytes()).hexdigest()
    socket_dir = Path(args.socket).parent
    log = Path(args.log)
    deadline = time.monotonic() + args.timeout
    file = None
    typed = ""
    while time.monotonic() < deadline:
        file = file or landed(socket_dir, args.seat, digest)
        typed = log.read_text(errors="replace") if log.exists() else ""
        if file and str(file) in typed:
            print(f"ok: {file} hashes to {digest[:12]} and its path reached the seat")
            return 0
        time.sleep(0.5)
    print(f"missing: file landed={bool(file)}, path typed into the seat={bool(file) and str(file) in typed}", file=sys.stderr)
    return 1


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="verb", required=True)
    verbs = (("start", start, ["log"]), ("reply", reply_seat, ["text"]), ("say", say_seat, ["text"]), ("upload", upload, ["png"]), ("expect-image", expect_image, ["png", "log"]), ("menu", menu_seat, ["text", "log"]), ("cards", cards_seat, ["text", "bin"]), ("opens", opens_seat, ["text", "bin"]), ("widget", widget, ["log", "count"]))
    for name, fn, extra in verbs:
        verb = sub.add_parser(name)
        verb.add_argument("socket")
        verb.add_argument("seat")
        for arg in extra:
            verb.add_argument(arg)
        if name == "expect-image":
            verb.add_argument("--timeout", type=float, default=30)
        if name == "start":
            verb.add_argument("--transcript", action="store_true", help="run as a claude seat with a transcript that `say` appends to")
        verb.set_defaults(fn=fn)
    verb = sub.add_parser("features")
    verb.add_argument("socket")
    verb.set_defaults(fn=features)
    args = parser.parse_args()
    return args.fn(args)


if __name__ == "__main__":
    sys.exit(main())
