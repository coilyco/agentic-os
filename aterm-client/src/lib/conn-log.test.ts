import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CONN_LOG_CAP, closeAs, hostLabel, recordClose, recordConn, recordShown, resetConnLog, takeConnLog } from "./conn-log";
import { DaemonHost } from "./daemon-host";

const stored = new Map<string, string>();

class FakeSocket {
  static all: FakeSocket[] = [];
  sent: Record<string, unknown>[] = [];
  closed = false;
  private handlers = new Map<string, ((event: unknown) => void)[]>();
  constructor(readonly url: string) {
    FakeSocket.all.push(this);
  }
  addEventListener(type: string, handler: (event: unknown) => void): void {
    this.handlers.set(type, [...(this.handlers.get(type) ?? []), handler]);
  }
  send(line: string): void {
    this.sent.push(JSON.parse(line));
  }
  close(): void {
    this.closed = true;
  }
  fire(type: string, event: unknown = {}): void {
    for (const handler of this.handlers.get(type) ?? []) handler(event);
  }
  welcome(features: string[]): void {
    this.fire("open");
    this.fire("message", { data: JSON.stringify({ type: "welcome", format: "aterm.daemon.v1", version: "1", features }) });
  }
  reply(frame: Record<string, unknown>): void {
    this.fire("message", { data: JSON.stringify(frame) });
  }
}

const last = () => FakeSocket.all.at(-1)!;
const connLogs = (socket: FakeSocket) => socket.sent.filter((frame) => frame.type === "conn_log");

