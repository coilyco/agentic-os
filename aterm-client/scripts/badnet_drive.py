# /// script
# requires-python = ">=3.12"
# dependencies = ["playwright==1.59.0"]
# ///
"""Kai's Treehouse journeys, through the real built client and a real daemon, on a bad link.

It starts a throwaway daemon (its own socket, state, home and port, tailnet off) serving
aterm-client/dist, three fixture seats on it, and `badnet_link.py` between the browser
and the daemon. Each condition runs the journeys at a desktop and an Android width and
records what a person would feel. Results land in aterm-client/badnet-out/.
Reference: tooling-aterm-client, references/bad-network.md.
"""

from __future__ import annotations

import argparse
import base64
import contextlib
import json
import os
import re
import shutil
import socket
import subprocess
import sys
import tempfile
import time
import uuid
from dataclasses import asdict, dataclass, field
from pathlib import Path

from badnet_link import CONDITIONS, Condition, Link
from playwright.sync_api import Page, sync_playwright

HERE = Path(__file__).resolve().parent
CLIENT = HERE.parent
ROOT = CLIENT.parent
OUT = CLIENT / "badnet-out"

PNG = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8DwHwAFBQIAX8jx0gAAAABJRU5ErkJggg==")
VIEWPORTS = {
    "desktop": {"viewport": {"width": 1280, "height": 800}},
    "android": {"viewport": {"width": 412, "height": 915}, "is_mobile": True, "has_touch": True, "device_scale_factor": 2.625},
}
# A drop, then the link back as it was. `switch` strands every open connection silently.
DROPS = {"outage-10": 10, "outage-30": 30, "outage-60": 60, "switch": 0, "switch-reset": 0}
# Same LAN, clean link: the phone stops reading for a few seconds (Wi-Fi power save, a
# screen-off moment) while a busy seat streams to it (COI-3981).
STALLS = {"lan-stall-3": 3, "lan-stall-6": 6, "lan-stall-12": 12}
QUIET_LINE_S = 30
# A working seat redraws constantly. Bytes a second the Busy seat prints.
BUSY_BPS = 100_000
# A clean link left alone, watched for any moment the page reads as not connected.
SOAKS = {"lan-soak": 360}
# The attached host on a clean link, and a second host that discovery lists behind a bad
# one, as the Mac lists kai-server over a relay (COI-3981). The soak runs on top.
SECOND = {
    "two-hosts-slow": Condition("two-hosts-slow", latency_ms=1500, jitter_ms=500),
    "two-hosts-lossy": Condition("two-hosts-lossy", latency_ms=300, jitter_ms=100, loss=0.15),
    "two-hosts-dead": Condition("two-hosts-dead"),
}
BROKEN = r"/reconnecting|stopped answering|not answering|is unreachable/i"
FALSE_UNSENT = "Not in the transcript yet"
# Reported bugs the harness reproduces: red until fixed, never failing a clean run.
# COI-3964 (image-only send read as unsent) held once #544 landed.
KNOWN: dict[str, str] = {}


def free_port() -> int:
    with socket.socket() as probe:
        probe.bind(("127.0.0.1", 0))
        return probe.getsockname()[1]


@dataclass
class SeatSpec:
    session: str
    identity: str
    conversation: str = field(default_factory=lambda: str(uuid.uuid4()))


SEATS = [SeatSpec("badnet-alpha", "Alpha"), SeatSpec("badnet-beta", "Beta"), SeatSpec("badnet-cards", "Cards")]
BUSY = SeatSpec("badnet-busy", "Busy")


