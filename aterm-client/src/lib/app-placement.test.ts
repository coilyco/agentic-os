import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Host } from "./protocol";

// A start with no host picked (COI-4101), against fake daemons. Each host the app
// attaches to dials a new FakeDaemon, so the last one is the host placement is trying.
class FakeDaemon {
  static all: FakeDaemon[] = [];
  sent: Record<string, unknown>[] = [];
  private handlers = new Map<string, ((event: unknown) => void)[]>();
  constructor(readonly url: string) {
    FakeDaemon.all.push(this);
  }
  addEventListener(type: string, handler: (event: unknown) => void): void {
    this.handlers.set(type, [...(this.handlers.get(type) ?? []), handler]);
  }
  send(line: string): void {
    this.sent.push(JSON.parse(line) as Record<string, unknown>);
  }
  close(): void {}
  receive(frame: Record<string, unknown>): void {
    for (const handler of this.handlers.get("message") ?? []) handler({ data: JSON.stringify(frame) });
  }
  /** Answers like a daemon on attach: its welcome, then the seats it runs. */
  answer(sessions: Record<string, unknown>[] = []): void {
    this.receive({ type: "welcome", format: "aterm.daemon.v1", version: "0.500.0", features: ["placement"], placement: 1 });
    this.receive({ type: "sessions", sessions });
  }
  launchId(): string | undefined {
    return this.sent.find((frame) => frame.type === "launch")?.id as string | undefined;
  }
}

const seat = (name: string) => ({ name, role: "eng-platform", identity: "Quiet Beetle", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 });
const host = (label: string, extra: Partial<Host> = {}): Host => ({ id: `saved:${label}`, label, address: `wss://${label}:7419/`, kind: "daemon", status: { kind: "online", sessionCount: 0 }, ...extra });

async function boot(hosts: Host[]) {
  vi.stubGlobal("WebSocket", FakeDaemon);
  vi.stubGlobal("location", { search: "", hostname: "localhost", protocol: "http:", host: "localhost" });
  vi.stubGlobal("document", { visibilityState: "visible", title: "", addEventListener() {}, removeEventListener() {} });
  const mod = await import("./app.svelte");
  mod.app.hosts = hosts;
  return mod;
}

const daemonFor = (label: string) => FakeDaemon.all.filter((each) => each.url.includes(label)).at(-1)!;

beforeEach(() => {
  vi.useFakeTimers();
  vi.resetModules();
  FakeDaemon.all = [];
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("starting a seat with no host picked", () => {
  it("with two hosts up, lands on the one with fewer seats and the seat names it", async () => {
    const { app, startAnywhere } = await boot([host("alder", { status: { kind: "online", sessionCount: 3 } }), host("birch")]);
    startAnywhere("eng-platform", "claude");
    const birch = daemonFor("birch");
    birch.answer();
    const id = birch.launchId();
    expect(birch.sent.find((frame) => frame.type === "launch")).toMatchObject({ role: "eng-platform", seat: "claude" });
    birch.receive({ type: "launched", id, role: "eng-platform", seat: "claude" });
    expect(app.placement).toMatchObject({ state: "placed", hostId: "saved:birch", text: "Started eng-platform on birch." });
    birch.receive({ type: "sessions", sessions: [seat("s9")] });
    expect(app.attachedHostId).toBe("saved:birch");
    expect(app.selectedSession).toBe("s9");
    expect(app.placement?.session).toBe("s9");
  });

  it("with one host down, the same start lands on the other", async () => {
    const { app, startAnywhere } = await boot([host("alder"), host("birch", { status: { kind: "unreachable", reason: "the tailnet did not answer" } })]);
    startAnywhere("eng-platform", "claude");
    const alder = daemonFor("alder");
    alder.answer();
    alder.receive({ type: "launched", id: alder.launchId(), role: "eng-platform", seat: "claude" });
    expect(app.placement).toMatchObject({ state: "placed", hostId: "saved:alder" });
    expect(FakeDaemon.all.some((each) => each.url.includes("birch"))).toBe(false);
  });

  it("moves on when a host refuses the launch or never answers, and lands on the next", async () => {
    const { app, startAnywhere, PLACEMENT_TRY_MS } = await boot([host("alder", { placement: 3 }), host("birch", { placement: 2 }), host("cedar")]);
    startAnywhere("eng-platform", "claude");
    const alder = daemonFor("alder");
    alder.answer();
    alder.receive({ type: "error", id: alder.launchId(), code: 2, error: "no such role" });
    // birch attaches and then says nothing.
    expect(app.placement).toMatchObject({ state: "placing", hostId: "saved:birch" });
    vi.advanceTimersByTime(PLACEMENT_TRY_MS);
    const cedar = daemonFor("cedar");
    cedar.answer();
    cedar.receive({ type: "launched", id: cedar.launchId(), role: "eng-platform", seat: "claude" });
    expect(app.placement).toMatchObject({ state: "placed", hostId: "saved:cedar", text: "Started eng-platform on cedar." });
  });

  it("when no host can take it, says why for each host", async () => {
    const { app, startAnywhere } = await boot([host("alder", { status: { kind: "unreachable", reason: "the tailnet did not answer" } }), host("birch", { placement: 0 })]);
    startAnywhere("eng-platform", "claude");
    expect(app.placement).toEqual({
      role: "eng-platform",
      state: "failed",
      text: "No host could start eng-platform. alder: not answering, the tailnet did not answer. birch: set to take no seat started without a host (placement 0).",
    });
  });

  it("names a host's refusal in the failure once every host has passed", async () => {
    const { app, startAnywhere } = await boot([host("alder")]);
    startAnywhere("eng-platform", "claude");
    const alder = daemonFor("alder");
    alder.answer();
    alder.receive({ type: "error", id: alder.launchId(), code: 5, error: "agent-compose failed" });
    expect(app.placement?.state).toBe("failed");
    expect(app.placement?.text).toMatch(/^No host could start eng-platform\. alder: /);
  });
});