beforeEach(() => {
  vi.useFakeTimers();
  vi.spyOn(Math, "random").mockReturnValue(0.5);
  stored.clear();
  resetConnLog();
  FakeSocket.all = [];
  vi.stubGlobal("localStorage", { getItem: (key: string) => stored.get(key) ?? null, setItem: (key: string, value: string) => void stored.set(key, value) });
  vi.stubGlobal("WebSocket", FakeSocket);
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("the connection log buffer", () => {
  it("keeps the latest entries once full", () => {
    for (let i = 0; i < CONN_LOG_CAP + 5; i++) recordConn({ at: i, event: "state", state: `s${i}` });
    const { entries } = takeConnLog();
    expect(entries).toHaveLength(CONN_LOG_CAP);
    expect(entries[0]!.at).toBe(5);
    expect(entries.at(-1)!.at).toBe(CONN_LOG_CAP + 4);
  });

  it("drops only what was posted, keeping what arrived while it was out", () => {
    recordConn({ at: 1, event: "state", state: "reconnecting, attempt 1" });
    const batch = takeConnLog();
    recordConn({ at: 2, event: "state", state: "reconnected" });
    batch.settle();
    expect(takeConnLog().entries.map((entry) => entry.at)).toEqual([2]);
  });

  it("survives a reload through the store", () => {
    recordConn({ at: 7, event: "state", state: "resting" });
    resetConnLog();
    expect(takeConnLog().entries.map((entry) => entry.at)).toEqual([7]);
  });

  it("names a host by its first label and never by an address", () => {
    expect(hostLabel("wss://kai-server.example.ts.net:7419/")).toBe("kai-server");
    expect(hostLabel("ws://100.64.0.9:7419")).toBe("address");
    expect(hostLabel("ws://[fd7a::1]:7419")).toBe("address");
  });

  it("names the page as closer only for a socket it closed", () => {
    const own = { close() {} };
    const theirs = { close() {} };
    closeAs(own, "no reply in 8s");
    recordClose(own, "main", "ws://kai-server:7419", Date.now() - 1000, { code: 1005, wasClean: true });
    recordClose(theirs, "main", "ws://kai-server:7419", Date.now() - 2000, { code: 1006, reason: "", wasClean: false });
    const [mine, remote] = takeConnLog().entries;
    expect(mine).toMatchObject({ closer: "client", reason: "no reply in 8s", code: 1005, socket: "main", host: "kai-server" });
    expect(remote).toMatchObject({ closer: "remote", code: 1006, clean: false, lived_ms: 2000 });
  });
});

describe("DaemonHost and the connection log", () => {
  it("names its socket, then posts the drop and its states on the next welcome", () => {
    const host = new DaemonHost("ws://kai-server:7419");
    const first = last();
    first.welcome(["conn-log"]);
    expect(first.sent[0]).toMatchObject({ type: "hello", socket: "main" });
    // A first connect with nothing held posts nothing.
    expect(connLogs(first)).toHaveLength(0);

    vi.advanceTimersByTime(3_000);
    first.fire("close", { code: 1006, reason: "", wasClean: false });
    vi.advanceTimersByTime(2_000);
    const second = last();
    expect(second).not.toBe(first);
    second.welcome(["conn-log"]);

    const [post] = connLogs(second);
    const entries = post!.conn_log as Record<string, unknown>[];
    expect(entries[0]).toMatchObject({ event: "close", socket: "main", closer: "remote", code: 1006, host: "kai-server", lived_ms: 3_000 });
    expect(entries.map((entry) => entry.state).filter(Boolean)).toEqual(["reconnecting, attempt 1", "reconnected"]);

    second.reply({ type: "conn_logged", id: post!.id });
    return Promise.resolve().then(() => {
      expect(takeConnLog().entries).toHaveLength(0);
      host.close();
    });
  });

  it("names its page on every dial, counting up, so the daemon can drop the dead one (COI-3994)", () => {
    const host = new DaemonHost("ws://kai-server:7419");
    const first = last();
    first.welcome([]);
    first.fire("close", { code: 1006, reason: "", wasClean: false });
    vi.advanceTimersByTime(2_000);
    const second = last();
    second.welcome([]);
    const hello = first.sent[0]!;
    expect(hello.client).toMatch(/^[A-Za-z0-9_-]{8,64}$/);
    expect(second.sent[0]).toMatchObject({ client: hello.client, seq: (hello.seq as number) + 1 });

    const other = new DaemonHost("ws://kai-server:7419");
    last().welcome([]);
    expect(last().sent[0]!.client).not.toBe(hello.client);
    other.close();
    host.close();
  });

  it("names itself the closer when its link watchdog gives up", () => {
    const host = new DaemonHost("ws://kai-server:7419");
    const first = last();
    first.welcome(["conn-log"]);
    // No frame for a minute: the refresh's list goes unanswered, so the page drops it.
    vi.advanceTimersByTime(61_000);
    expect(first.closed).toBe(true);
    first.fire("close", { code: 1005, wasClean: true });
    expect(takeConnLog().entries.find((entry) => entry.event === "close")).toMatchObject({ closer: "client", reason: "no reply in 8s", socket: "main" });
    host.close();
  });

  it("posts a silent socket it gave up on before that socket's close event fires", () => {
    const host = new DaemonHost("ws://kai-server:7419");
    const first = last();
    first.welcome(["conn-log"]);
    // A network switch: the old socket goes silent and never fires close.
    vi.advanceTimersByTime(61_000);
    expect(first.closed).toBe(true);
    vi.advanceTimersByTime(2_000);
    const second = last();
    expect(second).not.toBe(first);
    second.welcome(["conn-log"]);
    const entries = connLogs(second)[0]!.conn_log as Record<string, unknown>[];
    expect(entries.find((entry) => entry.event === "close")).toMatchObject({ socket: "main", closer: "client", code: 0, reason: "no reply in 8s" });
    // The late close event adds no second entry.
    const before = takeConnLog().entries.length;
    first.fire("close", { code: 1006 });
    expect(takeConnLog().entries.length).toBe(before);
    host.close();
  });

  it("keeps the log for a daemon that does not take it", () => {
    const host = new DaemonHost("ws://kai-server:7419");
    last().welcome([]);
    last().fire("close", { code: 1006 });
    vi.advanceTimersByTime(2_000);
    last().welcome([]);
    expect(connLogs(last())).toHaveLength(0);
    expect(takeConnLog().entries.length).toBeGreaterThan(0);
    host.close();
  });
});

describe("a state the person sees", () => {
  const states = (entries: unknown) => (entries as { state?: string }[]).map((entry) => entry.state).filter(Boolean);

  it("records its start and its end once, naming the host", () => {
    const end = recordShown("stale transcript", "ws://kai-server:7419");
    end();
    end();
    const { entries } = takeConnLog();
    expect(states(entries)).toEqual(["stale transcript", "stale transcript, ended"]);
    expect(entries.map((entry) => entry.host)).toEqual(["kai-server", "kai-server"]);
  });

  it("posts on a live link, without waiting for a reconnect, and one post at a time", async () => {
    const host = new DaemonHost("ws://kai-server:7419");
    const socket = last();
    socket.welcome(["conn-log"]);
    const end = recordShown("stale transcript");
    vi.advanceTimersByTime(500);
    expect(states(connLogs(socket)[0]!.conn_log)).toEqual(["stale transcript"]);

    end();
    vi.advanceTimersByTime(500);
    expect(connLogs(socket)).toHaveLength(1);

    socket.reply({ type: "conn_logged", id: connLogs(socket)[0]!.id });
    await Promise.resolve();
    recordShown("host not answering")();
    vi.advanceTimersByTime(500);
    expect(states(connLogs(socket)[1]!.conn_log)).toEqual(["stale transcript, ended", "host not answering", "host not answering, ended"]);
    host.close();
  });

  it("holds them while the link is down", () => {
    const host = new DaemonHost("ws://kai-server:7419");
    const first = last();
    first.welcome(["conn-log"]);
    first.fire("close", { code: 1006 });
    recordShown("stale transcript");
    vi.advanceTimersByTime(500);
    expect(connLogs(first)).toHaveLength(0);
    host.close();
  });
});
