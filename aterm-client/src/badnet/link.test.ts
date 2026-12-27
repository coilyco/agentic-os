// The bad-network link: its loss and retransmit model, and what it does to real sockets.
import net from "node:net";
import { performance } from "node:perf_hooks";
import { afterEach, describe, expect, it } from "vitest";
import { CLEAN, CONDITIONS, Link, MIN_TIMER_S, lossDelay, nextRetransmit, seeded, shape } from "./link.ts";

describe("the loss and retransmit model", () => {
  it("never makes a clean link wait for a retransmit", () => {
    const rand = seeded(1);
    for (let n = 0; n < 1000; n++) expect(lossDelay(CLEAN, 64000, rand)).toBe(0);
  });

  it("charges at least one retransmit timer for a loss, and backs off", () => {
    const rand = seeded(2);
    const condition = shape("t", 40, 0, 0.15);
    const waits = Array.from({ length: 5000 }, () => lossDelay(condition, 1400, rand));
    const lost = waits.filter((wait) => wait > 0);
    // One segment at 15%: about one write in seven waits.
    expect(lost.length / waits.length).toBeGreaterThan(0.12);
    expect(lost.length / waits.length).toBeLessThan(0.18);
    expect(Math.min(...lost)).toBeCloseTo(MIN_TIMER_S, 9);
    // A lost retransmit doubles the timer, so some waits are three timers long.
    expect(lost.some((wait) => Math.abs(wait - 3 * MIN_TIMER_S) < 1e-9)).toBe(true);
  });

  it("is likelier to lose a segment from a bigger write", () => {
    const condition = shape("t", 0, 0, 0.05);
    const lostOf = (size: number) => Array.from({ length: 3000 }, (_, n) => lossDelay(condition, size, seeded(n + 1)) > 0).filter(Boolean).length;
    expect(lostOf(100_000)).toBeGreaterThan(5 * lostOf(100));
  });

  it("holds data sent into an outage until the next retransmit after the link returns", () => {
    // Sent at 0 into a 10 s outage: retries at 0.2, 0.6, 1.4, 3.0, 6.2, 12.6.
    expect(nextRetransmit(0, 10)).toBeCloseTo(12.6, 9);
    expect(nextRetransmit(5, 5)).toBeCloseTo(5, 9);
  });

  it("names the conditions the lane runs", () => {
    expect(Object.keys(CONDITIONS)).toEqual(["clean", "loss-1", "loss-5", "loss-15", "latency-300", "latency-1000"]);
  });
});

describe("the relay on real sockets", () => {
  const open: { close(): void }[] = [];
  afterEach(async () => {
    for (const each of open.splice(0)) each.close();
  });

  async function relay(options = {}): Promise<Link> {
    const echo = net.createServer((socket) => socket.on("data", (data) => socket.write(data)).on("error", () => {}));
    await new Promise<void>((resolve) => echo.listen(0, "127.0.0.1", resolve));
    const link = new Link((echo.address() as net.AddressInfo).port, options);
    await link.start();
    open.push({ close: () => (echo.close(), void link.stop()) });
    return link;
  }

  /** Opens a connection to the link and returns what it can read, one chunk at a time. */
  function dial(port: number) {
    const socket = net.connect(port, "127.0.0.1");
    socket.on("error", () => {});
    open.push({ close: () => socket.destroy() });
    const chunks: Buffer[] = [];
    let wake: (() => void) | undefined;
    socket.on("data", (data) => {
      chunks.push(data);
      wake?.();
    });
    const read = (bytes: number, timeoutMs: number): Promise<string | null> =>
      new Promise((resolve) => {
        const have = () => Buffer.concat(chunks).toString();
        const timer = setTimeout(() => ((wake = undefined), resolve(null)), timeoutMs);
        wake = () => {
          if (have().length >= bytes) {
            clearTimeout(timer);
            wake = undefined;
            const text = have();
            chunks.length = 0;
            resolve(text);
          }
        };
        wake();
      });
    return { socket, read };
  }

  it("carries bytes on a clean link and counts them", async () => {
    const link = await relay();
    const { socket, read } = dial(link.port);
    const start = performance.now();
    socket.write("hello");
    expect(await read(5, 5000)).toBe("hello");
    expect(performance.now() - start).toBeLessThan(500);
    expect(link.snapshot()).toMatchObject({ up: 5, down: 5, connections: 1 });
  });

  it("pays latency each way", async () => {
    const link = await relay();
    link.set(shape("t", 200));
    const { socket, read } = dial(link.port);
    const start = performance.now();
    socket.write("x");
    expect(await read(1, 5000)).toBe("x");
    const took = performance.now() - start;
    expect(took).toBeGreaterThan(380);
    expect(took).toBeLessThan(900);
  });

  it("holds data through an outage until the link returns", async () => {
    const link = await relay();
    const { socket, read } = dial(link.port);
    socket.write("a");
    expect(await read(1, 5000)).toBe("a");
    link.drop();
    socket.write("b");
    expect(await read(1, 1000)).toBeNull();
    link.restore();
    expect(await read(1, 10_000)).toBe("b");
  });

  it("leaves old connections silent after a switch, and lets new ones work", async () => {
    const link = await relay({ switchGapS: 0.3 });
    const old = dial(link.port);
    old.socket.write("a");
    expect(await old.read(1, 5000)).toBe("a");
    link.switch();
    await new Promise((resolve) => setTimeout(resolve, 800));
    old.socket.write("b");
    // Silent, not closed: no bytes and no end of stream.
    expect(await old.read(1, 1500)).toBeNull();
    expect(old.socket.destroyed).toBe(false);
    expect(link.snapshot().stranded).toBeGreaterThan(0);
    const fresh = dial(link.port);
    fresh.socket.write("new");
    expect(await fresh.read(3, 10_000)).toBe("new");
  });

  it("records which side closed a connection", async () => {
    const link = await relay();
    const { socket, read } = dial(link.port);
    socket.write("a");
    await read(1, 5000);
    socket.end();
    await new Promise((resolve) => setTimeout(resolve, 400));
    expect(link.closes.map((close) => close.how)).toContain("client");
  });
});