class Rig:
    """The throwaway daemon and its seats. Never the default socket, never the tailnet."""

    # Extra seats that sit idle, so a roster's size can be measured at scale (COI-4030).
    idle_seats = 0

    def __init__(self, aterm: Path, dist: Path):
        # A unix socket path is capped near 104 bytes, so this lives under /tmp.
        self.dir = Path(tempfile.mkdtemp(prefix="badnet-", dir="/tmp"))
        self.sock = self.dir / "d.sock"
        self.port = free_port()
        self.claude = self.dir / "claude"
        env = {k: v for k, v in os.environ.items() if k in ("PATH", "TERM", "LANG", "TMPDIR", "USER", "LOGNAME", "SHELL")}
        env.update(HOME=str(self.dir / "home"), ATERM_STATE_DIR=str(self.dir / "state"), TERM="xterm-256color")
        (self.dir / "home").mkdir()
        self.env = env
        self.aterm = aterm
        self.log = (self.dir / "daemon.log").open("w")
        self.proc = subprocess.Popen(
            [str(aterm), "daemon", "--socket", str(self.sock), "--websocket", f"127.0.0.1:{self.port}", "--tailnet-port", "",
             "--idle", "0", "--client-dir", str(dist), "--treehouse-config-dir", "off", "--end-sessions"],
            env=env, stdout=self.log, stderr=subprocess.STDOUT, start_new_session=True,
        )
        for _ in range(100):
            if self.sock.exists():
                break
            time.sleep(0.1)
        else:
            raise SystemExit(f"the test daemon never opened its socket, see {self.dir}/daemon.log")

    def frames(self, *frames: dict) -> list[dict]:
        replies = []
        with socket.socket(socket.AF_UNIX) as conn:
            conn.settimeout(15)
            conn.connect(str(self.sock))
            stream = conn.makefile("rw", buffering=1)
            for frame in ({"type": "hello", "format": "aterm.daemon.v1", "version": "badnet"}, *frames):
                stream.write(json.dumps(frame) + "\n")
                while True:
                    reply = json.loads(stream.readline())
                    if frame["type"] == "hello" or reply.get("id") == frame.get("id") or reply.get("type") == "error":
                        break
                if frame["type"] != "hello":
                    replies.append(reply)
        return replies

    def received(self, seat: SeatSpec) -> list[dict]:
        path = self.dir / f"{seat.session}.received"
        return [json.loads(line) for line in path.read_text().splitlines()] if path.exists() else []

    def picks(self) -> list[str]:
        path = self.dir / "picks.log"
        return path.read_text().split() if path.exists() else []

    def spawn(self, busy: bool = False) -> None:
        seat_env = [f"{k}={v}" for k, v in self.env.items()] + [
            f"ATERM_DAEMON_SOCKET={self.sock}", f"CLAUDE_CONFIG_DIR={self.claude}",
            f"PATH={self.aterm.parent}:{self.env.get('PATH', '')}",
        ]
        for seat in [*SEATS, *([BUSY] if busy else [])]:
            if seat is BUSY:
                chunk = BUSY_BPS // 20
                script = f'printf \'Busy seat\\r\\nTry "\\r\\n\'; while :; do head -c {chunk * 3 // 4} /dev/urandom | base64 | tr -d "\\n" | fold -w 90; sleep 0.05; done'
                argv = ["/bin/sh", "-c", script]
            elif seat.identity == "Cards":
                script = f'printf \'Try "\\r\\n\'; while :; do p=$(aterm ask --header Badnet "Pick one" red green blue) && echo "$p" >> {self.dir}/picks.log && echo "picked $p"; sleep 1; done'
                argv = ["/bin/sh", "-c", script]
            else:
                transcript = self.claude / "projects" / "badnet" / f"{seat.conversation}.jsonl"
                self.seed(transcript, seat)
                argv = [sys.executable, str(HERE / "badnet_seat.py"), str(transcript), str(self.dir / f"{seat.session}.received"),
                        seat.identity, "--session-id", seat.conversation]
            [reply] = self.frames({"type": "spawn", "id": seat.session, "session": seat.session, "role": "badnet", "identity": seat.identity,
                                   "seat": "claude", "argv": argv, "cwd": str(self.dir), "rows": 30, "cols": 100, "env": seat_env})
            if reply.get("type") != "spawned":
                raise SystemExit(f"spawning {seat.session} failed: {reply}")
        # An idle seat draws nothing, as an idle claude does, so only the roster grows.
        for n in range(self.idle_seats):
            name = f"badnet-idle-{n + 1}"
            [reply] = self.frames({"type": "spawn", "id": name, "session": name, "role": "badnet", "identity": f"Idle {n + 1}",
                                   "seat": "claude", "argv": ["/bin/sh", "-c", 'printf \'Try "\\r\\n\'; exec sleep 100000'],
                                   "cwd": str(self.dir), "rows": 30, "cols": 100, "env": seat_env})
            if reply.get("type") != "spawned":
                raise SystemExit(f"spawning {name} failed: {reply}")
        # Idle seats spawned together cross the daemon's 30s quiet line together (#574),
        # one delta naming all of them. Wait it out so no journey is charged for it.
        if self.idle_seats:
            time.sleep(QUIET_LINE_S + 2)

    @staticmethod
    def seed(path: Path, seat: SeatSpec) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        stamp = time.strftime("%Y-%m-%dT%H:%M:%S.000Z", time.gmtime(time.time() - 600))
        first = str(uuid.uuid4())
        lines = [
            {"type": "user", "uuid": first, "parentUuid": "", "timestamp": stamp, "message": {"role": "user", "content": "Where were we?"}},
            {"type": "assistant", "uuid": str(uuid.uuid4()), "parentUuid": first, "timestamp": stamp, "message": {
                "id": "msg_seed", "role": "assistant", "model": "claude-fixture", "stop_reason": "end_turn",
                "content": [{"type": "text", "text": f"Seeded reply from {seat.identity}."}]}},
        ]
        path.write_text("".join(json.dumps(line) + "\n" for line in lines))

    def stop(self) -> None:
        try:
            idle = [f"badnet-idle-{n + 1}" for n in range(self.idle_seats)]
            self.frames(*({"type": "close", "id": name, "target": name, "force": True} for name in [*(s.session for s in [*SEATS, BUSY]), *idle]))
        except OSError:
            pass
        self.proc.terminate()
        try:
            self.proc.wait(10)
        except subprocess.TimeoutExpired:
            self.proc.kill()
        self.log.close()


