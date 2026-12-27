// COI-5213: the `notes` and `note_dismiss` frames, from the daemon's side of the wire.
import { afterEach, describe, expect, it, vi } from "vitest";
import { DaemonHost } from "./daemon-host";
import type { HostEvent } from "./protocol";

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

const sent = (socket: StubSocket) => socket.sent.map((line) => JSON.parse(line) as Record<string, unknown>);
const row = (id: string, at: string) => ({ id, session: "s1", role: "eng-platform", identity: "Beetle-Ox", text: `note ${id}`, at });

function connect(features: string[]) {
  vi.stubGlobal("WebSocket", StubSocket);
  const host = new DaemonHost("ws://stub");
  const events: HostEvent[] = [];
  host.subscribe((event) => events.push(event));
  const socket = StubSocket.last;
  socket.receive({ type: "welcome", format: "aterm.daemon.v1", features });
  return { host, events, socket };
}

afterEach(() => vi.unstubAllGlobals());

describe("notes frames", () => {
  it("says in the features event that the daemon keeps notes, and only then", () => {
    const some = connect(["notes"]);
    expect(some.events.find((event) => event.type === "features")).toMatchObject({ notes: true });
    const none = connect(["terminals"]);
    expect(none.events.find((event) => event.type === "features")).not.toHaveProperty("notes");
  });

  it("emits the whole set newest first, and replays it to a late listener", () => {
    const { host, events, socket } = connect(["notes"]);
    socket.receive({ type: "notes", notes: [row("aaaaaaaa", "2026-12-15T10:00:00Z"), row("bbbbbbbb", "2026-12-15T11:00:00Z")] });
    const set = events.find((event) => event.type === "notes");
    expect(set).toMatchObject({ type: "notes", notes: [{ id: "bbbbbbbb" }, { id: "aaaaaaaa" }] });
    const late: HostEvent[] = [];
    host.subscribe((event) => late.push(event));
    expect(late.find((event) => event.type === "notes")).toEqual(set);
  });

  it("replaces the set with an empty one when the last note goes", () => {
    const { events, socket } = connect(["notes"]);
    socket.receive({ type: "notes", notes: [row("aaaaaaaa", "2026-12-15T10:00:00Z")] });
    socket.receive({ type: "notes", notes: [] });
    expect(events.filter((event) => event.type === "notes").at(-1)).toEqual({ type: "notes", notes: [] });
  });

  it("sends note_dismiss with the note's id, and the set that answers settles it", () => {
    const { host, events, socket } = connect(["notes"]);
    host.dismissNote("aaaaaaaa");
    const asked = sent(socket).at(-1)!;
    expect(asked).toMatchObject({ type: "note_dismiss", note_id: "aaaaaaaa" });
    socket.receive({ type: "notes", id: asked.id, notes: [] });
    // The refusal below must not fire for a request already answered.
    socket.receive({ type: "error", id: asked.id, error: "late", reason: "passkey_required" });
    expect(events.some((event) => event.type === "note_refused")).toBe(false);
  });

  it("says why a locked device could not dismiss, in the words the lock already uses", () => {
    const { host, events, socket } = connect(["notes"]);
    host.dismissNote("aaaaaaaa");
    socket.receive({ type: "error", id: sent(socket).at(-1)!.id, error: "locked", reason: "passkey_required" });
    const refused = events.find((event) => event.type === "note_refused");
    expect(refused).toMatchObject({ type: "note_refused" });
    expect((refused as { text: string }).text).toMatch(/unlock/i);
  });
});
