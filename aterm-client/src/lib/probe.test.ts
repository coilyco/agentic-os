import { afterEach, describe, expect, it, vi } from "vitest";
import { probe } from "./daemon-host";

// undici raises `error` from inside close() on a socket that is still connecting.
class ClosingRaisesError {
  static closes = 0;
  private handlers: Record<string, Array<() => void>> = {};
  addEventListener(type: string, handler: () => void): void {
    (this.handlers[type] ??= []).push(handler);
  }
  close(): void {
    ClosingRaisesError.closes++;
    if (ClosingRaisesError.closes > 50) throw new RangeError("Maximum call stack size exceeded");
    for (const handler of this.handlers.error ?? []) handler();
  }
}

class Answering {
  static last: Answering;
  sent: string[] = [];
  private handlers: Record<string, Array<(event: unknown) => void>> = {};
  constructor() {
    Answering.last = this;
  }
  addEventListener(type: string, handler: (event: unknown) => void): void {
    (this.handlers[type] ??= []).push(handler);
  }
  send(line: string): void {
    this.sent.push(line);
  }
  close(): void {}
  fire(type: string, event: unknown = {}): void {
    for (const handler of this.handlers[type] ?? []) handler(event);
  }
  receive(frame: Record<string, unknown>): void {
    this.fire("message", { data: JSON.stringify(frame) });
  }
}

afterEach(() => {
  vi.unstubAllGlobals();
  ClosingRaisesError.closes = 0;
});

describe("probe on a slow link", () => {
  it("asks for the list behind the hello, without waiting a round trip for the welcome", async () => {
    vi.stubGlobal("WebSocket", Answering);
    const count = probe("ws://stub");
    Answering.last.fire("open");
    expect(Answering.last.sent.map((line) => JSON.parse(line).type)).toEqual(["hello", "list"]);
    Answering.last.receive({ type: "welcome", format: "aterm.daemon.v1" });
    Answering.last.receive({ type: "sessions", sessions: [{}, {}] });
    await expect(count).resolves.toBe(2);
  });

  it("gives up at once on a welcome that refuses it, not at the timeout", async () => {
    vi.stubGlobal("WebSocket", Answering);
    const count = probe("ws://stub");
    Answering.last.fire("open");
    Answering.last.receive({ type: "welcome", format: "aterm.daemon.v1", error: "unsupported format x" });
    await expect(count).rejects.toThrow("unsupported format x");
  });
});

describe("probe", () => {
  it("closes a socket that never connected once, though closing raises an error", async () => {
    vi.stubGlobal("WebSocket", ClosingRaisesError);
    await expect(probe("ws://127.0.0.1:1", 20)).rejects.toThrow("no answer");
    expect(ClosingRaisesError.closes).toBe(1);
  });

  it("waits out a slow link as long as the dial does, so a host 1s away still answers", async () => {
    vi.useFakeTimers();
    vi.stubGlobal("WebSocket", ClosingRaisesError);
    let outcome = "pending";
    probe("ws://127.0.0.1:1").then(
      () => (outcome = "answered"),
      () => (outcome = "gave up"),
    );
    await vi.advanceTimersByTimeAsync(4500);
    expect(outcome).toBe("pending");
    await vi.advanceTimersByTimeAsync(5500);
    expect(outcome).toBe("gave up");
    vi.useRealTimers();
  });
});