@dataclass
class Result:
    viewport: str
    condition: str
    journey: str
    ok: bool
    seconds: float | None = None
    detail: dict = field(default_factory=dict)


class Wire:
    """Websocket frames the page received, by type, from Chromium's own view of the socket,
    and a timeline of requests, sockets and frames, so a slow journey shows its round trips."""

    def __init__(self, page: Page):
        self.frames: dict[str, list[int]] = {}
        # Each socket's open and close, in seconds since the page opened.
        self.sockets: list[str] = []
        self.timeline: list[tuple[float, str]] = []
        self.t0 = time.monotonic()
        page.on("websocket", self._socket)
        page.on("request", lambda r: self.note(f"GET {r.url.split('/', 3)[-1][:60]}"))
        page.on("requestfinished", lambda r: self.note(f"got {r.url.split('/', 3)[-1][:60]}"))

    def note(self, what: str) -> None:
        self.timeline.append((time.monotonic(), what))

    def timeline_since(self, start: float) -> list[str]:
        return [f"{at - start:6.2f}s {what}" for at, what in self.timeline if at >= start]

    def _socket(self, ws) -> None:
        self.count = opened = getattr(self, "count", 0) + 1
        self.sockets.append(f"{time.monotonic() - self.t0:.1f}s open #{opened}")
        self.note(f"#{opened} open {ws.url.split('?')[0]}")
        ws.on("close", lambda _: self.sockets.append(f"{time.monotonic() - self.t0:.1f}s close #{opened}"))
        ws.on("socketerror", lambda err: self.sockets.append(f"{time.monotonic() - self.t0:.1f}s error #{opened} {err}"))

        def kind_of(payload) -> str:
            try:
                return json.loads(payload).get("type", "?") if isinstance(payload, str) else "binary"
            except ValueError:
                return "?"

        def received(payload):
            kind = kind_of(payload)
            self.note(f"#{opened} <- {kind}")
            self.frames.setdefault(kind, []).append(len(payload))

        ws.on("framereceived", received)
        ws.on("framesent", lambda payload: self.note(f"#{opened} -> {kind_of(payload)}"))

    def mark(self) -> dict[str, tuple[int, int]]:
        return {k: (len(v), sum(v)) for k, v in self.frames.items()}

    def since(self, mark: dict[str, tuple[int, int]]) -> dict[str, dict[str, int]]:
        out = {}
        for kind, sizes in self.frames.items():
            n0, b0 = mark.get(kind, (0, 0))
            if len(sizes) > n0:
                out[kind] = {"frames": len(sizes) - n0, "bytes": sum(sizes) - b0}
        return out


