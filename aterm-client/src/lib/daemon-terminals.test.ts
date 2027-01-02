import { afterEach, describe, expect, it, vi } from "vitest";
import { DaemonHost, terminalRefusal } from "./daemon-host";
import type { HostEvent } from "./protocol";

// The stub from daemon-host.test.ts: a frame in becomes `message`, a frame out is kept.
class StubSocket {
  static last: StubSocket;
  sent: string[] = [];
  private handlers = new Map<string, ((event: unknown) => void)[]>();
  constructor() {
    StubSocket.last = this;
  }
  addEventListener(type: string, handler: (event: unknown) => void): void {
    this.handlers.set(type, [...(this.handlers.get(type) ?? []), handler]);
  }
  send(line: string): void {
    this.sent.push(line);
  }
  close(): void {}
  opened(): void {
    for (const handler of this.handlers.get("open") ?? []) handler({});
  }
  receive(frame: Record<string, unknown>): void {
    for (const handler of this.handlers.get("message") ?? []) handler({ data: JSON.stringify(frame) });
  }
  lastSent(): Record<string, unknown> {
    return JSON.parse(this.sent.at(-1) ?? "{}");
  }
}

function connect(features?: string[]) {
  vi.stubGlobal("WebSocket", StubSocket);
  const host = new DaemonHost("ws://stub");
  const events: HostEvent[] = [];
  host.subscribe((event) => events.push(event));
  const socket = StubSocket.last;
  socket.receive({ type: "welcome", format: "aterm.daemon.v1", ...(features ? { features } : {}) });
  return { host, events, socket };
}

const ofType = (events: HostEvent[], type: HostEvent["type"]) => events.filter((event) => event.type === type);

afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("the terminal feature", () => {
  it("reads it from the welcome, so the pane shows only on a daemon that has it", () => {
    const { host, events } = connect(["asks", "terminals"]);
    expect(ofType(events, "features")).toEqual([{ type: "features", terminals: true }]);
    host.close();
  });

  it("reads its absence as a daemon that predates the terminal, with or without a feature list", () => {
    for (const features of [undefined, ["asks"]]) {
      const { host, events } = connect(features);
      expect(ofType(events, "features")).toEqual([{ type: "features", terminals: false }]);
      host.close();
    }
  });

  it("replays it to a subscriber that arrives after the welcome", () => {
    const { host } = connect(["terminals"]);
    const late: HostEvent[] = [];
    host.subscribe((event) => late.push(event));
    expect(ofType(late, "features")).toEqual([{ type: "features", terminals: true }]);
    host.close();
  });
});

describe("opening and closing a terminal", () => {
  it("spawns the terminal kind with nothing a terminal refuses, and names the shell from the reply", () => {
    const { host, events, socket } = connect(["terminals"]);
    host.terminals.open("sysadmin-senior-turtle-ox");
    const sent = socket.lastSent();
    expect(sent).toMatchObject({ type: "spawn", kind: "terminal" });
    for (const refused of ["session", "role", "identity", "seat", "argv", "env"]) expect(sent).not.toHaveProperty(refused);
    socket.receive({ type: "spawned", id: sent.id, session: "terminal-3f9a1c", pid: 123, kind: "terminal" });
    expect(ofType(events, "terminal_opened")).toEqual([{ type: "terminal_opened", label: "sysadmin-senior-turtle-ox", id: "terminal-3f9a1c" }]);
    host.close();
  });

  it("sends the seat as the spawn's label only to a daemon that keeps one", () => {
    const labelled = connect(["terminals", "terminal-label"]);
    labelled.host.terminals.open("sysadmin-senior-turtle-ox");
    expect(labelled.socket.lastSent()).toMatchObject({ type: "spawn", kind: "terminal", label: "sysadmin-senior-turtle-ox" });
    labelled.host.close();
    const plain = connect(["terminals"]);
    plain.host.terminals.open("sysadmin-senior-turtle-ox");
    expect(plain.socket.lastSent()).not.toHaveProperty("label");
    plain.host.close();
  });

  it("closes by name with the close frame's target", () => {
    const { host, socket } = connect(["terminals"]);
    host.terminals.close("terminal-3f9a1c");
    expect(socket.lastSent()).toMatchObject({ type: "close", target: "terminal-3f9a1c" });
    host.close();
  });

  it("does not take a seat's own spawn reply for a terminal", () => {
    const { host, events, socket } = connect(["terminals"]);
    socket.receive({ type: "spawned", id: "other", session: "frontend-eng-imp-dragonfly", pid: 9 });
    expect(ofType(events, "terminal_opened")).toEqual([]);
    host.close();
  });
});

