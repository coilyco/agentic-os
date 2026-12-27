import { afterEach, describe, expect, it, vi } from "vitest";
import { DaemonHost } from "./daemon-host";
import { parseOperatorLogins, shownLogins } from "./operator-logins";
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
  lastSent(): Record<string, unknown> {
    return JSON.parse(this.sent.at(-1) ?? "{}");
  }
}

function connect(features: string[]) {
  vi.stubGlobal("WebSocket", StubSocket);
  const host = new DaemonHost("ws://stub");
  const events: HostEvent[] = [];
  host.subscribe((event) => events.push(event));
  const socket = StubSocket.last;
  socket.receive({ type: "welcome", format: "aterm.daemon.v1", features });
  return { host, events, socket };
}

const waiting = { id: "a1", provider: "gcloud", title: "Google Cloud", state: "waiting", url: "https://accounts.google.com/o", needs_code: true };

afterEach(() => vi.unstubAllGlobals());

describe("parsing the host's logins", () => {
  it("keeps a whole login and drops what it cannot name", () => {
    const [login, ...rest] = parseOperatorLogins([waiting, { id: "", state: "waiting" }, { id: "x", state: "sideways" }, null]);
    expect(rest).toEqual([]);
    expect(login).toMatchObject({ id: "a1", state: "waiting", needsCode: true, url: "https://accounts.google.com/o" });
  });

  it("opens no link that is not https, and reads a missing list as none", () => {
    expect(parseOperatorLogins([{ ...waiting, url: "javascript:alert(1)" }])[0]?.url).toBe("");
    expect(parseOperatorLogins(undefined)).toEqual([]);
  });
});

describe("which logins get a card", () => {
  const list = parseOperatorLogins([waiting, { ...waiting, id: "b2", state: "done" }]);

  it("shows the live one, and an ended one only when it was seen live", () => {
    expect(shownLogins(list, new Set(), []).map((each) => each.id)).toEqual(["a1"]);
    expect(shownLogins(list, new Set(["b2"]), []).map((each) => each.id)).toEqual(["a1", "b2"]);
    expect(shownLogins(list, new Set(), ["a1"])).toEqual([]);
  });
});

describe("the daemon's login frames", () => {
  it("offers no channel on a daemon without the feature", () => {
    const { host, events, socket } = connect([]);
    expect(host.operatorLogins).toBeUndefined();
    socket.receive({ type: "logins", logins: [waiting] });
    expect(events.filter((event) => event.type === "operator_logins")).toEqual([]);
    host.close();
  });

  it("emits a push, and sends the code by login id", () => {
    const { host, events, socket } = connect(["operator-login"]);
    socket.receive({ type: "logins", logins: [waiting] });
    expect(events.filter((event) => event.type === "operator_logins")).toHaveLength(1);
    void host.operatorLogins?.code("a1", "4/0abcdefgh").catch(() => {});
    expect(socket.lastSent()).toMatchObject({ type: "login_code", login_id: "a1", login_code: "4/0abcdefgh" });
    host.close();
  });
});