class Journeys:
    def __init__(self, page: Page, rig: Rig, link: Link, url: str, viewport: str, condition: str, budget: float):
        self.page, self.rig, self.link, self.url = page, rig, link, url
        self.viewport, self.condition, self.budget = viewport, condition, budget
        self.phone = viewport != "desktop"
        self.wire = Wire(page)
        self.results: list[Result] = []
        # Each time a sent message's entry read as not taken: "unsent" or "queued".
        self.states: list[str] = []
        page.expose_function("badnetSendState", lambda state: self.states.append(state))

    def record(self, journey: str, ok: bool, seconds: float | None, mark, bytes0, **detail) -> Result:
        counters = self.link.snapshot()
        detail.update(wire=self.wire.since(mark), link_down_bytes=counters.down - bytes0[0], link_up_bytes=counters.up - bytes0[1])
        if journey in KNOWN:
            detail["known"] = KNOWN[journey]
        result = Result(self.viewport, self.condition, journey, ok, None if seconds is None else round(seconds, 2), detail)
        self.results.append(result)
        print(f"  {self.viewport:8} {self.condition:13} {journey:22} {'ok ' if ok else 'BAD'} {result.seconds}s {json.dumps({k: v for k, v in detail.items() if k not in ('wire', 'timeline')})}", flush=True)
        return result

    def begin(self):
        c = self.link.snapshot()
        return self.wire.mark(), (c.down, c.up), time.monotonic()

    def connected(self) -> bool:
        """The page reads as connected: no reconnect words outside the transcript, and a composer
        that takes input. The transcript's own stale badge is `fresh`."""
        return self.page.evaluate(
            f"""() => {{
              const text = document.body.innerText.replace(document.querySelector('.transcript')?.innerText ?? '', '');
              const field = document.querySelector('#composer-input');
              return !{BROKEN}.test(text) && !!field && !field.disabled && !field.readOnly;
            }}"""
        )

    def fresh(self) -> bool:
        return self.page.locator('.transcript[data-phase="stale"]').count() == 0

    def usable(self) -> bool:
        return self.connected() and self.fresh()

    def wait(self, check, timeout: float) -> float | None:
        start = time.monotonic()
        while time.monotonic() - start < timeout:
            # A page mid-navigation throws, and the next poll asks again.
            with contextlib.suppress(Exception):
                if check():
                    return time.monotonic() - start
            time.sleep(0.25)
        return None

    def text(self) -> str:
        return self.page.evaluate("() => document.body.innerText")

    def showing(self, name: str) -> bool:
        """The seat's own words are on screen, in its transcript or its terminal, whichever view it keeps."""
        return self.page.evaluate(
            """(name) => [...document.querySelectorAll('.transcript, .xterm-rows')].some((el) => el.offsetParent !== null &&
                 (el.innerText.includes(`Seeded reply from ${name}.`) || el.innerText.includes(`${name} seat`)))""",
            name,
        )

    def seat_entry(self, name: str):
        page = self.page
        return page.get_by_role("tab", name=name).or_(page.get_by_role("region", name="Seats", exact=True).get_by_role("button", name=name)).first

    def switch_to(self, name: str) -> None:
        if self.phone:
            menu = self.page.get_by_role("button", name="Seats, starting a seat, hosts and settings")
            if menu.count():
                menu.click(timeout=self.budget * 1000)
        self.seat_entry(name).click(timeout=self.budget * 1000)

    def watch_false_unsent(self) -> None:
        """Counts every moment a sent message reads as not taken, however briefly."""
        self.page.evaluate(
            """() => {
              if (window.__badnetWatch) return;
              window.__badnetWatch = new MutationObserver(() => {
                for (const row of document.querySelectorAll('[data-row^="sending-"]')) {
                  const state = row.dataset.state;
                  if (state === "pending" || (row.dataset.badnetSeen || "").includes(state)) continue;
                  row.dataset.badnetSeen = (row.dataset.badnetSeen || "") + state;
                  window.badnetSendState(state);
                }
              });
              window.__badnetWatch.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ["data-state"] });
            }"""
        )

    # The journeys.

    def open_seat(self) -> bool:
        mark, b0, t0 = self.begin()
        try:
            self.page.goto(self.url, timeout=self.budget * 1000, wait_until="commit")
            host = self.page.get_by_role("tab", name="this Mac")
            if self.wait(lambda: host.count() > 0 or self.seat_entry("Alpha").count() > 0, self.budget) is None:
                return self.record("open-seat", False, None, mark, b0, why="no host tab or seat in the budget", timeline=self.wire.timeline_since(t0)).ok
            self.wire.note("page: host tab or seat listed")
            if host.count() and not self.seat_entry("Alpha").is_visible():
                host.click(timeout=self.budget * 1000)
                self.wire.note("page: host tab clicked")
            self.seat_entry("Alpha").click(timeout=self.budget * 1000)
            self.wire.note("page: seat clicked")
            took = self.wait(lambda: "Alpha seat" in self.page.locator(".xterm-rows").first.inner_text(timeout=1000), self.budget)
            self.wire.note("page: seat text shown")
            usable = self.wait(self.usable, self.budget)
            self.wire.note("page: usable")
        except Exception as err:  # noqa: BLE001 - a journey that throws is a result, not a crash
            return self.record("open-seat", False, None, mark, b0, why=str(err).splitlines()[0], timeline=self.wire.timeline_since(t0)).ok
        elapsed = time.monotonic() - t0
        self.watch_false_unsent()
        # The seconds above step by the 0.25s poll and swell with host load, so a clean
        # link is compared on the first output frame, with the load beside it.
        output = next((at - t0 for at, what in self.wire.timeline if at >= t0 and what.endswith("<- output")), None)
        detail = dict(first_output_s=None if output is None else round(output, 2), load_1m=round(os.getloadavg()[0], 1))
        return self.record("open-seat", took is not None and usable is not None, elapsed, mark, b0, seat_text=took is not None, usable=usable is not None, timeline=self.wire.timeline_since(t0), **detail).ok

    def read_transcript(self) -> None:
        mark, b0, t0 = self.begin()
        try:
            if not self.phone:
                # View is in the seat sidebar, opened and shut for the pick (COI-4088).
                self.page.locator("#side-toggle").click(timeout=self.budget * 1000)
                self.page.get_by_role("button", name=re.compile("^View: ")).click(timeout=self.budget * 1000)
                self.page.get_by_role("menu", name="View").get_by_role("menuitemradio", name=re.compile(r"^Focus\b")).click(timeout=self.budget * 1000)
                self.page.locator("#side-toggle").click(timeout=self.budget * 1000)
            took = self.wait(lambda: "Seeded reply from Alpha." in self.page.locator(".transcript").inner_text(timeout=1000), self.budget)
        except Exception as err:  # noqa: BLE001
            self.record("read-transcript", False, None, mark, b0, why=str(err).splitlines()[0])
            return
        self.record("read-transcript", took is not None, None if took is None else time.monotonic() - t0, mark, b0)

    def send(self, journey: str, words: str, image: bool = False, settle: float | None = None) -> None:
        """Sends from the composer and follows the message to the seat and back."""
        seat = SEATS[0]
        before = len(self.rig.received(seat))
        states0 = len(self.states)
        mark, b0, t0 = self.begin()
        try:
            if image:
                self.page.locator('form.composer input[type="file"]').set_input_files({"name": "shot.png", "mimeType": "image/png", "buffer": PNG})
                self.page.get_by_role("button", name="Remove image 1").wait_for(timeout=self.budget * 1000)
            self.page.locator("#composer-input").fill(words, timeout=self.budget * 1000)
            self.page.locator("form.composer button.primary").click(timeout=self.budget * 1000)
        except Exception as err:  # noqa: BLE001
            self.record(journey, False, None, mark, b0, why=str(err).splitlines()[0])
            return
        window = settle or max(45.0, self.budget)
        needle = words or "[Image #"

        def arrived() -> bool:
            return any(needle in r["text"] for r in self.rig.received(seat)[before:])

        def settled() -> bool:
            return self.page.locator('[data-row^="sending-"]').count() == 0

        got = self.wait(arrived, window)
        settled_at = self.wait(settled, max(1.0, window - (got or window)) + 2) if got is not None else None
        # Past the client's 30 s mark, so a late settle still shows what it said.
        if got is not None and settled_at is None:
            self.wait(settled, 35)
        taken = [r for r in self.rig.received(seat)[before:] if needle in r["text"]]
        draft = self.page.locator("#composer-input").input_value() if self.page.locator("#composer-input").count() else ""
        shown = self.text()
        self.record(
            journey, got is not None and len(taken) == 1 and "unsent" not in self.states[states0:] and FALSE_UNSENT not in shown, got, mark, b0,
            seat_received=len(taken), duplicated=len(taken) > 1, lost=got is None,
            settled_seconds=None if settled_at is None or got is None else round(got + settled_at, 2),
            false_states=self.states[states0:], unsent_now=FALSE_UNSENT in shown,
            not_sent_notice="Not sent" in shown, draft_kept=bool(draft) and words in draft,
        )

    def answer_card(self) -> None:
        mark, b0, t0 = self.begin()
        picks0 = len(self.rig.picks())
        try:
            self.switch_to("Cards")
            card = self.page.locator("section.card")
            card.wait_for(timeout=self.budget * 1000)
            shown = time.monotonic() - t0
            t1 = time.monotonic()
            card.get_by_role("button", name="green").first.click(timeout=self.budget * 1000)
        except Exception as err:  # noqa: BLE001
            self.record("answer-card", False, None, mark, b0, why=str(err).splitlines()[0])
            return
        got = self.wait(lambda: len(self.rig.picks()) > picks0, max(45.0, self.budget))
        picks = self.rig.picks()[picks0:]
        self.record("answer-card", got is not None and picks.count("green") == 1, got, mark, b0,
                    card_shown_seconds=round(shown, 2), picks=picks, lost=got is None, duplicated=picks.count("green") > 1, since_click=round(time.monotonic() - t1, 2))

    def page_seats(self) -> None:
        for name in ("Beta", "Alpha"):
            mark, b0, _ = self.begin()
            try:
                self.switch_to(name)
                took = self.wait(lambda seat=name: self.showing(seat), self.budget)
            except Exception as err:  # noqa: BLE001
                self.record(f"page-to-{name.lower()}", False, None, mark, b0, why=str(err).splitlines()[0])
                continue
            self.record(f"page-to-{name.lower()}", took is not None, took, mark, b0)

    def drop_and_recover(self, kind: str, seconds: int, cap: float) -> None:
        """The link goes, a message is tried meanwhile, the link comes back, and nothing is touched."""
        mark, b0, _ = self.begin()
        sockets0 = len(self.wire.sockets)
        self.wire.sockets.append(f"{time.monotonic() - self.wire.t0:.1f}s link {kind} starts")
        dropped = time.monotonic()
        if kind.startswith("switch"):
            self.link.switch(reset=kind == "switch-reset")
        else:
            self.link.drop()
        time.sleep(2)
        words = f"typed during the drop {uuid.uuid4().hex[:6]}"
        before = len(self.rig.received(SEATS[0]))
        # A disabled Send is an answer too.
        with contextlib.suppress(Exception):
            self.page.locator("#composer-input").fill(words, timeout=5000)
            self.page.locator("form.composer button.primary").click(timeout=5000)
        time.sleep(1)
        during = self.text()
        # A switch has no end: the old path is gone at once, a new one up in seconds.
        until = dropped + (seconds if seconds else 40)
        noticed = self.wait(lambda: not self.usable(), max(0.0, until - time.monotonic()))
        noticed = None if noticed is None else round(time.monotonic() - dropped, 2)
        time.sleep(max(0.0, until - time.monotonic()))
        if not kind.startswith("switch"):
            self.link.restore()
            self.wire.sockets.append(f"{time.monotonic() - self.wire.t0:.1f}s link back")
        up = time.monotonic()
        back = self.wait(self.usable, cap)
        connected_at = self.wait(self.connected, 0.5)
        reloaded, stuck = None, None
        if back is None:
            self.page.screenshot(path=str(OUT / f"stuck-{self.viewport}-{self.condition}.png"))
            stuck = [line for line in self.text().splitlines() if line.strip()][-12:]
            t = time.monotonic()
            self.page.reload(timeout=60000)
            self.switch_to("Alpha")
            reloaded = self.wait(self.usable, 60)
            reloaded = None if reloaded is None else round(time.monotonic() - t, 2)
            self.watch_false_unsent()
        # Held bytes land at the sender's next retransmit, seconds after the link is back.
        looked = time.monotonic() - up
        arrived = self.wait(lambda: any(words in r["text"] for r in self.rig.received(SEATS[0])[before:]), 45)
        taken = [r for r in self.rig.received(SEATS[0])[before:] if words in r["text"]]
        draft = self.page.locator("#composer-input").input_value() if self.page.locator("#composer-input").count() else ""
        self.record(
            f"recover-{kind}", back is not None, back, mark, b0,
            outage_seconds=seconds, broken_shown_after=noticed,
            needs_hand_reload=back is None, usable_after_reload=reloaded, stuck_screen=stuck,
            sockets=self.wire.sockets[sockets0:],
            send_during_drop={"seat_received": len(taken), "arrived_after_back": None if arrived is None else round(looked + arrived, 1), "not_sent_notice": "Not sent" in during, "draft_kept": words in draft,
                              "silently_lost": not taken and words not in draft and "Not sent" not in during},
            connected_now=connected_at is not None, transcript_stale_now=not self.fresh() if back is None else False,
        )