describe("the terminal list", () => {
  it("reads the terminals beside the sessions, and an absent list as none", () => {
    const { host, events, socket } = connect(["terminals"]);
    socket.receive({ type: "sessions", sessions: [], terminals: [{ name: "terminal-3f9a1c", pid: 1, started: "t", clients: 1, cwd: "/h" }] });
    socket.receive({ type: "sessions", sessions: [] });
    expect(ofType(events, "terminals")).toEqual([
      { type: "terminals", terminals: [{ id: "terminal-3f9a1c" }] },
      { type: "terminals", terminals: [] },
    ]);
    host.close();
  });

  it("carries the label the daemon lists, and none for a shell without one", () => {
    const { host, events, socket } = connect(["terminals", "terminal-label"]);
    socket.receive({ type: "sessions", sessions: [], terminals: [{ name: "terminal-3f9a1c", label: "sysadmin-senior-turtle-ox" }, { name: "terminal-b2" }] });
    expect(ofType(events, "terminals")).toEqual([
      { type: "terminals", terminals: [{ id: "terminal-3f9a1c", label: "sysadmin-senior-turtle-ox" }, { id: "terminal-b2" }] },
    ]);
    host.close();
  });

  it("never lists a terminal as a seat, and never watches one for busyness", () => {
    const { host, events, socket } = connect(["terminals"]);
    socket.receive({ type: "sessions", sessions: [], terminals: [{ name: "terminal-3f9a1c" }] });
    expect(ofType(events, "sessions").every((event) => event.type === "sessions" && event.sessions.length === 0)).toBe(true);
    expect(socket.sent.some((line) => JSON.parse(line).type === "attach")).toBe(false);
    host.close();
  });

  it("does not turn its output into a seat going busy, which would republish the roster", () => {
    const { host, events, socket } = connect(["terminals"]);
    socket.receive({ type: "sessions", sessions: [], terminals: [{ name: "terminal-3f9a1c" }] });
    const before = ofType(events, "sessions").length;
    socket.receive({ type: "output", session: "terminal-3f9a1c", data: btoa("hi") });
    expect(ofType(events, "sessions")).toHaveLength(before);
    expect(ofType(events, "output")).toHaveLength(1);
    host.close();
  });
});

describe("a shell ending", () => {
  it("reports the code for a terminal, from the exit frame or from an attach to an ended one", () => {
    const { host, events, socket } = connect(["terminals"]);
    socket.receive({ type: "sessions", sessions: [], terminals: [{ name: "terminal-3f9a1c" }] });
    socket.receive({ type: "exit", session: "terminal-3f9a1c", code: 3 });
    socket.receive({ type: "exited", session: "terminal-3f9a1c", code: 130 });
    expect(ofType(events, "terminal_exit")).toEqual([
      { type: "terminal_exit", id: "terminal-3f9a1c", code: 3 },
      { type: "terminal_exit", id: "terminal-3f9a1c", code: 130 },
    ]);
    host.close();
  });

  it("leaves a seat's exit alone, since the seat's tab has its own", () => {
    const { host, events, socket } = connect(["terminals"]);
    socket.receive({ type: "exit", session: "frontend-eng-imp-dragonfly", code: 1 });
    expect(ofType(events, "terminal_exit")).toEqual([]);
    host.close();
  });
});

