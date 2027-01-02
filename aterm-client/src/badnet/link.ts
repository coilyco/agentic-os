// A loopback TCP relay that makes the client-to-daemon link bad on purpose.
//
// Linux shapes traffic only as root, so the bad link lives here, in userspace, and models
// what a phone outdoors sees from TCP's side rather than packets: delay and jitter per
// write, a loss as the retransmit wait it costs, an outage that holds data until the next
// retransmit after the link returns, and a network switch that leaves every open
// connection silent for good. The lane's reference: tooling-aterm-client, bad-network.
import net from "node:net";
import { performance } from "node:perf_hooks";
import { setTimeout as sleep } from "node:timers/promises";

// Linux's floor. A loss on a quiet interactive flow has no duplicate acks behind it, so
// the sender waits out a timer rather than fast-retransmitting.
export const MIN_TIMER_S = 0.2;
export const MAX_TIMER_S = 60;
export const SEGMENT = 1400;
/** How long a switch leaves no network at all before the new one carries traffic. */
export const SWITCH_GAP_S = 3;

/** One link's shape. All zero is a clean link. */
export interface Condition {
  name: string;
  latencyMs: number;
  jitterMs: number;
  loss: number;
}
export const shape = (name: string, latencyMs = 0, jitterMs = 0, loss = 0): Condition => ({ name, latencyMs, jitterMs, loss });
export const CLEAN = shape("clean");
/** The shaped conditions. Outages and switches are steered on a running link instead. */
export const CONDITIONS: Record<string, Condition> = {
  clean: CLEAN,
  "loss-1": shape("loss-1", 40, 10, 0.01),
  "loss-5": shape("loss-5", 40, 10, 0.05),
  "loss-15": shape("loss-15", 40, 10, 0.15),
  "latency-300": shape("latency-300", 300, 100),
  "latency-1000": shape("latency-1000", 1000, 300),
};