def stall_journey(j: "Journeys", seconds: int, cap: float) -> None:
    """Busy seat on screen, then the phone stops reading for `seconds`, then reads again."""
    mark, b0, _ = j.begin()
    sockets0, closes0 = len(j.wire.sockets), len(j.link.closes)
    try:
        j.switch_to("Busy")
    except Exception as err:  # noqa: BLE001 - a journey that throws is a result
        j.record(f"stall-{seconds}", False, None, mark, b0, why=str(err).splitlines()[0])
        return
    time.sleep(3)
    began = time.monotonic()
    j.wire.sockets.append(f"{began - j.wire.t0:.1f}s phone stops reading")
    j.link.stall()
    time.sleep(seconds)
    j.link.restore()
    up = time.monotonic()
    j.wire.sockets.append(f"{up - j.wire.t0:.1f}s phone reads again")
    broken = j.wait(lambda: not j.connected(), 6)
    back = j.wait(j.connected, cap)
    time.sleep(2)
    closes = [(round(at - began, 1), who) for at, who in j.link.closes[closes0:]]
    j.record(
        f"stall-{seconds}", broken is None and not any(who.startswith("daemon") for _, who in closes), back, mark, b0,
        stall_seconds=seconds, busy_bps=BUSY_BPS, closed=closes,
        daemon_closed=any(who.startswith("daemon") for _, who in closes),
        disconnect_shown=broken is not None, connected_again=None if back is None else round(time.monotonic() - up - 2, 1),
        sockets=j.wire.sockets[sockets0:],
    )


