import { describe, expect, it, vi } from "vitest";
import { DIRECT_GRACE_MS, directCandidate, pickPath } from "./direct-path";

describe("the direct path to a tailnet host (COI-4031)", () => {
  it("is the daemon's own port for a bare tailnet name on Serve", () => {
    expect(directCandidate("wss://mac.tail0.ts.net/")).toBe("wss://mac.tail0.ts.net:7419/");
  });

  it("is nothing for a host that already names a port, loopback, an address, or plain ws", () => {
    expect(directCandidate("wss://mac.tail0.ts.net:7419/")).toBeNull();
    expect(directCandidate("wss://mac.tail0.ts.net:8443/")).toBeNull();
    expect(directCandidate("ws://localhost:7419/")).toBeNull();
    expect(directCandidate("wss://localhost/")).toBeNull();
    expect(directCandidate("wss://100.64.0.1/")).toBeNull();
    expect(directCandidate("ws://mac.tail0.ts.net/")).toBeNull();
    expect(directCandidate("wss://mac/")).toBeNull();
    expect(directCandidate("not a url")).toBeNull();
  });
});

describe("picking a path from both probes (COI-4031, COI-4033)", () => {
  const later = <T,>(ms: number, value: T, fail = false) => new Promise<T>((resolve, reject) => setTimeout(() => (fail ? reject(new Error("no answer")) : resolve(value)), ms));

  it("takes the direct path when it answers first", async () => {
    vi.useFakeTimers();
    const picked = pickPath(later(100, 3), later(300, 3), DIRECT_GRACE_MS);
    await vi.advanceTimersByTimeAsync(100);
    await expect(picked).resolves.toEqual({ path: "direct", value: 3 });
    vi.useRealTimers();
  });

  it("waits a moment after Serve answers, and still takes direct inside that window", async () => {
    vi.useFakeTimers();
    const picked = pickPath(later(300, 3), later(100, 3), DIRECT_GRACE_MS);
    await vi.advanceTimersByTimeAsync(300);
    await expect(picked).resolves.toEqual({ path: "direct", value: 3 });
    vi.useRealTimers();
  });

  it("takes Serve when direct is slow, so a bad link waits only the window", async () => {
    vi.useFakeTimers();
    const picked = pickPath(later(5_000, 3), later(2_000, 3), DIRECT_GRACE_MS);
    await vi.advanceTimersByTimeAsync(2_000 + DIRECT_GRACE_MS);
    await expect(picked).resolves.toEqual({ path: "serve", value: 3 });
    vi.useRealTimers();
  });

  it("takes Serve at once when direct is refused, and fails only when both do", async () => {
    vi.useFakeTimers();
    const serveOnly = pickPath(later(50, 0, true), later(200, 3), DIRECT_GRACE_MS);
    await vi.advanceTimersByTimeAsync(200);
    await expect(serveOnly).resolves.toEqual({ path: "serve", value: 3 });
    const neither = pickPath(later(50, 0, true), later(200, 0, true), DIRECT_GRACE_MS);
    const caught = neither.catch((error: Error) => error.message);
    await vi.advanceTimersByTimeAsync(200);
    await expect(caught).resolves.toBe("no answer");
    vi.useRealTimers();
  });
});