describe("a refused spawn", () => {
  it("says a remote device waits on the gating, in words, and not as a notice", () => {
    const { host, events, socket } = connect(["terminals"]);
    host.terminals.open("seat");
    socket.receive({ type: "error", id: socket.lastSent().id, code: 6, error: "refused", reason: "remote_terminal" });
    expect(ofType(events, "terminal_refused")).toEqual([{ type: "terminal_refused", label: "seat", text: terminalRefusal("remote_terminal", "refused"), unlock: true }]);
    expect(ofType(events, "notice")).toEqual([]);
    expect(terminalRefusal("remote_terminal", undefined)).toMatch(/needs this device's passkey/);
    host.close();
  });

  it("turns a typing-guard refusal into read-only and ends the spawn with the guard's sentence", () => {
    const { host, events, socket } = connect(["terminals"]);
    host.terminals.open("seat");
    socket.receive({ type: "error", id: socket.lastSent().id, code: 6, error: "refused", reason: "peer_unread" });
    expect(ofType(events, "typing").at(-1)).toEqual({ type: "typing", typing: { allowed: false, reason: "peer_unread" } });
    expect(ofType(events, "terminal_refused")).toHaveLength(1);
    host.close();
  });

  it("carries the daemon's own words for any other refusal, or a plain fallback", () => {
    expect(terminalRefusal(undefined, "cwd is not a directory")).toBe("cwd is not a directory");
    expect(terminalRefusal(undefined, undefined)).toBe("The host would not open a terminal.");
  });

  it("does not turn an unrelated error into a refusal", () => {
    const { host, events, socket } = connect(["terminals"]);
    host.terminals.open("seat");
    socket.receive({ type: "error", id: "someone-else", code: 3, error: "the ask is gone" });
    expect(ofType(events, "terminal_refused")).toEqual([]);
    expect(ofType(events, "notice")).toEqual([{ type: "notice", text: "the ask is gone" }]);
    host.close();
  });
});

describe("dead seats on the sessions frame", () => {
  it("passes the daemon's list on, and an empty one once the seat is reopened", () => {
    const { host, events, socket } = connect(["reopen"]);
    socket.receive({ type: "sessions", sessions: [], dead: [{ name: "eng-platform-sturdy-imp", ref: "0a1b2c3d", role: "eng-platform", identity: "Sturdy Imp", seat: "claude", ended: "2026-11-27T12:00:00Z" }] });
    socket.receive({ type: "sessions", sessions: [] });
    expect(ofType(events, "dead_seats")).toEqual([
      { type: "dead_seats", seats: [{ name: "eng-platform-sturdy-imp", ref: "0a1b2c3d", role: "eng-platform", identity: "Sturdy Imp", seat: "claude", endedAt: Date.parse("2026-11-27T12:00:00Z") }] },
      { type: "dead_seats", seats: [] },
    ]);
    host.reopenSeat("eng-platform-sturdy-imp", "0a1b2c3d");
    expect(socket.lastSent()).toMatchObject({ type: "reopen", target: "eng-platform-sturdy-imp@0a1b2c3d" });
    host.close();
  });

  it("dismisses a dead seat by name@ref only with the feature, and says a refusal (COI-4008)", () => {
    expect(connect(["reopen"]).host.canDismiss).toBe(false);
    const { host, events, socket } = connect(["reopen", "dismiss"]);
    expect(host.canDismiss).toBe(true);
    host.dismissSeat("eng-platform-sturdy-imp", "0a1b2c3d");
    const sent = socket.lastSent() as { id: string };
    expect(sent).toMatchObject({ type: "dismiss", target: "eng-platform-sturdy-imp@0a1b2c3d" });
    socket.receive({ type: "dismissed", id: sent.id, session: "eng-platform-sturdy-imp@0a1b2c3d" });
    expect(ofType(events, "seat_dismissed")).toEqual([{ type: "seat_dismissed", session: "eng-platform-sturdy-imp" }]);
    host.dismissSeat("eng-platform-gone-imp", "ffff0000");
    const again = socket.lastSent() as { id: string };
    socket.receive({ type: "error", id: again.id, code: 1, error: "no dead record matches" });
    expect(ofType(events, "seat_dismiss_refused")).toEqual([{ type: "seat_dismiss_refused", session: "eng-platform-gone-imp", text: "Not closed. no dead record matches" }]);
    host.close();
  });
});

describe("roster deltas (COI-4030)", () => {
  const seat = (name: string, extra: Record<string, unknown> = {}) => ({ name, role: "frontend-eng", identity: name, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, ...extra });
  const roster = (events: HostEvent[]) => (ofType(events, "sessions").at(-1) as Extract<HostEvent, { type: "sessions" }>).sessions;

  it("asks for deltas on open, before the welcome, since a daemon without them ignores the field (COI-4033)", () => {
    vi.stubGlobal("WebSocket", StubSocket);
    const host = new DaemonHost("ws://stub");
    StubSocket.last.opened();
    const sent = StubSocket.last.sent.map((line) => JSON.parse(line));
    expect(sent.map((frame) => frame.type)).toEqual(["hello", "subscribe", "roster"]);
    expect(sent.find((frame) => frame.type === "subscribe" && frame.channel === "sessions")).toMatchObject({ delta: true });
    host.close();
  });

  it("takes a whole roster from a daemon that ignored the ask for deltas", () => {
    const { host, events, socket } = connect(["terminals"]);
    socket.receive({ type: "sessions", sessions: [seat("a"), seat("b")] });
    socket.receive({ type: "sessions", sessions: [seat("b")] });
    expect(roster(events).map((each) => each.id)).toEqual(["b"]);
    host.close();
  });

  it("upserts changed seats, drops removed ones, and a seat it left out keeps its own clock", () => {
    vi.useFakeTimers();
    vi.setSystemTime(1_000_000);
    const { host, events, socket } = connect(["sessions-delta"]);
    socket.receive({ type: "sessions", sessions: [seat("a", { state_seconds: 10 }), seat("b", { state_seconds: 20 })] });
    expect(roster(events).map((each) => each.id)).toEqual(["a", "b"]);
    expect(roster(events).find((each) => each.id === "a")?.stateSince).toBe(990_000);

    vi.setSystemTime(1_060_000);
    socket.receive({ type: "sessions_delta", sessions: [seat("b", { ready: false, state_seconds: 0 }), seat("c", { state_seconds: 5 })], removed: [], now: "2026-11-29T20:00:00Z" });
    const after = roster(events);
    expect(after.map((each) => each.id)).toEqual(["a", "b", "c"]);
    expect(after.find((each) => each.id === "a")?.stateSince, "a was not in the delta, so its clock is unchanged").toBe(990_000);
    expect(after.find((each) => each.id === "b")).toMatchObject({ state: "working", stateSince: 1_060_000 });
    expect(after.find((each) => each.id === "c")?.stateSince).toBe(1_055_000);

    socket.receive({ type: "sessions_delta", removed: ["a"], now: "2026-11-29T20:00:01Z" });
    expect(roster(events).map((each) => each.id)).toEqual(["b", "c"]);
    host.close();
  });
});

describe("the link probe (COI-4030)", () => {
  const probeAfterInput = (features: string[]) => {
    vi.useFakeTimers();
    const { host, socket } = connect(features);
    socket.receive({ type: "sessions", sessions: [{ name: "s", role: "r", identity: "S", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 }] });
    socket.sent.length = 0;
    host.input("s", "hi");
    vi.advanceTimersByTime(10_000);
    const kinds = socket.sent.map((line) => JSON.parse(line).type as string);
    host.close();
    return kinds;
  };

  it("asks with a ping when the daemon lists one, so a send does not pull the whole roster", () => {
    expect(probeAfterInput(["ping"])).toContain("ping");
    expect(probeAfterInput(["ping"])).not.toContain("list");
  });

  it("asks with list on a daemon without ping, as before", () => {
    expect(probeAfterInput([])).toContain("list");
  });
});