def soak_journey(j: "Journeys", seconds: int) -> None:
    """Nothing touched for `seconds`: every flip away from connected, with its time."""
    mark, b0, t0 = j.begin()
    sockets0, closes0 = len(j.wire.sockets), len(j.link.closes)
    flips, last, since = [], True, t0
    while time.monotonic() - t0 < seconds:
        now = j.connected() and j.fresh()
        if now != last:
            at = time.monotonic() - t0
            if not now:
                since = at
                flips.append({"at": round(at, 1), "screen": [ln for ln in j.text().splitlines() if ln.strip()][-4:]})
            else:
                flips[-1]["lasted"] = round(at - since, 1)
            last = now
        time.sleep(0.25)
    j.record(
        f"soak-{seconds}", not flips, None, mark, b0, flips=flips, closed=[(round(a - t0, 1), w) for a, w in j.link.closes[closes0:]],
        sockets=j.wire.sockets[sockets0:],
    )


def tls_context(directory: Path):
    """A throwaway certificate for localhost, so the second host can be dialled as wss."""
    import ssl

    key, cert = directory / "key.pem", directory / "cert.pem"
    subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=localhost",
                    "-addext", "subjectAltName=DNS:localhost", "-keyout", str(key), "-out", str(cert)], check=True, capture_output=True)
    context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
    context.load_cert_chain(cert, key)
    return context