/** A seeded generator in [0, 1), so a condition replays the same way. */
export function seeded(seed: number): () => number {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let t = state;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** Seconds a write waits for retransmits: each of its segments may be lost, and a lost
 * retransmit doubles the timer, as TCP's backoff does. */
export function lossDelay(condition: Condition, size: number, rand: () => number): number {
  if (condition.loss <= 0) return 0;
  const segments = Math.max(1, Math.ceil(size / SEGMENT));
  if (rand() >= 1 - (1 - condition.loss) ** segments) return 0;
  let timer = Math.max(MIN_TIMER_S, (2 * condition.latencyMs) / 1000 + (4 * condition.jitterMs) / 1000);
  let wait = 0;
  for (;;) {
    wait += timer;
    if (rand() >= condition.loss) return wait;
    timer = Math.min(timer * 2, MAX_TIMER_S);
  }
}

/** The first retransmit at or after `until` for data first sent at `since`, with the
 * timer doubling from `first`. Data held through an outage arrives then, not at once. */
export function nextRetransmit(since: number, until: number, first = MIN_TIMER_S): number {
  let at = since;
  let timer = first;
  while (at < until) {
    at += timer;
    timer = Math.min(timer * 2, MAX_TIMER_S);
  }
  return at;
}

export interface Counters {
  up: number;
  down: number;
  connections: number;
  stranded: number;
}
/** When, and which side ended a connection: "client", "daemon", or "... reset". */
export interface Close {
  at: number;
  how: string;
}

interface Item {
  sent: number;
  data: Buffer | null;
}
interface Pipe {
  socket: net.Socket;
  side: "client" | "daemon";
  stranded: boolean;
  lastDue: number;
}

const now = (): number => performance.now() / 1000;
const forever = (): Promise<never> => new Promise(() => {});

/** A queue a reader fills and one deliverer drains, since TCP delivers in order. */
class Queue {
  private items: Item[] = [];
  private waiting: ((item: Item) => void) | undefined;
  put(item: Item): void {
    if (this.waiting) {
      const wake = this.waiting;
      this.waiting = undefined;
      wake(item);
    } else this.items.push(item);
  }
  take(): Promise<Item> {
    const item = this.items.shift();
    return item ? Promise.resolve(item) : new Promise((resolve) => (this.waiting = resolve));
  }
}

export interface LinkOptions {
  seed?: number;
  /** Tests shorten the switch's dead gap. */
  switchGapS?: number;
}

/** The relay. Steer it from the test while connections are open. */
export class Link {
  condition: Condition = CLEAN;
  readonly counters: Counters = { up: 0, down: 0, connections: 0, stranded: 0 };
  readonly closes: Close[] = [];
  port = 0;
  private downSince: number | null = null;
  private backpressure = false;
  private resume!: () => void;
  private resumed: Promise<void> = Promise.resolve();
  private pipes = new Set<Pipe>();
  private server!: net.Server;
  private readonly rand: () => number;
  private readonly switchGapS: number;
  private timers = new Set<NodeJS.Timeout>();

  constructor(
    private readonly upstreamPort: number,
    options: LinkOptions = {},
  ) {
    this.rand = seeded(options.seed ?? 5890);
    this.switchGapS = options.switchGapS ?? SWITCH_GAP_S;
  }

  async start(): Promise<number> {
    this.server = net.createServer((socket) => void this.accept(socket));
    await new Promise<void>((resolve) => this.server.listen(0, "127.0.0.1", resolve));
    this.port = (this.server.address() as net.AddressInfo).port;
    return this.port;
  }

  set(condition: Condition): void {
    this.condition = condition;
  }

  /** No network: nothing moves either way, and no connection learns of it. */
  drop(): void {
    if (this.downSince !== null) return;
    this.downSince = now();
    this.resumed = new Promise((resolve) => (this.resume = resolve));
  }

  /** The phone stops reading, as Wi-Fi power save does: no bytes either way, and the far
   * ends' send buffers fill until a writer blocks. */
  stall(): void {
    this.backpressure = true;
    for (const pipe of this.pipes) pipe.socket.pause();
    this.drop();
  }

  restore(): void {
    this.backpressure = false;
    if (this.downSince !== null) {
      this.downSince = null;
      this.resume();
    }
    for (const pipe of this.pipes) pipe.socket.resume();
  }

  /** A new address: every open connection is left behind, silent, or reset when `reset`.
   * New connections work after a short gap. */
  switch(reset = false): void {
    for (const pipe of this.pipes) {
      pipe.stranded = true;
      this.counters.stranded++;
      if (reset) pipe.socket.resetAndDestroy();
    }
    this.drop();
    const timer = setTimeout(() => this.restore(), this.switchGapS * 1000);
    this.timers.add(timer);
  }

  snapshot(): Counters {
    return { ...this.counters };
  }

  async stop(): Promise<void> {
    for (const timer of this.timers) clearTimeout(timer);
    this.server.close();
    for (const pipe of this.pipes) pipe.socket.destroy();
    this.pipes.clear();
  }

  private async accept(client: net.Socket): Promise<void> {
    client.on("error", () => {});
    const opened = now();
    this.counters.connections++;
    // A stranded or stopped link leaves this socket hanging, never answered.
    if (this.downSince !== null) {
      await this.resumed;
      // A SYN sent into the outage is answered at its next retry: 1s, then doubling.
      await sleep(Math.max(0, nextRetransmit(opened, now(), 1) - now()) * 1000);
    }
    if (client.destroyed) return;
    const upstream = net.connect(this.upstreamPort, "127.0.0.1");
    upstream.on("error", () => client.destroy());
    await new Promise<void>((resolve) => upstream.once("connect", resolve).once("error", resolve));
    if (upstream.destroyed) return;
    const near: Pipe = { socket: client, side: "client", stranded: false, lastDue: 0 };
    const far: Pipe = { socket: upstream, side: "daemon", stranded: false, lastDue: 0 };
    this.pipes.add(near);
    this.pipes.add(far);
    for (const [src, dst, key] of [
      [near, far, "up"],
      [far, near, "down"],
    ] as const) {
      const queue = new Queue();
      src.socket.on("data", (data: Buffer) => queue.put({ sent: now(), data }));
      const end = (how: string) => {
        if (!src.stranded) this.closes.push({ at: now(), how });
        queue.put({ sent: now(), data: null });
      };
      src.socket.once("end", () => end(src.side));
      src.socket.once("error", () => end(`${src.side} reset`));
      void this.deliver(src, dst, queue, key);
    }
  }

  private async deliver(src: Pipe, dst: Pipe, queue: Queue, key: "up" | "down"): Promise<void> {
    try {
      for (;;) {
        const { sent, data } = await queue.take();
        // The old path is gone. The far end hears nothing, not even a close.
        if (src.stranded || dst.stranded) await forever();
        if (this.downSince !== null) {
          await this.resumed;
          if (src.stranded || dst.stranded) await forever();
          await sleep(Math.max(0, nextRetransmit(sent, now()) - now()) * 1000);
        }
        if (data === null) {
          dst.socket.end();
          return;
        }
        const c = this.condition;
        const oneWay = c.latencyMs / 1000 + (c.jitterMs ? ((this.rand() * 2 - 1) * c.jitterMs) / 1000 : 0);
        const due = Math.max(sent + Math.max(0, oneWay) + lossDelay(c, data.length, this.rand), src.lastDue);
        src.lastDue = due;
        await sleep(Math.max(0, due - now()) * 1000);
        if (src.stranded || dst.stranded) await forever();
        if (!dst.socket.write(data)) await new Promise<void>((resolve) => dst.socket.once("drain", resolve));
        this.counters[key] += data.length;
      }
    } catch {
      // A destroyed socket ends the pipe.
    } finally {
      if (!(src.stranded || dst.stranded)) {
        this.pipes.delete(src);
        dst.socket.destroy();
      }
    }
  }
}
