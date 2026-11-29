import { afterEach, describe, expect, it, vi } from "vitest";
import { DaemonHost } from "./daemon-host";

// A socket that records where it was pointed, and can be dropped.
class Dialed {
  static all: Dialed[] = [];
  private handlers = new Map<string, ((event: unknown) => void)[]>();
  constructor(readonly url: string) {
    Dialed.all.push(this);
  }
  addEventListener(type: string, handler: (event: unknown) => void): void {
    this.handlers.set(type, [...(this.handlers.get(type) ?? []), handler]);
  }
  send(): void {}
  close(): void {}
  receive(frame: Record<string, unknown>): void {
    for (const handler of this.handlers.get("message") ?? []) handler({ data: JSON.stringify(frame) });
  }
  drop(): void {
    for (const handler of this.handlers.get("close") ?? []) handler({ code: 1006, reason: "", wasClean: false });
  }
}

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  Dialed.all = [];
});

describe("a connection on the daemon's own listener (COI-4031)", () => {
  it("redials the direct path through a blip, and moves to Serve for good after a run of lost redials", () => {
    vi.useFakeTimers();
    vi.spyOn(Math, "random").mockReturnValue(0.5);
    vi.stubGlobal("WebSocket", Dialed);
    const host = new DaemonHost("wss://mac.tail0.ts.net:7419/", undefined, "wss://mac.tail0.ts.net/");
    Dialed.all.at(-1)!.receive({ type: "welcome", format: "aterm.daemon.v1" });
    const urls = () => Dialed.all.map((socket) => socket.url);

    // A blip: the first redial goes straight back to the direct listener.
    Dialed.all.at(-1)!.drop();
    vi.advanceTimersByTime(60_000);
    expect(urls().at(-1)).toBe("wss://mac.tail0.ts.net:7419/");

    // It keeps failing: after two more lost redials the connection takes Serve.
    for (let n = 0; n < 3; n += 1) {
      Dialed.all.at(-1)!.drop();
      vi.advanceTimersByTime(60_000);
    }
    expect(urls().at(-1)).toBe("wss://mac.tail0.ts.net/");
    Dialed.all.at(-1)!.drop();
    vi.advanceTimersByTime(60_000);
    expect(urls().at(-1), "and stays on it").toBe("wss://mac.tail0.ts.net/");
    host.close();
  });
});
