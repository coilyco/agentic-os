"""A loopback TCP relay that makes the link between a browser and a daemon bad on purpose.

macOS shapes traffic only as root (dnctl and pfctl), so the bad link lives here, in
userspace, between the client and a test daemon. It models what a phone outdoors sees
from TCP's side, not packets: delay and jitter per write, a loss as the retransmit wait
it costs, an outage that holds data until the next retransmit after the link returns,
and a network switch that leaves every open connection silent forever.
Reference: tooling-aterm-client, references/bad-network.md.
"""

from __future__ import annotations

import asyncio
import random
import threading
import time
from dataclasses import dataclass, field

# Linux's floor. A loss on a quiet interactive flow has no duplicate acks behind it, so
# the sender waits out a timer rather than fast-retransmitting.
MIN_TIMER_S = 0.2
MAX_TIMER_S = 60.0
SEGMENT = 1400
# How long a switch leaves no network at all before the new one carries traffic.
SWITCH_GAP_S = 3.0


@dataclass
class Condition:
    """One link's shape. Zero everything is a clean link."""

    name: str = "clean"
    latency_ms: float = 0.0
    jitter_ms: float = 0.0
    loss: float = 0.0

    def rtt_s(self) -> float:
        return 2 * self.latency_ms / 1000


def loss_delay(condition: Condition, size: int, rng: random.Random) -> float:
    """Seconds a write waits for retransmits: each of its segments may be lost, and a lost
    retransmit doubles the timer, as TCP's backoff does."""
    if condition.loss <= 0:
        return 0.0
    segments = max(1, -(-size // SEGMENT))
    if rng.random() >= 1 - (1 - condition.loss) ** segments:
        return 0.0
    timer = max(MIN_TIMER_S, condition.rtt_s() + 4 * condition.jitter_ms / 1000)
    wait = 0.0
    while True:
        wait += timer
        if rng.random() >= condition.loss:
            return wait
        timer = min(timer * 2, MAX_TIMER_S)


def next_retransmit(since: float, until: float, first: float = MIN_TIMER_S) -> float:
    """The first retransmit at or after `until` for data first sent at `since`, with the
    timer doubling from `first`. Data held through an outage arrives then, not at once."""
    at, timer = since, first
    while at < until:
        at += timer
        timer = min(timer * 2, MAX_TIMER_S)
    return at


@dataclass
class Counters:
    up: int = 0
    down: int = 0
    connections: int = 0
    stranded: int = 0


@dataclass(eq=False)
class _Pipe:
    reader: asyncio.StreamReader
    writer: asyncio.StreamWriter
    opened: float
    side: str = "client"
    stranded: bool = False
    last_due: float = 0.0
    tasks: list[asyncio.Task] = field(default_factory=list)


class Link:
    """The relay. Runs its own event loop on a thread, so a sync driver can steer it."""

    def __init__(self, upstream_port: int, seed: int = 3963, tls=None):
        self.upstream_port = upstream_port
        # An ssl.SSLContext makes this a TLS listener, for a host dialled as wss.
        self.tls = tls
        self.condition = Condition()
        self.rng = random.Random(seed)
        self.counters = Counters()
        self.down_since: float | None = None
        # A stall stops reading as well, so the sender's buffers fill, as a phone's do.
        self.backpressure = False
        # (when, which side ended it): "client" or "daemon", with "reset" for an error.
        self.closes: list[tuple[float, str]] = []
        self.port = 0
        self._pipes: set[_Pipe] = set()
        self._resumed = asyncio.Event()
        self._loop = asyncio.new_event_loop()
        self._ready = threading.Event()
        self._thread = threading.Thread(target=self._run, daemon=True)

    # Steering, from any thread.

    def start(self) -> int:
        self._thread.start()
        self._ready.wait(10)
        return self.port

    def set(self, condition: Condition) -> None:
        self._call(lambda: setattr(self, "condition", condition))

    def drop(self) -> None:
        """No network: nothing moves either way, and no connection learns of it."""
        self._call(self._drop)

    def stall(self) -> None:
        """The phone stops reading, as Wi-Fi power save does: no bytes either way, and
        the far ends' send buffers fill until a writer blocks."""
        self._call(lambda: (setattr(self, "backpressure", True), self._drop()))

    def restore(self) -> None:
        self._call(self._restore)

    def switch(self, reset: bool = False) -> None:
        """A new address: every open connection is left behind, silent, or reset when
        `reset`. New connections work after a short gap."""
        self._call(lambda: self._switch(reset))

    def snapshot(self) -> Counters:
        c = self.counters
        return Counters(c.up, c.down, c.connections, c.stranded)

    def stop(self) -> None:
        asyncio.run_coroutine_threadsafe(self._shutdown(), self._loop).result(10)
        self._loop.call_soon_threadsafe(self._loop.stop)
        self._thread.join(5)

    # The loop.

    def _call(self, fn) -> None:
        done = threading.Event()

        def run():
            fn()
            done.set()

        self._loop.call_soon_threadsafe(run)
        done.wait(5)

    def _run(self) -> None:
        asyncio.set_event_loop(self._loop)
        self._resumed.set()
        self._server = self._loop.run_until_complete(asyncio.start_server(self._accept, "127.0.0.1", 0, ssl=self.tls))
        self.port = self._server.sockets[0].getsockname()[1]
        self._ready.set()
        self._loop.run_forever()

    async def _shutdown(self) -> None:
        self._server.close()
        # Sockets before tasks, since a cancelled task forgets its pipe.
        for pipe in list(self._pipes):
            pipe.writer.transport.abort()
        tasks = [t for t in asyncio.all_tasks() if t is not asyncio.current_task()]
        for task in tasks:
            task.cancel()
        await asyncio.gather(*tasks, return_exceptions=True)

    def _drop(self) -> None:
        if self.down_since is None:
            self.down_since = time.monotonic()
            self._resumed.clear()

    def _restore(self) -> None:
        self.down_since = None
        self.backpressure = False
        self._resumed.set()

    def _switch(self, reset: bool) -> None:
        for pipe in list(self._pipes):
            pipe.stranded = True
            self.counters.stranded += 1
            if reset:
                pipe.writer.transport.abort()
        self._drop()
        self._loop.call_later(SWITCH_GAP_S, self._restore)

    async def _accept(self, reader: asyncio.StreamReader, writer: asyncio.StreamWriter) -> None:
        opened = time.monotonic()
        self.counters.connections += 1
        if self.down_since is not None:
            await self._resumed.wait()
            # A SYN sent into the outage is answered at its next retry: 1s, then doubling.
            await asyncio.sleep(max(0.0, next_retransmit(opened, time.monotonic(), first=1.0) - time.monotonic()))
        try:
            up_reader, up_writer = await asyncio.open_connection("127.0.0.1", self.upstream_port)
        except OSError:
            writer.close()
            return
        client = _Pipe(reader, writer, opened)
        server = _Pipe(up_reader, up_writer, opened, side="daemon")
        self._pipes.update((client, server))
        # Each direction is a queue drained in order, since TCP delivers in order.
        for src, dst, key in ((client, server, "up"), (server, client, "down")):
            queue: asyncio.Queue = asyncio.Queue()
            src.tasks.append(asyncio.ensure_future(self._read(src, queue)))
            src.tasks.append(asyncio.ensure_future(self._deliver(src, dst, queue, key)))

    async def _read(self, src: _Pipe, queue: asyncio.Queue) -> None:
        while True:
            if self.backpressure:
                await self._resumed.wait()
            how = src.side
            try:
                data = await src.reader.read(65536)
            except (ConnectionError, OSError):
                data, how = b"", f"{src.side} reset"
            sent = time.monotonic()
            if not data:
                if not src.stranded:
                    self.closes.append((sent, how))
                await queue.put((sent, None))
                return
            await queue.put((sent, data))

    async def _deliver(self, src: _Pipe, dst: _Pipe, queue: asyncio.Queue, key: str) -> None:
        try:
            while True:
                sent, data = await queue.get()
                if src.stranded or dst.stranded:
                    # The old path is gone. The far end hears nothing, not even a close.
                    await asyncio.Event().wait()
                if self.down_since is not None:
                    await self._resumed.wait()
                    if src.stranded or dst.stranded:
                        await asyncio.Event().wait()
                    held = next_retransmit(sent, time.monotonic())
                    await asyncio.sleep(max(0.0, held - time.monotonic()))
                if data is None:
                    dst.writer.write_eof() if dst.writer.can_write_eof() else dst.writer.close()
                    return
                c = self.condition
                one_way = c.latency_ms / 1000 + (self.rng.uniform(-1, 1) * c.jitter_ms / 1000 if c.jitter_ms else 0)
                due = max(sent + max(0.0, one_way) + loss_delay(c, len(data), self.rng), src.last_due)
                src.last_due = due
                await asyncio.sleep(max(0.0, due - time.monotonic()))
                if src.stranded or dst.stranded:
                    await asyncio.Event().wait()
                dst.writer.write(data)
                setattr(self.counters, key, getattr(self.counters, key) + len(data))
                await dst.writer.drain()
        except (ConnectionError, OSError, asyncio.CancelledError):
            pass
        finally:
            if not (src.stranded or dst.stranded):
                self._pipes.discard(src)
                dst.writer.close()


CONDITIONS = {
    "clean": Condition("clean"),
    "loss-1": Condition("loss-1", latency_ms=40, jitter_ms=10, loss=0.01),
    "loss-5": Condition("loss-5", latency_ms=40, jitter_ms=10, loss=0.05),
    "loss-15": Condition("loss-15", latency_ms=40, jitter_ms=10, loss=0.15),
    "latency-300": Condition("latency-300", latency_ms=300, jitter_ms=100),
    "latency-1000": Condition("latency-1000", latency_ms=1000, jitter_ms=300),
}
