import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// Duplicate is held by the rules a launch is held by (COI-3742). app.svelte.ts dials on
// import, so the browser globals it reads are stubbed first.
class FakeDaemon {
  static all: FakeDaemon[] = [];
  sent: string[] = [];
  private handlers = new Map<string, ((event: unknown) => void)[]>();
  constructor() {
    FakeDaemon.all.push(this);
  }
  addEventListener(type: string, handler: (event: unknown) => void): void {
    this.handlers.set(type, [...(this.handlers.get(type) ?? []), handler]);
  }
  send(line: string): void {
    this.sent.push(line);
  }
  close(): void {}
  receive(frame: Record<string, unknown>): void {
    for (const handler of this.handlers.get("message") ?? []) handler({ data: JSON.stringify(frame) });
  }
  drop(): void {
    for (const handler of this.handlers.get("close") ?? []) handler({});
  }
  launches(): { role: string; seat: string }[] {
    return this.sent.map((line) => JSON.parse(line)).filter((frame) => frame.type === "launch");
  }
}

const SEAT = { name: "s1", role: "frontend-eng", identity: "Imp-Dragonfly", seat: "codex", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 };

async function attached() {
  vi.stubGlobal("WebSocket", FakeDaemon);
  vi.stubGlobal("location", { search: "", hostname: "localhost", protocol: "http:", host: "localhost" });
  vi.stubGlobal("document", { visibilityState: "visible", title: "", addEventListener() {}, removeEventListener() {} });
  const mod = await import("./app.svelte");
  const host = mod.app.hosts.find((each) => each.kind === "daemon")!;
  host.status = { kind: "online", sessionCount: 1 };
  mod.selectHost(host);
  const daemon = FakeDaemon.all.at(-1)!;
  daemon.receive({ type: "welcome", format: "aterm.daemon.v1", version: "0.443.0" });
  daemon.receive({ type: "sessions", sessions: [SEAT] });
  const session = mod.app.sessions[0]!;
  return { ...mod, daemon, session };
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.spyOn(Math, "random").mockReturnValue(0.5);
  vi.resetModules();
  FakeDaemon.all = [];
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("Duplicate", () => {
  it("starts one launch with the seat's own role and harness, and nothing else", async () => {
    const { daemon, session, duplicable, duplicateHeld, duplicateSeatNow } = await attached();
    expect(duplicable(session)).toBe(true);
    expect(duplicateHeld(session)).toBeNull();
    duplicateSeatNow(session);
    expect(daemon.launches()).toMatchObject([{ role: "frontend-eng", seat: "codex" }]);
  });

  it("is held while a launch of the role is starting, so a second tap sends nothing", async () => {
    const { daemon, session, duplicateHeld, duplicateSeatNow } = await attached();
    duplicateSeatNow(session);
    expect(duplicateHeld(session)).toBe("Another seat is starting.");
    duplicateSeatNow(session);
    expect(daemon.launches()).toHaveLength(1);
    daemon.receive({ type: "launched", id: "c1", role: "frontend-eng" });
    expect(duplicateHeld(session), "free again once the daemon has answered").toBeNull();
  });

  it("is held while typing is not allowed", async () => {
    const { daemon, session, duplicateHeld, duplicateSeatNow } = await attached();
    daemon.receive({ type: "typing", typing: { allowed: false, reason: "passkey_required" } });
    expect(duplicateHeld(session)).toBe("Read only.");
    duplicateSeatNow(session);
    expect(daemon.launches()).toHaveLength(0);
  });

  it("is held while reconnecting, and free again once the host is back", async () => {
    const { daemon, session, duplicateHeld, duplicateSeatNow, QUIET_REDIAL_MS } = await attached();
    daemon.drop();
    vi.advanceTimersByTime(QUIET_REDIAL_MS);
    expect(duplicateHeld(session)).toBe("Reconnecting.");
    duplicateSeatNow(session);
    expect(daemon.launches()).toHaveLength(0);
    const again = FakeDaemon.all.at(-1)!;
    again.receive({ type: "welcome", format: "aterm.daemon.v1", version: "0.443.0" });
    again.receive({ type: "sessions", sessions: [SEAT] });
    expect(duplicateHeld(session)).toBeNull();
  });

  it("is not offered on a failed seat", async () => {
    const { session, duplicable } = await attached();
    expect(duplicable({ ...session, state: "failed" })).toBe(false);
  });
});