def save_second_host(page: Page, second_port: int) -> None:
    """The second host as a host saved on this device, so the client probes it and asks
    it for `hosts` every minute, as it does Kai's other machine."""
    saved = json.dumps([{"label": "second", "address": f"wss://localhost:{second_port}/"}])
    page.add_init_script(f"localStorage.setItem('aterm.hosts.v1', {json.dumps(saved)})")


def run(aterm: Path, dist: Path, conditions: list[str], viewports: list[str], cap: float, headed: bool) -> list[Result]:
    results: list[Result] = []
    with sync_playwright() as pw:
        browser = pw.chromium.launch(headless=not headed)
        for name in conditions:
            for viewport in viewports:
                rig = Rig(aterm, dist)
                link = Link(rig.port)
                second = second_link = None
                try:
                    rig.spawn(busy=name in STALLS)
                    port = link.start()
                    condition = CONDITIONS.get(name, Condition(name))
                    budget = 30 + 30 * (condition.latency_ms / 300) + 200 * condition.loss
                    link.set(condition)
                    context = browser.new_context(**VIEWPORTS[viewport], ignore_https_errors=name in SECOND)
                    page = context.new_page()
                    if name in SECOND:
                        second = Rig(aterm, dist)
                        second.spawn()
                        second_link = Link(second.port, tls=tls_context(second.dir))
                        second_link.start()
                        if name == "two-hosts-dead":
                            second_link.drop()
                        else:
                            second_link.set(SECOND[name])
                        save_second_host(page, second_link.port)
                    j = Journeys(page, rig, link, f"http://127.0.0.1:{port}/", viewport, name, budget)
                    if j.open_seat():
                        j.read_transcript()
                        if name in DROPS:
                            j.drop_and_recover(name, DROPS[name], cap)
                        if name in SOAKS or name in SECOND:
                            soak_journey(j, SOAKS.get(name, 360))
                        if name in STALLS:
                            stall_journey(j, STALLS[name], cap)
                            j.switch_to("Alpha")
                        j.send("send-text", f"hello from outside {uuid.uuid4().hex[:6]}")
                        j.send("send-image-and-words", f"look at this {uuid.uuid4().hex[:6]}", image=True)
                        j.send("send-image-only", "", image=True)
                        j.answer_card()
                        j.page_seats()
                    page.screenshot(path=str(OUT / f"{viewport}-{name}.png"))
                    results.extend(j.results)
                    context.close()
                finally:
                    link.stop()
                    rig.stop()
                    if second_link:
                        second_link.stop()
                    if second:
                        second.stop()
                        shutil.rmtree(second.dir, ignore_errors=True)
                    shutil.copy(rig.dir / "daemon.log", OUT / f"daemon-{viewport}-{name}.log")
                    shutil.rmtree(rig.dir, ignore_errors=True)
        browser.close()
    return results


