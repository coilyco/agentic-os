// COI-5489: the `drafts` frames from the daemon's side, and who is offered what.
import { afterEach, describe, expect, it, vi } from "vitest";
import { DaemonHost } from "./daemon-host";
import { draftsAt, seatOf, stashedLine, unseenStashes } from "./stash";
import type { HostEvent, Session, StashedDraft } from "./protocol";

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
  receive(frame: Record<string, unknown>): void {
    for (const handler of this.handlers.get("message") ?? []) handler({ data: JSON.stringify(frame) });
  }
}

const sent = (socket: StubSocket, type: string) => socket.sent.map((line) => JSON.parse(line) as Record<string, unknown>).filter((frame) => frame.type === type);
const row = (id: string, at: string) => ({ id, session: "s1", ref: "aaaa1111", role: "eng-platform", identity: "Beetle-Ox", by: "auto", text: `draft ${id}`, typed_at: "2026-12-19T09:00:00Z", stashed_at: at });

function connect(features: string[]) {
  vi.stubGlobal("WebSocket", StubSocket);
  const host = new DaemonHost("ws://stub");
  // The socket opens before the welcome, so requests go out rather than queue.
  const events: HostEvent[] = [];
  host.subscribe((event) => events.push(event));
  const socket = StubSocket.last;
  (host as unknown as { open: boolean }).open = true;
  socket.receive({ type: "welcome", format: "aterm.daemon.v1", features });
  return { host, events, socket };
}

afterEach(() => vi.unstubAllGlobals());

describe("draft stash frames", () => {
  it("reads the stash from a daemon that keeps one, and again when it changes", () => {
    const { socket } = connect(["draft-stash"]);
    expect(sent(socket, "drafts")).toHaveLength(1);
    socket.receive({ type: "drafts_changed" });
    expect(sent(socket, "drafts")).toHaveLength(2);
    expect(sent(connect([]).socket, "drafts")).toHaveLength(0);
  });

  it("emits the whole set newest first and replays it to a late listener", () => {
    const { host, events, socket } = connect(["draft-stash"]);
    socket.receive({ type: "drafts", id: sent(socket, "drafts")[0]!.id, drafts: [row("a", "2026-12-20T10:00:00Z"), row("b", "2026-12-20T11:00:00Z")] });
    const set = events.find((event) => event.type === "drafts");
    expect(set).toMatchObject({ drafts: [{ id: "b", ref: "aaaa1111" }, { id: "a" }] });
    const late: HostEvent[] = [];
    host.subscribe((event) => late.push(event));
    expect(late.find((event) => event.type === "drafts")).toEqual(set);
  });

  it("says why a restore was refused and stays quiet about a read a locked device was refused", () => {
    const { host, events, socket } = connect(["draft-stash"]);
    socket.receive({ type: "error", id: sent(socket, "drafts")[0]!.id, error: "locked" });
    expect(events.some((event) => event.type === "draft_refused")).toBe(false);
    host.restoreDraft("a");
    socket.receive({ type: "error", id: sent(socket, "draft_restore")[0]!.id, error: "s1's box already holds a draft" });
    expect(events.find((event) => event.type === "draft_refused")).toMatchObject({ text: "s1's box already holds a draft" });
  });
});

const draft = (id: string, over: Partial<StashedDraft> = {}): StashedDraft => ({ id, session: "s1", ref: "r1", role: "eng-platform", identity: "Beetle-Ox", by: "auto", text: "words", typedAt: 1, stashedAt: 2, seen: false, ...over });
const seat = (id: string, ref: string) => ({ id, ref }) as Session;

describe("who is offered a stashed draft", () => {
  it("offers a seat its own, then those of ended seats, never another seat's", () => {
    const sessions = [seat("s1", "r1"), seat("s2", "r2")];
    const all = [draft("mine"), draft("theirs", { session: "s2", ref: "r2" }), draft("gone", { session: "s3" }), draft("reused", { ref: "old" })];
    expect(draftsAt(all, sessions, sessions[0]!).map((each) => each.id)).toEqual(["mine", "gone", "reused"]);
    expect(seatOf(all[3]!, sessions)).toBeUndefined();
  });

  it("gives one line to what the person has not seen and did not stash", () => {
    const unseen = unseenStashes([draft("auto"), draft("director", { by: "prod-director-owl" }), draft("seen", { seen: true }), draft("own", { by: "operator" })]);
    expect(unseen.map((each) => each.id)).toEqual(["auto", "director"]);
    expect(stashedLine(unseen, [])).toBe("Stashed 2 unsent drafts.");
    expect(stashedLine(unseen.slice(0, 1), [])).toBe("Stashed your unsent draft for Beetle-Ox, eng-platform.");
  });
});