def main() -> int:
    parser = argparse.ArgumentParser(description=(__doc__ or "").split("\n\n")[0])
    every = [*CONDITIONS, *DROPS, *STALLS, *SOAKS, *SECOND]
    parser.add_argument("--conditions", default=",".join(every), help="comma separated, from: " + ", ".join(every))
    parser.add_argument("--viewports", default="desktop,android")
    parser.add_argument("--cap", type=float, default=150, help="seconds to wait for recovery with no touch before reloading by hand")
    parser.add_argument("--aterm", help="an aterm binary, else one is built from aterm/")
    parser.add_argument("--headed", action="store_true")
    parser.add_argument("--idle-seats", type=int, default=0, help="extra idle seats, to measure a large roster (COI-4030)")
    args = parser.parse_args()
    Rig.idle_seats = args.idle_seats
    dist = CLIENT / "dist"
    if not (dist / "index.html").exists():
        sys.exit("no built client at aterm-client/dist, run just aterm-client-build")
    OUT.mkdir(exist_ok=True)
    aterm = Path(args.aterm) if args.aterm else OUT / "bin" / "aterm"
    if not args.aterm:
        subprocess.run(["go", "build", "-C", str(ROOT / "aterm"), "-o", str(aterm), "."], check=True)
    known = {*CONDITIONS, *DROPS, *STALLS, *SOAKS, *SECOND}
    conditions = [c for c in args.conditions.split(",") if c]
    if unknown := [c for c in conditions if c not in known]:
        sys.exit(f"unknown conditions: {unknown}")
    results = run(aterm, dist, conditions, args.viewports.split(","), args.cap, args.headed)
    stamp = time.strftime("%Y%m%dT%H%M%S")
    (OUT / f"results-{stamp}.json").write_text(json.dumps([asdict(r) for r in results], indent=1))
    (OUT / "results-latest.json").write_text(json.dumps([asdict(r) for r in results], indent=1))
    bad = [r for r in results if not r.ok]
    print(f"\n{len(results) - len(bad)} of {len(results)} journey runs held. Results: {OUT / 'results-latest.json'}")
    for r in results:
        if r.ok and r.journey in KNOWN:
            print(f"{r.journey} held on {r.viewport} {r.condition}, which {KNOWN[r.journey]} said it would not: check that record")
    clean_bad = [r for r in bad if r.condition == "clean" and r.journey not in KNOWN]
    for r in clean_bad:
        print(f"clean link failed {r.viewport} {r.journey}: {r.detail}")
    return 1 if clean_bad else 0


if __name__ == "__main__":
    sys.exit(main())
