import { Terminal } from "@xterm/xterm";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { HostEvent } from "./protocol";
import { ImageReadRefused } from "./sent-images";
import { TranscriptRefused } from "./transcript";
import { afterQueued } from "./pane-watch";
import { DaemonHost, daemonUrl, hostLabel, launchRefusal, seatLimitOf, toAsk, toMessage, toSession, toView } from "./daemon-host";

describe("aterm.daemon.v1 mapping", () => {
  it("names a seat by its session when the host sends no identity or harness", () => {
    const bare = toSession({ name: "session-48c6d1", role: "frontend-eng", identity: "", ready: false, bracketed_paste: true, kai_drafting: false, pending: 0 } as never);
    expect([bare.identity, bare.seat]).toEqual(["session-48c6d1", ""]);
  });

  it("reads a ready session as idle and carries the draft flag", () => {
    const session = toSession({ name: "session-48c6d1", role: "frontend-eng", identity: "Imp-Dragonfly", seat: "zsh", ready: true, bracketed_paste: true, kai_drafting: true, pending: 2 });
    expect(session).toEqual({ id: "session-48c6d1", role: "frontend-eng", identity: "Imp-Dragonfly", seat: "zsh", state: "idle", pending: 2, drafting: true, paste: true, degraded: [] });
  });

  it("dates the present state from when the frame arrived", () => {
    const base = { name: "s", role: "r", identity: "i", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 };
    expect(toSession({ ...base, state_seconds: 90 }, false, undefined, 1_000_000).stateSince).toBe(910_000);
    expect(toSession({ ...base, state_seconds: 0 }, false, undefined, 1_000_000).stateSince).toBe(1_000_000);
    expect(toSession(base, false, undefined, 1_000_000)).not.toHaveProperty("stateSince");
  });

  it("carries the startup steps a session launched without", () => {
    const view = { name: "s", role: "r", identity: "i", seat: "codex", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, degraded: ["card", "telemetry"] };
    expect(toSession(view).degraded).toEqual(["card", "telemetry"]);
  });

  it("carries the first line of a seat's last reply, and omits it when the daemon sent none", () => {
    const view = { name: "s", role: "r", identity: "i", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 };
    expect(toSession({ ...view, last_reply: "Merged the PR." }).lastReply).toBe("Merged the PR.");
    expect(toSession(view)).not.toHaveProperty("lastReply");
  });

  it("carries a context reading, and drops an absent window instead of showing zero", () => {
    const base = { name: "s", role: "r", identity: "i", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 };
    expect(toSession({ ...base, context: { tokens: 1050, source: "claude" } }).context).toEqual({ tokens: 1050, source: "claude" });
    expect(toSession({ ...base, context: { tokens: 5000, window: 258400, source: "codex" } }).context).toEqual({ tokens: 5000, window: 258400, source: "codex" });
    expect("context" in toSession(base)).toBe(false);
  });

  it("reads a session not at its prompt as working", () => {
    expect(toSession({ name: "s", role: "r", identity: "i", seat: "codex", ready: false, bracketed_paste: false, kai_drafting: false, pending: 0 }).state).toBe("working");
  });

  it("splits the sender and keeps the failure reason", () => {
    const message = toMessage({ id: "a1", from: "eng-platform Beetle-Ox", target: "game-dev", state: "failed", reason: "no live session" });
    expect(message).toEqual({ id: "a1", from: { role: "eng-platform", identity: "Beetle-Ox" }, target: "game-dev", session: null, state: "failed", reason: "no live session", text: null, textCut: false });
  });

  it("carries the text of a message when the daemon sends it", () => {
    const message = toMessage({ id: "a2", from: "eng-platform Beetle-Ox", target: "game-dev", state: "delivered", text: "Run the gate.\nThen merge." });
    expect(message.text).toBe("Run the gate.\nThen merge.");
    expect(message.textCut).toBe(false);
  });

  it("says when the host sent only the head of a long message", () => {
    expect(toMessage({ id: "a3", from: "eng-platform Beetle-Ox", target: "game-dev", state: "delivered", text: "Part one", text_cut: true }).textCut).toBe(true);
  });
});

describe("launchRefusal", () => {
  it("names a refused slug or seat apart from a launch that failed on the host", () => {
    expect(launchRefusal(2, "launch needs a role slug")).toMatch(/would not launch/);
    expect(launchRefusal(5, "exit status 4")).toMatch(/failed on the host: exit status 4/);
  });
});

describe("toAsk", () => {
  it("fills the optional ask_choice fields", () => {
    expect(toAsk({ id: "a", session: "s", question: "Which?", options: [{ label: "One" }] })).toEqual({
      id: "a", session: "s", header: "", question: "Which?", options: [{ label: "One", description: "" }], allowOther: false, multi: false,
    });
  });
});

describe("daemonUrl", () => {
  it("dials the local daemon from the dev server", () => {
    expect(daemonUrl({ protocol: "http:", host: "localhost:5173" }, true)).toBe("ws://127.0.0.1:7419");
  });

  it("dials back to the origin that served a build, secure when the page is", () => {
    expect(daemonUrl({ protocol: "https:", host: "mac.example.ts.net" }, false)).toBe("wss://mac.example.ts.net/");
    expect(daemonUrl({ protocol: "http:", host: "127.0.0.1:7419" }, false)).toBe("ws://127.0.0.1:7419/");
  });

  it("lets an explicit address win", () => {
    expect(daemonUrl({ protocol: "https:", host: "x" }, false, "ws://127.0.0.1:7420")).toBe("ws://127.0.0.1:7420");
  });
});

describe("hostLabel", () => {
  it("names the machine from the tower, and says this Mac locally", () => {
    expect(hostLabel({ hostname: "kais-macbook-pro.example.ts.net" }, false)).toBe("kais-macbook-pro");
    expect(hostLabel({ hostname: "localhost" }, false)).toBe("this Mac");
  });
});

// Only what DaemonHost touches: a frame in becomes `message`, a frame out is recorded.
class StubSocket {
  static last: StubSocket;
  /** Every socket dialed, oldest first, to tell a redial from what it replaces. */
  static all: StubSocket[] = [];
  sent: string[] = [];
  private handlers = new Map<string, ((event: unknown) => void)[]>();
  constructor() {
    StubSocket.last = this;
    StubSocket.all.push(this);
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
  drop(): void {
    for (const handler of this.handlers.get("close") ?? []) handler({});
  }
}

function connect(): { host: DaemonHost; events: HostEvent[]; socket: StubSocket } {
  vi.stubGlobal("WebSocket", StubSocket);
  const host = new DaemonHost("ws://stub");
  const events: HostEvent[] = [];
  host.subscribe((event) => events.push(event));
  return { host, events, socket: StubSocket.last };
}

const typings = (events: HostEvent[]) => events.filter((event) => event.type === "typing");

describe("the typing guard", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it("reads read-only from the welcome, before anything is typed", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", typing: { allowed: false, reason: "session_descendant" } });
    expect(typings(events)).toEqual([{ type: "typing", typing: { allowed: false, reason: "session_descendant" } }]);
    host.close();
  });

  it("stays quiet when a daemon predates the guard, and replays the state to a later subscriber", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1" });
    expect(typings(events)).toEqual([]);
    socket.receive({ type: "error", id: "c9", code: 6, error: "input refused", reason: "peer_unread" });
    const late: HostEvent[] = [];
    host.subscribe((event) => late.push(event));
    expect(typings(late)).toEqual([{ type: "typing", typing: { allowed: false, reason: "peer_unread" } }]);
    host.close();
  });

  it("turns a refused input into read-only without a notice, and an unrelated error into a notice only", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", typing: { allowed: true } });
    socket.receive({ type: "error", id: "c5", code: 6, error: "input refused", reason: "session_descendant" });
    socket.receive({ type: "error", id: "c6", code: 3, error: "the ask is gone", reason: "settled" });
    expect(typings(events).at(-1)).toEqual({ type: "typing", typing: { allowed: false, reason: "session_descendant" } });
    expect(events.filter((event) => event.type === "notice")).toEqual([{ type: "notice", text: "the ask is gone" }]);
    host.close();
  });

  it("fails a launch the guard refused with the reason, not as a launch that broke on the host", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1" });
    host.launch("frontend-eng", "claude");
    const id = JSON.parse(socket.sent.at(-1) ?? "{}").id;
    socket.receive({ type: "error", id, code: 6, error: "launch refused", reason: "session_descendant" });
    const failed = events.filter((event) => event.type === "launch" && event.state === "failed");
    expect(failed).toHaveLength(1);
    expect(failed[0]).toMatchObject({ role: "frontend-eng", text: expect.stringMatching(/started by an agent session/) });
    host.close();
  });
});

const browsers = (events: HostEvent[]) => events.flatMap((event) => (event.type === "browser" ? [event.browser] : []));

describe("the shared browser", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("offers no browser channel until the welcome lists the feature", () => {
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["send-new"] });
    expect(host.browser).toBeUndefined();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["browser"] });
    expect(host.browser).toBeDefined();
    host.close();
  });

  it("sends the frames the daemon reads, with the pane size when it is given", () => {
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["browser"] });
    const sent = () => JSON.parse(socket.sent.at(-1) ?? "{}");
    host.browser?.watch("s", { width: 390, height: 600 });
    expect(sent()).toMatchObject({ type: "browser_watch", session: "s", width: 390, height: 600 });
    host.browser?.control("s", true, true);
    expect(sent()).toMatchObject({ type: "browser_control", session: "s", take: true, force: true });
    host.browser?.input("s", "mouse", { type: "mousePressed", x: 1, y: 2 });
    expect(sent()).toMatchObject({ type: "browser_input", session: "s", kind: "mouse", params: { type: "mousePressed", x: 1, y: 2 } });
    host.browser?.navigate("s", "https://example.com/");
    expect(sent()).toMatchObject({ type: "browser_navigate", session: "s", url: "https://example.com/" });
    host.browser?.unwatch("s");
    expect(sent()).toMatchObject({ type: "browser_unwatch", session: "s" });
    host.close();
  });

  it("reads who holds the browser against the name the daemon gave this connection", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["browser"] });
    socket.receive({ type: "browser_state", session: "s", state: "live", driver: "person", holder: "screen-a", client: "screen-a", url: "https://example.com/", title: "Example" });
    socket.receive({ type: "browser_state", session: "s", state: "live", driver: "person", holder: "screen-b", client: "screen-a" });
    socket.receive({ type: "browser_state", session: "s", state: "closed", driver: "agent", client: "screen-a", reason: "The browser process exited." });
    const [mine, theirs, closed] = browsers(events);
    expect(mine).toMatchObject({ state: "live", driver: "person", heldHere: true, url: "https://example.com/", title: "Example" });
    expect(theirs).toMatchObject({ heldHere: false, holder: "screen-b" });
    expect(closed).toMatchObject({ state: "closed", driver: "agent", heldHere: false, reason: "The browser process exited." });
    host.close();
  });

  it("carries the followed tab and the open count, and drops them when the daemon sends none", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["browser"] });
    socket.receive({ type: "browser_state", session: "s", state: "live", driver: "agent", client: "c", tab: 2, tabs: 3, url: "https://b.example/", title: "B" });
    socket.receive({ type: "browser_state", session: "s", state: "live", driver: "agent", client: "c", url: "https://a.example/", title: "A" });
    const [many, bare] = browsers(events);
    expect(many).toMatchObject({ tab: 2, tabs: 3, title: "B" });
    expect(bare).not.toHaveProperty("tab");
    host.close();
  });

  it("reads a page that stopped answering, and the daemon omitting the field as answering", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["browser"] });
    socket.receive({ type: "browser_state", session: "s", state: "live", driver: "agent", client: "c", stalled: true });
    socket.receive({ type: "browser_state", session: "s", state: "live", driver: "agent", client: "c" });
    const [hung, answering] = browsers(events);
    expect(hung?.stalled).toBe(true);
    expect(answering).not.toHaveProperty("stalled");
    host.close();
  });

  it("draws a frame onto its browser and keeps it through the next state", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["browser"] });
    socket.receive({ type: "browser_frame", session: "s", data: "AAAA", seq: 1, metadata: { device_width: 1280, device_height: 800, offset_top: 0, page_scale_factor: 1 } });
    expect(browsers(events)).toEqual([]);
    socket.receive({ type: "browser_state", session: "s", state: "live", driver: "agent", client: "c" });
    socket.receive({ type: "browser_frame", session: "s", data: "AAAA", seq: 7, metadata: { device_width: 1280, device_height: 800, offset_top: 4, page_scale_factor: 2 } });
    socket.receive({ type: "browser_state", session: "s", state: "live", driver: "person", holder: "c", client: "c" });
    const [, framed, later] = browsers(events);
    expect(framed?.frame).toMatchObject({ src: "data:image/jpeg;base64,AAAA", seq: 7, metadata: { deviceWidth: 1280, deviceHeight: 800, offsetTop: 4, pageScaleFactor: 2 } });
    expect(later?.frame?.seq).toBe(7);
    expect(later?.heldHere).toBe(true);
    host.close();
  });

  it("keeps the browser's paint time on a frame, and none for a frame that carries none", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["browser"] });
    socket.receive({ type: "browser_state", session: "s", state: "live", driver: "agent", client: "c" });
    socket.receive({ type: "browser_frame", session: "s", data: "AAAA", seq: 1, metadata: { device_width: 390, device_height: 844 } });
    socket.receive({ type: "browser_frame", session: "s", data: "AAAA", seq: 2, metadata: { device_width: 390, device_height: 844, timestamp: 1700000000.25 } });
    const [, seeded, painted] = browsers(events);
    expect(seeded?.frame).not.toHaveProperty("paintedAt");
    expect(painted?.frame?.paintedAt).toBe(1700000000250);
    host.close();
  });

  it("shows a browser refusal as a notice, not as read-only typing", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["browser"], typing: { allowed: true } });
    socket.receive({ type: "error", id: "c3", code: 1, error: "another screen has control, take it over with force", reason: "browser_held" });
    expect(events.filter((event) => event.type === "notice")).toEqual([{ type: "notice", text: "another screen has control, take it over with force" }]);
    expect(typings(events).at(-1)).toEqual({ type: "typing", typing: { allowed: true } });
    host.close();
  });
});

const view = (name: string, ready: boolean) => ({ name, role: "eng-platform", identity: "Beetle-Ox", seat: "claude", ready, bracketed_paste: true, kai_drafting: false, pending: 0 });
const framesOf = (socket: StubSocket) => socket.sent.map((line) => JSON.parse(line) as { type: string; session?: string; replay?: boolean });

describe("another seat launching beside an open terminal", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("leaves the open seat's attachment alone and flags the new one as starting", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1" });
    socket.receive({ type: "sessions", sessions: [view("eng-platform-beetle-ox", true)] });
    host.attach("eng-platform-beetle-ox", 30, 100);
    const before = framesOf(socket).length;

    // The daemon pushes the roster again for each seat the launch path opens.
    for (const count of [2, 3, 4]) {
      const launching = Array.from({ length: count - 1 }, (_, at) => view(`eng-platform-beetle-ox-${at + 2}`, false));
      socket.receive({ type: "sessions", sessions: [view("eng-platform-beetle-ox", true), ...launching] });
    }

    const after = framesOf(socket).slice(before);
    expect(after.filter((frame) => frame.session === "eng-platform-beetle-ox")).toEqual([]);
    // The monitor watches each new seat without replay, so nothing on screen resets.
    expect(after.every((frame) => frame.type === "attach" && frame.replay === false)).toBe(true);
    const last = events.filter((event) => event.type === "sessions").at(-1);
    expect(last?.type === "sessions" && last.sessions.map((session) => [session.id, session.starting ?? false])).toEqual([
      ["eng-platform-beetle-ox", false],
      ["eng-platform-beetle-ox-2", true],
      ["eng-platform-beetle-ox-3", true],
      ["eng-platform-beetle-ox-4", true],
    ]);
    host.close();
  });

  it("reads a seat that is ready as no longer starting", () => {
    expect(toSession(view("s", true)).starting).toBeUndefined();
    expect(toSession(view("s", false)).starting).toBe(true);
  });
});

const WELCOME = { type: "welcome", format: "aterm.daemon.v1" };
const sentFrames = (socket: StubSocket) => socket.sent.map((line) => JSON.parse(line) as Record<string, unknown>);
const VIEW = {
  id: "v1",
  server: "sysadmin",
  tool: "disk",
  resource_uri: "ui://sysadmin/disk",
  html: "<p>74.6%</p>",
  csp: { connect_domains: ["https://stats.example"], resource_domains: [] },
  prefers_border: true,
  tool_input: { host: "kai-server" },
};

describe("toView", () => {
  it("maps the frame to the client's shape and drops the fields the daemon left out", () => {
    expect(toView("s1", VIEW)).toEqual({
      id: "v1", session: "s1", server: "sysadmin", tool: "disk", resourceUri: "ui://sysadmin/disk", html: "<p>74.6%</p>",
      csp: { connectDomains: ["https://stats.example"], resourceDomains: [] }, prefersBorder: true, toolInput: { host: "kai-server" },
    });
    const bare = toView("s1", { id: "v2", server: "x", tool: "t", resource_uri: "ui://x", html: "" });
    expect(bare).toEqual({ id: "v2", session: "s1", server: "x", tool: "t", resourceUri: "ui://x", html: "", toolInput: {} });
    expect("csp" in bare || "prefersBorder" in bare).toBe(false);
  });
});

describe("MCP Apps views", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("subscribes to views only when the welcome lists mcp-apps, and offers the channel only then", () => {
    const without = connect();
    without.socket.receive(WELCOME);
    expect(sentFrames(without.socket).some((frame) => frame.channel === "views")).toBe(false);
    expect(without.host.views).toBeUndefined();
    without.host.close();

    const withFeature = connect();
    withFeature.socket.opened();
    withFeature.socket.receive({ ...WELCOME, features: ["mcp-apps"] });
    expect(sentFrames(withFeature.socket).filter((frame) => frame.type === "subscribe").map((frame) => frame.channel)).toEqual(["sessions", "views"]);
    expect(withFeature.host.views).toBeDefined();
    withFeature.host.close();
  });

  it("turns view, view_update and view_closed into the events the panel already reads", () => {
    const { host, events, socket } = connect();
    socket.receive({ ...WELCOME, features: ["mcp-apps"] });
    socket.receive({ type: "view", session: "s1", view: VIEW });
    socket.receive({ type: "view_update", session: "s1", view_id: "v1", tool_result: { content: [{ type: "text", text: "74.6" }] } });
    socket.receive({ type: "view_update", session: "s1", view_id: "v2", cancelled: "the call failed" });
    socket.receive({ type: "view_closed", view_id: "v1" });
    const seen = events.filter((event) => event.type.startsWith("view"));
    expect(seen.map((event) => event.type)).toEqual(["view", "view_update", "view_update", "view_closed"]);
    expect(seen[0]).toMatchObject({ view: { id: "v1", session: "s1", resourceUri: "ui://sysadmin/disk" } });
    expect(seen[1]).toEqual({ type: "view_update", id: "v1", toolResult: { content: [{ type: "text", text: "74.6" }] } });
    expect(seen[2]).toEqual({ type: "view_update", id: "v2", cancelled: "the call failed" });
    expect(seen[3]).toEqual({ type: "view_closed", id: "v1" });
    host.close();
  });

  it("resolves a view call on its view_result and ignores a result for a call it did not make", async () => {
    const { host, socket } = connect();
    socket.receive({ ...WELCOME, features: ["mcp-apps"] });
    const pending = host.views!.call("v1", "tools/call", { name: "disk", arguments: {} });
    const call = sentFrames(socket).at(-1)!;
    expect(call).toMatchObject({ type: "view_call", view_id: "v1", method: "tools/call", params: { name: "disk", arguments: {} } });
    socket.receive({ type: "view_result", id: "c999", view_id: "v1", result: "stranger" });
    socket.receive({ type: "view_result", id: call.id, view_id: "v1", result: { content: [] } });
    await expect(pending).resolves.toEqual({ content: [] });
    host.close();
  });

  it("rejects a view call on an error with its id, in the daemon's words, without a stray notice", async () => {
    const { host, events, socket } = connect();
    socket.receive({ ...WELCOME, features: ["mcp-apps"] });
    const pending = host.views!.call("v1", "tools/call", { name: "hidden" });
    socket.receive({ type: "error", id: sentFrames(socket).at(-1)!.id, code: 2, error: "tool is not visible to the app" });
    await expect(pending).rejects.toThrow("tool is not visible to the app");
    expect(events.filter((event) => event.type === "notice")).toEqual([]);
    host.close();
  });

  it("treats a view call the typing guard refused as a refusal: the read-only state, and the reason as the error", async () => {
    const { host, events, socket } = connect();
    socket.receive({ ...WELCOME, features: ["mcp-apps"], typing: { allowed: true } });
    const pending = host.views!.call("v1", "tools/call", { name: "disk" });
    socket.receive({ type: "error", id: sentFrames(socket).at(-1)!.id, code: 6, error: "view_call refused", reason: "session_descendant" });
    await expect(pending).rejects.toThrow(/started by an agent session/);
    expect(events.filter((event) => event.type === "typing").at(-1)).toEqual({ type: "typing", typing: { allowed: false, reason: "session_descendant" } });
    host.close();
  });

  it("sends view_close with the view id, and rejects calls still pending when the socket drops", async () => {
    const { host, socket } = connect();
    socket.receive({ ...WELCOME, features: ["mcp-apps"] });
    host.views!.close("v1");
    expect(sentFrames(socket).at(-1)).toMatchObject({ type: "view_close", view_id: "v1" });
    const pending = host.views!.call("v1", "resources/read", { uri: "ui://x" });
    socket.drop();
    await expect(pending).rejects.toThrow("The daemon closed the connection.");
    host.close();
  });
});

describe("the passkey ceremony", () => {
  afterEach(() => vi.unstubAllGlobals());

  const LOCKED = { allowed: false, reason: "passkey_required" };
  const FEATURES = { ...WELCOME, features: ["typing-guard", "passkey"] };
  const OPTIONS = { publicKey: { rp: { id: "coilyco.dev", name: "aterm" }, user: { id: "AQID", name: "kai", displayName: "Kai" }, challenge: "AQ", rpId: "coilyco.dev" } };
  const credential = { id: "c", rawId: new Uint8Array([1]).buffer, type: "public-key", toJSON: () => ({ id: "made-by-browser" }) };

  function browser(create = vi.fn().mockResolvedValue(credential), get = vi.fn().mockResolvedValue(credential)) {
    vi.stubGlobal("navigator", { credentials: { create, get } });
    vi.stubGlobal("isSecureContext", true);
    vi.stubGlobal("location", { hostname: "coilyco.dev" });
    return { create, get };
  }
  const lastSent = (socket: StubSocket) => sentFrames(socket).at(-1)!;
  const typings = (events: HostEvent[]) => events.filter((event) => event.type === "typing");

  it("offers the channel only when the welcome lists passkey, and reads the standing off a locked welcome", () => {
    const none = connect();
    none.socket.receive(WELCOME);
    expect(none.host.passkey).toBeUndefined();
    none.host.close();

    const { host, events, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, passkey: "unenrolled" } });
    expect(host.passkey).toBeDefined();
    expect(typings(events)).toEqual([{ type: "typing", typing: { ...LOCKED, passkey: "unenrolled" } }]);
    host.close();
  });

  it("keeps the standing when a refusal frame arrives without it, and takes a typing push as the new state", () => {
    const { host, events, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, passkey: "enrolled" } });
    socket.receive({ type: "error", id: "c9", code: 6, error: "input refused", reason: "passkey_required" });
    expect(typings(events).at(-1)).toEqual({ type: "typing", typing: { ...LOCKED, passkey: "enrolled" } });
    socket.receive({ type: "typing", typing: { allowed: true } });
    expect(typings(events).at(-1)).toEqual({ type: "typing", typing: { allowed: true } });
    host.close();
  });

  it("enrolls: begin with the code, create in the browser, finish with the credential, resolve on passkey_enrolled", async () => {
    const { create } = browser();
    const { host, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, passkey: "unenrolled" } });
    const done = host.passkey!.enroll("ABCD-1234");
    const begin = lastSent(socket);
    expect(begin).toMatchObject({ type: "passkey_enroll_begin", enroll_code: "ABCD-1234" });
    socket.receive({ type: "passkey_enroll_options", id: begin.id, options: OPTIONS });
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("passkey_enroll_finish"));
    const finish = lastSent(socket);
    expect(finish.credential).toEqual({ id: "made-by-browser" });
    expect(create).toHaveBeenCalledOnce();
    socket.receive({ type: "passkey_enrolled", id: finish.id });
    await expect(done).resolves.toBeUndefined();
    host.close();
  });

  it("shows the daemon's own words for a wrong code, and does not claim the code is spent", async () => {
    browser();
    const { host, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, passkey: "unenrolled" } });
    const done = host.passkey!.enroll("WRONG");
    socket.receive({ type: "error", id: lastSent(socket).id, code: 2, error: "that is not the enrollment code" });
    await expect(done).rejects.toThrow(/^that is not the enrollment code$/);
    host.close();
  });

  it("says the code is used up when the browser ends the ceremony after the daemon took it", async () => {
    browser(vi.fn().mockRejectedValue(Object.assign(new Error("x"), { name: "NotAllowedError" })));
    const { host, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, passkey: "unenrolled" } });
    const done = host.passkey!.enroll("ABCD-1234");
    socket.receive({ type: "passkey_enroll_options", id: lastSent(socket).id, options: OPTIONS });
    await expect(done).rejects.toThrow(/closed or timed out.*That code is used up/);
    host.close();
  });

  it("sends no code at all when this browser cannot run a ceremony", async () => {
    vi.stubGlobal("navigator", {});
    const { host, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, passkey: "unenrolled" } });
    const before = socket.sent.length;
    await expect(host.passkey!.enroll("ABCD-1234")).rejects.toThrow(/cannot make or use passkeys/);
    expect(socket.sent.length).toBe(before);
    host.close();
  });

  it("asserts: begin, get in the browser, finish, resolve on passkey_asserted", async () => {
    const { get } = browser();
    const { host, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, passkey: "enrolled" } });
    const done = host.passkey!.assert();
    const begin = lastSent(socket);
    expect(begin.type).toBe("passkey_assert_begin");
    socket.receive({ type: "passkey_assert_options", id: begin.id, options: OPTIONS });
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("passkey_assert_finish"));
    const finish = lastSent(socket);
    expect(finish.credential).toEqual({ id: "made-by-browser" });
    expect(get).toHaveBeenCalledOnce();
    socket.receive({ type: "passkey_asserted", id: finish.id });
    await expect(done).resolves.toBeUndefined();
    host.close();
  });

  it("rejects a failed assertion in the daemon's words, so the person can begin again", async () => {
    browser();
    const { host, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, passkey: "enrolled" } });
    const done = host.passkey!.assert();
    socket.receive({ type: "passkey_assert_options", id: lastSent(socket).id, options: OPTIONS });
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("passkey_assert_finish"));
    socket.receive({ type: "error", id: lastSent(socket).id, code: 2, error: "the assertion did not verify" });
    await expect(done).rejects.toThrow("the assertion did not verify");
    host.close();
  });
});

// A daemon restart: holders keep every seat alive and the daemon is back in seconds.
describe("riding out a daemon restart", () => {
  const SEATS = {
    type: "sessions",
    sessions: [
      { name: "s1", role: "frontend-eng", identity: "Imp-Dragonfly", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 },
      { name: "s2", role: "scientist", identity: "Frog-Ox", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 },
    ],
    terminals: [{ name: "t1" }],
  };
  const reconnecting = (events: HostEvent[]) => events.filter((event) => event.type === "reconnecting");
  const kinds = (socket: StubSocket) => sentFrames(socket).map((frame) => frame.type);

  function answering(version = "0.443.0", features = ["terminals"]) {
    vi.useFakeTimers();
    vi.spyOn(Math, "random").mockReturnValue(0.5);
    StubSocket.all = [];
    const dialed = connect();
    dialed.socket.receive({ ...WELCOME, version, features });
    dialed.socket.receive(SEATS);
    return dialed;
  }

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it("redials with no click, says so, and never reports the host closed", () => {
    const { host, events, socket } = answering();
    socket.drop();
    expect(reconnecting(events)).toEqual([{ type: "reconnecting", attempt: 1, retryAt: Date.now() + 1000 }]);
    expect(StubSocket.all).toHaveLength(1);
    vi.advanceTimersByTime(1000);
    expect(StubSocket.all).toHaveLength(2);
    expect(reconnecting(events).at(-1)).toEqual({ type: "reconnecting", attempt: 1, retryAt: null });
    expect(events.some((event) => event.type === "closed")).toBe(false);
    host.close();
  });

  it("waits 1, 2, 4 seconds while the daemon stays down, then starts over once it answers", () => {
    const { host, events, socket } = answering();
    const start = Date.now();
    socket.drop();
    vi.advanceTimersByTime(1000);
    StubSocket.last.drop();
    vi.advanceTimersByTime(2000);
    StubSocket.last.drop();
    // Dials start at 1 s and 3 s, so the three waits end at 1 s, 3 s and 7 s.
    const due = reconnecting(events).flatMap((event) => (event.type === "reconnecting" && event.retryAt !== null ? [event.retryAt - start] : []));
    expect(due).toEqual([1000, 3000, 7000]);
    vi.advanceTimersByTime(4000);
    StubSocket.last.opened();
    StubSocket.last.receive({ ...WELCOME, version: "0.443.0" });
    vi.setSystemTime(Date.now() + 30_000);
    StubSocket.last.drop();
    expect(reconnecting(events).at(-1)).toMatchObject({ attempt: 1, retryAt: Date.now() + 1000 });
    host.close();
  });

  // Each welcome costs accounts an unlock, so a link that welcomes and drops at once must
  // not redial every second (COI-5857).
  it("keeps growing the wait while a link welcomes and drops again within 30 seconds", () => {
    const { host, events, socket } = answering();
    const waits: number[] = [];
    const wait = () => {
      const last = reconnecting(events).filter((event) => event.type === "reconnecting" && event.retryAt !== null).at(-1);
      return last && last.type === "reconnecting" && last.retryAt !== null ? last.retryAt - Date.now() : -1;
    };
    socket.drop();
    for (let flap = 0; flap < 4; flap++) {
      const next = wait();
      waits.push(next);
      vi.advanceTimersByTime(next);
      StubSocket.last.opened();
      StubSocket.last.receive({ ...WELCOME, version: "0.443.0" });
      vi.advanceTimersByTime(500);
      StubSocket.last.drop();
    }
    expect(waits).toEqual([1000, 2000, 4000, 8000]);
    host.close();
  });

  describe("a seat's screen is kept to resume from", () => {
    const text = (event: HostEvent) => (event.type === "output" && typeof event.data !== "string" ? new TextDecoder().decode(event.data) : "");
    const outputs = (events: HostEvent[]) => events.flatMap((event) => (event.type === "output" ? [text(event)] : []));
    const attaches = (socket: StubSocket) => sentFrames(socket).filter((frame) => frame.type === "attach" && frame.session === "s1");

    it("asks a first open for the whole screen, then a reopen only for what came after, drawing what it held on the host's answer", () => {
      const { host, events, socket } = answering();
      host.attach("s1", 30, 100);
      expect(attaches(socket).at(-1)).not.toHaveProperty("offset");
      socket.receive({ type: "output", session: "s1", data: btoa("screen one "), offset: 100 });
      socket.receive({ type: "output", session: "s1", data: btoa("two"), offset: 111 });
      host.detach("s1");
      events.length = 0;
      host.attach("s1", 30, 100);
      expect(outputs(events), "nothing is drawn before the host answers").toEqual([]);
      expect(attaches(socket).at(-1)).toMatchObject({ replay: true, offset: 114 });
      socket.receive({ type: "attached", session: "s1" });
      expect(outputs(events), "a host without pty-size answers with attached").toEqual(["screen one two"]);
      socket.receive({ type: "output", session: "s1", data: btoa(" three"), offset: 114 });
      expect(outputs(events).at(-1)).toBe(" three");
      host.close();
    });

    it("on a pty-size host, draws what it held only after the host's size (COI-3839)", () => {
      const { host, events, socket } = answering("0.443.0", ["terminals", "pty-size"]);
      host.attach("s1", 30, 100);
      socket.receive({ type: "output", session: "s1", data: btoa("held"), offset: 0 });
      host.detach("s1");
      events.length = 0;
      host.attach("s1", 30, 100);
      socket.receive({ type: "attached", session: "s1" });
      expect(outputs(events), "a new xterm is still at its default size").toEqual([]);
      socket.receive({ type: "size", session: "s1", rows: 44, cols: 159 });
      expect(events.filter((event) => event.type === "size" || event.type === "output").map((event) => event.type)).toEqual(["size", "output"]);
      expect(outputs(events)).toEqual(["held"]);
      host.close();
    });

    // What a new xterm shows after these events, applied as Terminal.svelte applies them.
    function drawn(events: HostEvent[]): Promise<string[]> {
      vi.useRealTimers();
      const term = new Terminal({ cols: 80, rows: 24, allowProposedApi: true });
      for (const event of events) {
        if (event.type === "size") afterQueued(term, "sizing", () => term.resize(event.cols, event.rows));
        else if (event.type === "output") term.write(event.data);
        else if (event.type === "output_reset") afterQueued(term, "clearing", () => term.reset());
      }
      const buffer = term.buffer.active;
      return new Promise((done) => term.write("", () => done(Array.from({ length: buffer.length }, (_, row) => buffer.getLine(row)?.translateToString(true) ?? ""))));
    }

    it("redraws what it held at the sizes it was drawn at (COI-3246)", async () => {
      const { host, events, socket } = answering("0.443.0", ["terminals", "pty-size"]);
      // The NULs stand where the host took a terminal query out of a replay.
      const block = `wide one ${".".repeat(55)}\0\0\0\0\r\nwide two ${".".repeat(55)}\r\n`;
      // Drawn, then redrawn in place, all at 80 columns. At 40 each line folds in two.
      const wide = `header\r\n${block}\r\x1b[2A\x1b[J${block}`;
      const narrow = "\r\x1b[4A\x1b[Jnarrow one\r\nnarrow two\r\n";
      host.attach("s1", 24, 80);
      socket.receive({ type: "size", session: "s1", rows: 24, cols: 80 });
      socket.receive({ type: "output", session: "s1", data: btoa(wide), offset: 0 });
      socket.receive({ type: "size", session: "s1", rows: 24, cols: 40 });
      socket.receive({ type: "output", session: "s1", data: btoa(narrow), offset: wide.length });
      const live = events.slice();
      host.detach("s1");
      events.length = 0;
      host.attach("s1", 24, 40);
      socket.receive({ type: "size", session: "s1", rows: 24, cols: 40 });
      const again = events.slice();
      host.close();
      const shown = await drawn(live);
      expect(shown.filter(Boolean)).toEqual(["header", "narrow one", "narrow two"]);
      expect(await drawn(again)).toEqual(shown);
    });

    it("clears the screen when what the host sends does not join what was drawn", () => {
      const { host, events, socket } = answering();
      host.attach("s1", 30, 100);
      socket.receive({ type: "output", session: "s1", data: btoa("old"), offset: 0 });
      host.detach("s1");
      host.attach("s1", 30, 100);
      events.length = 0;
      socket.receive({ type: "output", session: "s1", data: btoa("fresh"), offset: 9000 });
      expect(events.map((event) => event.type)).toEqual(["output_reset", "output"]);
      host.close();
    });

    it("starts over for a seat that restarted, and asks for the whole screen when the pane stayed blank", () => {
      const { host, socket } = answering();
      host.attach("s1", 30, 100);
      socket.receive({ type: "output", session: "s1", data: btoa("x"), offset: 0 });
      host.replay("s1");
      expect(attaches(socket).at(-1)).not.toHaveProperty("offset");
      host.detach("s1");
      socket.receive({ type: "output", session: "s1", data: btoa("y"), offset: 5 });
      socket.receive({ ...SEATS, sessions: SEATS.sessions.map((view) => (view.name === "s1" ? { ...view, started: "later", pid: 7 } : view)) });
      host.attach("s1", 30, 100);
      expect(attaches(socket).at(-1)).not.toHaveProperty("offset");
      host.close();
    });

    it("resumes a reconnect from the offset too", () => {
      const { host, socket } = answering();
      host.attach("s1", 30, 100);
      socket.receive({ type: "output", session: "s1", data: btoa("held"), offset: 40 });
      socket.drop();
      vi.advanceTimersByTime(1000);
      const again = StubSocket.last;
      again.receive({ ...WELCOME, version: "0.443.0" });
      again.receive(SEATS);
      expect(attaches(again).at(-1)).toMatchObject({ replay: true, offset: 44 });
      host.close();
    });
  });

  it("attaches the open seat again with replay at its last size, and only watches the rest", () => {
    const { host, events, socket } = answering();
    host.attach("s1", 30, 100);
    host.resize("s1", 40, 120);
    host.attach("t1", 20, 80);
    socket.drop();
    vi.advanceTimersByTime(1000);
    const again = StubSocket.last;
    again.opened();
    expect(kinds(again)).toEqual(["hello", "subscribe", "roster"]);
    again.receive({ ...WELCOME, version: "0.443.0" });
    expect(events.at(-1)).toEqual({ type: "features", terminals: false, daemonVersion: "0.443.0" });
    expect(events.filter((event) => event.type === "reconnected")).toEqual([{ type: "reconnected", newerBuild: false }]);
    expect(kinds(again)).toEqual(["hello", "subscribe", "roster"]);
    again.receive(SEATS);
    const attaches = sentFrames(again).filter((frame) => frame.type === "attach");
    expect(attaches).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ session: "s1", replay: true, rows: 40, cols: 120 }),
        expect.objectContaining({ session: "t1", replay: true, rows: 20, cols: 80 }),
        expect.objectContaining({ session: "s2", replay: false }),
      ]),
    );
    expect(attaches).toHaveLength(3);
    host.close();
  });

  it("does not attach a seat the restarted daemon no longer lists", () => {
    const { host, socket } = answering();
    host.attach("s1", 30, 100);
    socket.drop();
    vi.advanceTimersByTime(1000);
    StubSocket.last.receive({ ...WELCOME, version: "0.443.0" });
    StubSocket.last.receive({ ...SEATS, sessions: [SEATS.sessions[1]], terminals: [] });
    const asked = sentFrames(StubSocket.last).filter((frame) => frame.type === "attach");
    expect(asked.map((frame) => frame.session)).toEqual(["s2"]);
    host.close();
  });

  it("drops what was typed into the dead link instead of landing it after the redial", () => {
    const { host, socket } = answering();
    socket.drop();
    host.input("s1", "rm -rf build\r");
    host.launch("frontend-eng", "claude");
    vi.advanceTimersByTime(1000);
    StubSocket.last.receive({ ...WELCOME, version: "0.443.0" });
    StubSocket.last.receive(SEATS);
    expect(kinds(StubSocket.last)).not.toContain("input");
    expect(kinds(StubSocket.last)).not.toContain("launch");
    expect(StubSocket.all[0]!.sent.some((line) => line.includes("rm -rf"))).toBe(false);
    host.close();
  });

  it("offers a reload only when the daemon that came back is a newer build", () => {
    const same = answering("0.443.0");
    same.socket.drop();
    vi.advanceTimersByTime(1000);
    StubSocket.last.receive({ ...WELCOME, version: "0.443.0" });
    expect(same.events.filter((event) => event.type === "reconnected")).toEqual([{ type: "reconnected", newerBuild: false }]);
    same.host.close();
    vi.restoreAllMocks();
    vi.useRealTimers();

    const upgraded = answering("0.443.0");
    upgraded.socket.drop();
    vi.advanceTimersByTime(1000);
    StubSocket.last.receive({ ...WELCOME, version: "0.444.0" });
    expect(upgraded.events.filter((event) => event.type === "reconnected")).toEqual([{ type: "reconnected", newerBuild: true }]);
    upgraded.host.close();
  });

  it("dials now on retry, and ignores a retry while a dial is already out", () => {
    const { host, events, socket } = answering();
    socket.drop();
    host.retry();
    expect(StubSocket.all).toHaveLength(2);
    expect(reconnecting(events).at(-1)).toMatchObject({ retryAt: null });
    host.retry();
    expect(StubSocket.all).toHaveLength(2);
    host.close();
  });

  it("gives up on a dial that never answers instead of waiting on it", () => {
    const { host, socket } = answering();
    socket.drop();
    vi.advanceTimersByTime(1000);
    const hung = StubSocket.last;
    const closed = vi.spyOn(hung, "close");
    vi.advanceTimersByTime(9999);
    expect(closed).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(closed).toHaveBeenCalledTimes(1);
    host.close();
  });

  it("stops for good when the daemon comes back speaking something else", () => {
    const { host, events, socket } = answering();
    socket.drop();
    vi.advanceTimersByTime(1000);
    StubSocket.last.receive({ type: "welcome", format: "aterm.daemon.v9" });
    expect(events.at(-1)).toEqual({ type: "closed", reason: "The daemon speaks aterm.daemon.v9." });
    StubSocket.last.drop();
    vi.advanceTimersByTime(120_000);
    expect(StubSocket.all).toHaveLength(2);
    host.close();
  });

  it("reports a host that never answered as closed, and does not redial it", () => {
    vi.useFakeTimers();
    StubSocket.all = [];
    const { host, events, socket } = connect();
    socket.drop();
    expect(events.at(-1)).toEqual({ type: "closed", reason: "The daemon closed the connection." });
    vi.advanceTimersByTime(120_000);
    expect(StubSocket.all).toHaveLength(1);
    host.close();
  });

  it("stops redialing when the page closes the connection", () => {
    const { host, socket } = answering();
    socket.drop();
    host.close();
    vi.advanceTimersByTime(120_000);
    expect(StubSocket.all).toHaveLength(1);
  });

  it("ignores a late frame from the socket it already replaced", () => {
    const { host, events, socket } = answering();
    socket.drop();
    vi.advanceTimersByTime(1000);
    const before = events.length;
    socket.receive({ type: "message", message: { id: "a", from: "x y", target: "z", state: "queued" } });
    socket.drop();
    expect(events.length).toBe(before);
    expect(reconnecting(events).filter((event) => event.type === "reconnecting" && event.retryAt !== null)).toHaveLength(1);
    host.close();
  });
});

describe("typed input that goes nowhere", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  const refused = (events: HostEvent[]) => events.filter((event) => event.type === "input_refused");
  const lastId = (socket: StubSocket) => (JSON.parse(socket.sent.at(-1)!) as { id: string }).id;

  it("says so in the daemon's words when an error answers typed input and no lock explains it", () => {
    const { host, events, socket } = connect();
    socket.receive({ ...WELCOME, typing: { allowed: true } });
    host.input("seat", "hello");
    socket.receive({ type: "error", id: lastId(socket), code: 1, error: 'not attached to "seat"' });
    expect(refused(events)).toEqual([{ type: "input_refused", text: 'Not sent. not attached to "seat"' }]);
    host.close();
  });

  it("names a raw input frame with the caller's id only when the host lists input_id", () => {
    const frameOf = (socket: StubSocket) => JSON.parse(socket.sent.at(-1)!) as { type: string; input_id?: string };
    const old = connect();
    old.socket.receive({ ...WELCOME, typing: { allowed: true } });
    old.host.input("seat", "hello", "input-0001-0");
    expect(frameOf(old.socket)).not.toHaveProperty("input_id");
    old.host.close();
    const { host, socket } = connect();
    socket.receive({ ...WELCOME, features: ["input_id"], typing: { allowed: true } });
    host.input("seat", "hello", "input-0001-0");
    expect(frameOf(socket)).toMatchObject({ type: "input", input_id: "input-0001-0" });
    host.input("seat", "again");
    expect(frameOf(socket)).not.toHaveProperty("input_id");
    host.close();
  });

  it("leaves a refusal the lock already shows to the lock", () => {
    const { host, events, socket } = connect();
    socket.receive({ ...WELCOME, typing: { allowed: true } });
    host.input("seat", "hello");
    socket.receive({ type: "error", id: lastId(socket), code: 6, error: "assert this device's passkey before it types", reason: "passkey_required" });
    expect(refused(events)).toEqual([]);
    expect(typings(events).at(-1)).toEqual({ type: "typing", typing: { allowed: false, reason: "passkey_required" } });
    host.close();
  });

  it("ignores an error that names nothing typed", () => {
    const { host, events, socket } = connect();
    socket.receive({ ...WELCOME, typing: { allowed: true } });
    host.input("seat", "hello");
    socket.receive({ type: "error", id: "c999", code: 1, error: "unrelated" });
    expect(refused(events)).toEqual([]);
    host.close();
  });

  it("reports input lost to a closed socket instead of dropping it unseen", () => {
    vi.useFakeTimers();
    const { host, events, socket } = connect();
    socket.receive({ ...WELCOME, typing: { allowed: true } });
    socket.drop();
    const before = socket.sent.length;
    host.input("seat", "hello");
    expect(socket.sent.length).toBe(before);
    expect(refused(events)).toEqual([{ type: "input_refused", text: expect.stringMatching(/^Not sent\./) }]);
    host.close();
  });

  // a send into a link that died silently looked sent and could vanish.
  describe("a send the host never confirmed", () => {
    const unconfirmed = (events: HostEvent[]) => events.filter((event) => event.type === "input_unconfirmed");
    const lists = (socket: StubSocket) => socket.sent.map((line) => JSON.parse(line)).filter((frame) => frame.type === "list");

    function typed() {
      vi.useFakeTimers();
      vi.spyOn(Math, "random").mockReturnValue(0.5);
      const dialed = connect();
      dialed.socket.receive({ ...WELCOME, typing: { allowed: true } });
      dialed.host.input("seat", "hello\r");
      return dialed;
    }

    afterEach(() => vi.restoreAllMocks());

    it("asks the link right after a send, and a reply to that ask confirms it", () => {
      const { host, events, socket } = typed();
      vi.advanceTimersByTime(400);
      expect(lists(socket)).toHaveLength(1);
      socket.receive({ type: "sessions", id: lists(socket)[0].id, sessions: [] });
      socket.drop();
      expect(unconfirmed(events)).toEqual([]);
      host.close();
    });

    it("names the seat whose send was unconfirmed when the socket closes", () => {
      const { host, events, socket } = typed();
      const at = Date.now();
      socket.drop();
      expect(unconfirmed(events)).toEqual([{ type: "input_unconfirmed", session: "seat", since: at }]);
      host.close();
    });

    it("declares a silent link dead within seconds of a send, not at the next refresh", () => {
      const { host, events } = typed();
      vi.advanceTimersByTime(8400 + 500);
      expect(unconfirmed(events)).toHaveLength(1);
      expect(events.some((event) => event.type === "reconnecting")).toBe(true);
      host.close();
    });

    // A phone locked right after a send freezes its timers. Its clock does not stop.
    it("times the wait from the ask, so a page frozen right after a send is not dropped on return", () => {
      const { host, events, socket } = typed();
      vi.setSystemTime(Date.now() + 31_000);
      vi.advanceTimersByTime(500);
      expect(lists(socket)).toHaveLength(1);
      expect(events.some((event) => event.type === "reconnecting")).toBe(false);
      socket.receive({ type: "sessions", id: lists(socket)[0].id, sessions: [] });
      vi.advanceTimersByTime(9000);
      expect(unconfirmed(events)).toEqual([]);
      expect(events.some((event) => event.type === "reconnecting")).toBe(false);
      host.close();
    });

    it("counts a frame that is no reply as no proof", () => {
      const { host, events, socket } = typed();
      socket.receive({ type: "output", session: "seat", data: "" });
      socket.drop();
      expect(unconfirmed(events)).toHaveLength(1);
      host.close();
    });
  });
});

describe("the passkey flag", () => {
  afterEach(() => vi.unstubAllGlobals());
  const flags = (events: HostEvent[]) => events.filter((event) => event.type === "passkey");

  it("says whether the welcome lists passkey, and replays it to a later subscriber", () => {
    const { host, events, socket } = connect();
    socket.receive({ ...WELCOME, features: ["typing-guard", "passkey"] });
    expect(flags(events)).toEqual([{ type: "passkey", available: true }]);
    const late: HostEvent[] = [];
    host.subscribe((event) => late.push(event));
    expect(flags(late)).toEqual([{ type: "passkey", available: true }]);
    host.close();
  });

  it("says no for a daemon that lists no passkey", () => {
    const { host, events, socket } = connect();
    socket.receive({ ...WELCOME, features: ["typing-guard"] });
    expect(flags(events)).toEqual([{ type: "passkey", available: false }]);
    host.close();
  });
});

describe("pty-size", () => {
  afterEach(() => vi.unstubAllGlobals());
  const SIZED = { ...WELCOME, features: ["pty-size"] };
  const frames = (socket: StubSocket) => socket.sent.map((line) => JSON.parse(line) as Record<string, unknown>);
  const attaches = (socket: StubSocket) => frames(socket).filter((frame) => frame.type === "attach" && frame.rows !== undefined);

  it("says a terminal pans only when the welcome lists pty-size", () => {
    const { host, socket } = connect();
    socket.receive(SIZED);
    host.attach("seat", 28, 47);
    expect(host.ptySize).toBe(true);
    expect(attaches(socket).at(-1)).toMatchObject({ rows: 28, cols: 47, scales: true });
    host.close();
  });

  it("keeps today's frames on a daemon that does not size the PTY", () => {
    const { host, socket } = connect();
    socket.receive(WELCOME);
    host.attach("seat", 28, 47);
    expect(host.ptySize).toBe(false);
    expect(attaches(socket).at(-1)).not.toHaveProperty("scales");
    host.close();
  });

  it("adds it to an attach queued before the welcome, once the welcome lists pty-size", () => {
    const { host, socket } = connect();
    host.attach("seat", 28, 47);
    expect(socket.sent).toEqual([]);
    socket.receive(SIZED);
    expect(attaches(socket)).toEqual([expect.objectContaining({ rows: 28, cols: 47, scales: true })]);
    host.close();
  });

  it("says focus only to a daemon that sizes the PTY, and never queues it (COI-4197)", () => {
    const { host, socket } = connect();
    host.focus("seat");
    expect(frames(socket).filter((frame) => frame.type === "focus")).toEqual([]);
    socket.receive(WELCOME);
    host.focus("seat");
    expect(frames(socket).filter((frame) => frame.type === "focus")).toEqual([]);
    socket.receive(SIZED);
    host.focus("seat");
    expect(frames(socket).filter((frame) => frame.type === "focus")).toEqual([expect.objectContaining({ session: "seat" })]);
    host.close();
  });

  it("stops saying focus, with no notice, once the daemon answers it with an error", () => {
    const { host, socket, events } = connect();
    socket.receive(SIZED);
    host.focus("seat");
    const sent = frames(socket).find((frame) => frame.type === "focus")!;
    socket.receive({ type: "error", id: sent.id, error: 'unknown frame type "focus"' });
    host.focus("seat");
    expect(frames(socket).filter((frame) => frame.type === "focus")).toHaveLength(1);
    expect(events.filter((event) => event.type === "notice")).toEqual([]);
    host.close();
  });

  it("never claims a box for a seat that is only watched", () => {
    const { host, socket } = connect();
    socket.receive(SIZED);
    socket.receive({ type: "sessions", sessions: [{ name: "seat", role: "r", identity: "i", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 }] });
    const watch = frames(socket).find((frame) => frame.type === "attach" && frame.session === "seat");
    expect(watch).toMatchObject({ replay: false });
    expect(watch).not.toHaveProperty("scales");
    expect(watch).not.toHaveProperty("rows");
    host.close();
  });

  it("carries the box and the claim again when a terminal is re-attached after a redial", () => {
    vi.useFakeTimers();
    const { host, socket } = connect();
    socket.receive({ ...SIZED, features: ["pty-size"] });
    host.attach("seat", 28, 47);
    socket.drop();
    vi.advanceTimersByTime(60_000);
    const next = StubSocket.last;
    next.receive({ ...SIZED, features: ["pty-size"] });
    next.receive({ type: "sessions", sessions: [{ name: "seat", role: "r", identity: "i", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 }] });
    expect(attaches(next).at(-1)).toMatchObject({ rows: 28, cols: 47, scales: true, replay: true });
    host.close();
    vi.useRealTimers();
  });

  it("turns a size frame into an event for that seat, and ignores one with no size", () => {
    const { host, events, socket } = connect();
    socket.receive(SIZED);
    socket.receive({ type: "size", session: "seat", rows: 50, cols: 200 });
    socket.receive({ type: "size", session: "seat" });
    expect(events.filter((event) => event.type === "size")).toEqual([{ type: "size", sessionId: "seat", rows: 50, cols: 200 }]);
    host.close();
  });
});

describe("the device key", () => {
  afterEach(() => vi.unstubAllGlobals());

  const LOCKED = { allowed: false, reason: "passkey_required" };
  const FEATURES = { ...WELCOME, features: ["typing-guard", "device-key"] };
  const lastSent = (socket: StubSocket) => sentFrames(socket).at(-1)!;
  const kinds = (socket: StubSocket) => sentFrames(socket).map((frame) => frame.type);

  function plugin(overrides: Record<string, unknown> = {}) {
    const answers: Record<string, unknown> = {
      status: { enrolled: false, key_id: null, biometric: "ready" },
      enroll: { key_id: "k1", public_key: "PUB", attestation: ["LEAF", "INTERMEDIATE", "ROOT"] },
      sign: { key_id: "k1", signature: "SIG" },
      ...overrides,
    };
    const invoke = vi.fn(async (command: string) => {
      const answer = answers[command.replace("plugin:devicekey|", "")];
      if (answer instanceof Error) throw answer;
      return answer;
    });
    vi.stubGlobal("__TAURI__", { core: { invoke } });
    return invoke;
  }

  it("offers the channel only when the welcome lists device-key, and says so as an event", () => {
    const none = connect();
    none.socket.receive(WELCOME);
    expect(none.host.deviceKey).toBeUndefined();
    expect(none.events.filter((event) => event.type === "device_key")).toEqual([{ type: "device_key", available: false }]);
    none.host.close();

    const { host, events, socket } = connect();
    socket.receive(FEATURES);
    expect(host.deviceKey).toBeDefined();
    expect(events.filter((event) => event.type === "device_key")).toEqual([{ type: "device_key", available: true }]);
    host.close();
  });

  it("reads the device key standing off the typing frames, and keeps it when a refusal omits it", () => {
    const { host, events, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, device_key: "enrolled" } });
    socket.receive({ type: "error", id: "c9", code: 6, error: "refused", reason: "passkey_required" });
    const typing = events.filter((event) => event.type === "typing");
    expect(typing.at(-1)).toEqual({ type: "typing", typing: { ...LOCKED, deviceKey: "enrolled" } });
    host.close();
  });

  it("enrolls: asks the phone first, spends the code, enrolls on the challenge, finishes, then asserts at once", async () => {
    // After enrolling the phone reports its key, as the real plugin does.
    const invoke = plugin();
    invoke.mockImplementation(async (command: string) => {
      if (command.endsWith("status")) return enrolledNow ? { enrolled: true, key_id: "k1", biometric: "ready" } : { enrolled: false, key_id: null, biometric: "ready" };
      if (command.endsWith("enroll")) {
        enrolledNow = true;
        return { key_id: "k1", public_key: "PUB", attestation: ["LEAF", "INTERMEDIATE", "ROOT"] };
      }
      return { key_id: "k1", signature: "SIG" };
    });
    let enrolledNow = false;
    const { host, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, device_key: "unenrolled" } });
    const done = host.deviceKey!.enroll("ABCD-1234");
    await vi.waitFor(() => expect(lastSent(socket)).toMatchObject({ type: "device_enroll_begin", enroll_code: "ABCD-1234" }));
    expect(invoke.mock.calls[0]![0]).toBe("plugin:devicekey|status");
    socket.receive({ type: "device_enroll_challenge", id: lastSent(socket).id, challenge: "CHAL" });
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_enroll_finish"));
    expect(invoke).toHaveBeenCalledWith("plugin:devicekey|enroll", { challenge: "CHAL", label: "address:ws://stub" });
    expect(lastSent(socket)).toMatchObject({ public_key: "PUB", attestation: ["LEAF", "INTERMEDIATE", "ROOT"] });
    socket.receive({ type: "device_enrolled", id: lastSent(socket).id, key_id: "k1" });
    await vi.waitFor(() => expect(lastSent(socket)).toMatchObject({ type: "device_assert_begin", key_id: "k1" }));
    socket.receive({ type: "device_assert_challenge", id: lastSent(socket).id, challenge: "CHAL2" });
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_assert_finish"));
    expect(invoke).toHaveBeenCalledWith("plugin:devicekey|sign", { challenge: "CHAL2", prompt: "Unlock Treehouse to type", label: "address:ws://stub" });
    socket.receive({ type: "device_asserted", id: lastSent(socket).id });
    await expect(done).resolves.toBeUndefined();
    host.close();
  });

  it("sends a Mac key's kind and signature with an empty chain, and an Android key's neither", async () => {
    for (const mac of [true, false]) {
      let enrolledNow = false;
      const invoke = plugin();
      invoke.mockImplementation(async (command: string) => {
        if (command.endsWith("status")) return enrolledNow ? { enrolled: true, key_id: "k1", biometric: "ready" } : { enrolled: false, key_id: null, biometric: "ready" };
        if (command.endsWith("enroll")) {
          enrolledNow = true;
          return mac ? { key_id: "k1", public_key: "PUB", attestation: [], attestation_kind: "macos-software", signature: "PROOF" } : { key_id: "k1", public_key: "PUB", attestation: ["LEAF"] };
        }
        return { key_id: "k1", signature: "SIG" };
      });
      const { host, socket } = connect();
      socket.receive(FEATURES);
      void host.deviceKey!.enroll("ABCD-1234").catch(() => undefined);
      await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_enroll_begin"));
      socket.receive({ type: "device_enroll_challenge", id: lastSent(socket).id, challenge: "CHAL" });
      await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_enroll_finish"));
      const sent = lastSent(socket);
      if (mac) expect(sent).toMatchObject({ public_key: "PUB", attestation: [], attestation_kind: "macos-software", signature: "PROOF" });
      else expect(Object.keys(sent)).not.toContain("attestation_kind");
      host.close();
    }
  });

  it("keeps the key and says so when the prompt after enrolling is closed", async () => {
    let enrolledNow = false;
    const invoke = plugin();
    invoke.mockImplementation(async (command: string) => {
      if (command.endsWith("status")) return enrolledNow ? { enrolled: true, key_id: "k1", biometric: "ready" } : { enrolled: false, key_id: null, biometric: "ready" };
      if (command.endsWith("enroll")) {
        enrolledNow = true;
        return { key_id: "k1", public_key: "PUB", attestation: ["LEAF"] };
      }
      throw { code: "cancelled", message: "x" };
    });
    const { host, socket } = connect();
    socket.receive(FEATURES);
    const done = host.deviceKey!.enroll("ABCD-1234");
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_enroll_begin"));
    socket.receive({ type: "device_enroll_challenge", id: lastSent(socket).id, challenge: "CHAL" });
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_enroll_finish"));
    socket.receive({ type: "device_enrolled", id: lastSent(socket).id, key_id: "k1" });
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_assert_begin"));
    socket.receive({ type: "device_assert_challenge", id: lastSent(socket).id, challenge: "CHAL2" });
    await expect(done).rejects.toThrow(/closed the prompt.*Your key is set up/);
    host.close();
  });

  it("never sends a code for a phone that cannot ask for a fingerprint", async () => {
    plugin({ status: { enrolled: false, key_id: null, biometric: "none_enrolled" } });
    const { host, socket } = connect();
    socket.receive(FEATURES);
    await expect(host.deviceKey!.enroll("ABCD-1234")).rejects.toThrow(/Set up a fingerprint or screen lock/);
    expect(kinds(socket)).not.toContain("device_enroll_begin");
    host.close();
  });

  it("says the code is used up when the phone ends the enrollment after the daemon took it", async () => {
    plugin({ enroll: Object.assign(new Error("native"), { code: "cancelled" }) });
    const { host, socket } = connect();
    socket.receive(FEATURES);
    const done = host.deviceKey!.enroll("ABCD-1234");
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_enroll_begin"));
    socket.receive({ type: "device_enroll_challenge", id: lastSent(socket).id, challenge: "CHAL" });
    await expect(done).rejects.toThrow(/That code is used up/);
    host.close();
  });

  it("asserts: names its own key, signs the challenge behind the prompt, and finishes with the signature", async () => {
    const invoke = plugin({ status: { enrolled: true, key_id: "k1", biometric: "ready" } });
    const { host, socket } = connect();
    socket.receive({ ...FEATURES, typing: { ...LOCKED, device_key: "enrolled" } });
    const done = host.deviceKey!.assert();
    await vi.waitFor(() => expect(lastSent(socket)).toMatchObject({ type: "device_assert_begin", key_id: "k1" }));
    socket.receive({ type: "device_assert_challenge", id: lastSent(socket).id, challenge: "CHAL" });
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_assert_finish"));
    expect(invoke).toHaveBeenCalledWith("plugin:devicekey|sign", { challenge: "CHAL", prompt: "Unlock Treehouse to type", label: "address:ws://stub" });
    expect(lastSent(socket)).toMatchObject({ key_id: "k1", signature: "SIG" });
    socket.receive({ type: "device_asserted", id: lastSent(socket).id });
    await expect(done).resolves.toBeUndefined();
    host.close();
  });

  it("picks the phone's key by the store the welcome names, so a second host's enroll leaves this one's alone", async () => {
    const invoke = plugin({ status: { enrolled: true, key_id: "k1", biometric: "ready" } });
    const { host, socket } = connect();
    socket.receive({ ...FEATURES, device_key_domain: "D1", typing: { ...LOCKED, device_key: "enrolled" } });
    const done = host.deviceKey!.assert();
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_assert_begin"));
    expect(invoke).toHaveBeenCalledWith("plugin:devicekey|status", { label: "domain:D1", read: true });
    socket.receive({ type: "device_assert_challenge", id: lastSent(socket).id, challenge: "CHAL" });
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_assert_finish"));
    expect(invoke).toHaveBeenCalledWith("plugin:devicekey|sign", { challenge: "CHAL", prompt: "Unlock Treehouse to type", label: "domain:D1" });
    socket.receive({ type: "device_asserted", id: lastSent(socket).id });
    await expect(done).resolves.toBeUndefined();
    await host.deviceKey!.status();
    expect(invoke).toHaveBeenLastCalledWith("plugin:devicekey|status", { label: "domain:D1" });
    host.close();
  });

  it("says the host forgot this phone's key as a typed failure the panel can act on", async () => {
    plugin({ status: { enrolled: true, key_id: "k1", biometric: "ready" } });
    const { host, socket } = connect();
    socket.receive(FEATURES);
    const done = host.deviceKey!.assert();
    await vi.waitFor(() => expect(lastSent(socket).type).toBe("device_assert_begin"));
    socket.receive({ type: "error", id: lastSent(socket).id, code: 6, error: "no such key", reason: "device_key_unknown" });
    await expect(done).rejects.toMatchObject({ reason: "device_key_unknown", message: expect.stringMatching(/does not know this phone/) });
    host.close();
  });

  it("will not prompt a phone with no key yet, and says there is no plugin outside the app", async () => {
    plugin();
    const { host, socket } = connect();
    socket.receive(FEATURES);
    await expect(host.deviceKey!.assert()).rejects.toThrow(/no key yet/);
    expect(kinds(socket)).not.toContain("device_assert_begin");
    vi.unstubAllGlobals();
    await expect(host.deviceKey!.status()).rejects.toThrow(/no way to hold a key/);
    host.close();
  });
});

describe("a pane that never drew", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("still gets a frame when a listener before it throws", () => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1" });
    host.subscribe(() => {
      throw new Error("an earlier listener broke");
    });
    const seen: HostEvent[] = [];
    host.subscribe((event) => seen.push(event));
    socket.receive({ type: "output", session: "s", data: btoa("hello") });
    expect(seen.filter((event) => event.type === "output")).toHaveLength(1);
    host.close();
  });

  it("asks again for the seat's screen with its own box and no new reference", () => {
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1" });
    host.attach("s", 40, 120);
    socket.sent.length = 0;
    host.replay("s");
    expect(socket.sent.map((line) => JSON.parse(line))).toEqual([expect.objectContaining({ type: "attach", session: "s", replay: true, rows: 40, cols: 120 })]);
    host.detach("s");
    expect(socket.sent.map((line) => JSON.parse(line).type)).toContain("detach");
    host.close();
  });

  it("says what reached it since the attach when it asks again, so a lost replay can be placed", () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1" });
    host.attach("s", 40, 120);
    host.replay("s");
    expect(warn).toHaveBeenLastCalledWith(expect.stringMatching(/^aterm: asking s for its screen again, 0 frame\(s\), 0 byte\(s\) in \d+ ms since the last attach, socket open, 0 queued$/));
    socket.receive({ type: "output", session: "s", data: btoa("hello") });
    host.replay("s");
    expect(warn).toHaveBeenLastCalledWith(expect.stringContaining("1 frame(s), 5 byte(s)"));
    host.detach("s");
    host.replay("s");
    expect(warn).toHaveBeenLastCalledWith(expect.stringContaining("no attach on record"));
    host.close();
  });
});

describe("the image channel", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const png = (bytes = 7) => new Blob([new Uint8Array(bytes).fill(1)], { type: "image/png" });
  const sentUpload = async (socket: StubSocket) => {
    await vi.waitFor(() => expect(socket.sent.some((line) => JSON.parse(line).type === "image_upload")).toBe(true));
    return JSON.parse(socket.sent.find((line) => JSON.parse(line).type === "image_upload") ?? "{}");
  };

  it("offers no channel until the welcome lists the feature, and then the frame's own limit", () => {
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["send-new"] });
    expect(host.images).toBeUndefined();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["image-upload"] });
    expect(host.images?.maxBytes).toBe(3_000_000);
    host.close();
  });

  it("sends the seat and the bytes as base64, with no type, and resolves the path the host names", async () => {
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["image-upload"] });
    const path = host.images?.upload("seat-a", png(3));
    const frame = await sentUpload(socket);
    expect(frame).toMatchObject({ type: "image_upload", session: "seat-a", data: btoa("\x01\x01\x01") });
    expect(frame).not.toHaveProperty("mime");
    socket.receive({ type: "image_uploaded", id: frame.id, session: "seat-a", path: "/tmp/aterm/images/seat-a-1/x.png" });
    await expect(path).resolves.toBe("/tmp/aterm/images/seat-a-1/x.png");
    host.close();
  });

  it("encodes the most one frame carries without overflowing the stack", async () => {
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["image-upload"] });
    void host.images?.upload("seat-a", png(3_000_000)).catch(() => {});
    const frame = await sentUpload(socket);
    expect(frame.data).toHaveLength(4_000_000);
    host.close();
  });

  it("rejects each refusal the daemon names in words a person can act on", async () => {
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["image-upload"] });
    for (const [reason, words] of [
      ["not_an_image", /did not read that as a PNG/],
      ["too_large", /over 3 MB/],
      ["too_many", /older Treehouse/],
      ["session_unknown", /not attached to this seat/],
    ] as const) {
      const before = socket.sent.length;
      const attempt = host.images?.upload("seat-a", png());
      await vi.waitFor(() => expect(socket.sent.length).toBeGreaterThan(before));
      socket.receive({ type: "error", id: JSON.parse(socket.sent.at(-1) ?? "{}").id, code: 3, error: "daemon words", reason });
      await expect(attempt).rejects.toThrow(words);
    }
    host.close();
  });

  it("reads a refusal by the typing guard as read-only, the same as typed input", async () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["image-upload"], typing: { allowed: true } });
    const attempt = host.images?.upload("seat-a", png());
    const frame = await sentUpload(socket);
    socket.receive({ type: "error", id: frame.id, code: 6, error: "refused", reason: "passkey_required" });
    await expect(attempt).rejects.toThrow();
    expect(typings(events).at(-1)).toMatchObject({ typing: { allowed: false, reason: "passkey_required" } });
    host.close();
  });

  it("fails an upload the connection dropped under, instead of waiting for a reply that cannot come", async () => {
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["image-upload"] });
    const attempt = host.images?.upload("seat-a", png());
    await sentUpload(socket);
    socket.drop();
    await expect(attempt).rejects.toThrow(/closed the connection/);
    host.close();
  });

  // a sent image read back by its path, for a device that did not send it.
  it("reads a sent image back only with image-thumb, typed from its bytes, and names a refusal", async () => {
    const { host, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["image-upload"] });
    expect(host.images?.read).toBeUndefined();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["image-upload", "image-thumb"] });
    const path = "/tmp/aterm/images/seat-a-1/x.png";
    const thumb = host.images!.read!("seat-a", path, false);
    await vi.waitFor(() => expect(socket.sent.some((line) => JSON.parse(line).type === "image_thumb")).toBe(true));
    const frame = JSON.parse(socket.sent.find((line) => JSON.parse(line).type === "image_thumb") ?? "{}");
    expect(frame).toMatchObject({ type: "image_thumb", session: "seat-a", path });
    expect(frame).not.toHaveProperty("full");
    socket.receive({ type: "image_thumb", id: frame.id, session: "seat-a", path, data: btoa("\x89PNG\r\n") });
    const blob = await thumb;
    expect(blob.type).toBe("image/png");
    expect(blob.size).toBe(6);

    const gone = host.images!.read!("seat-a", path, true);
    await vi.waitFor(() => expect(JSON.parse(socket.sent.at(-1) ?? "{}")).toMatchObject({ type: "image_thumb", full: true }));
    socket.receive({ type: "error", id: JSON.parse(socket.sent.at(-1) ?? "{}").id, code: 6, error: "daemon words", reason: "image_gone" });
    await expect(gone).rejects.toBeInstanceOf(ImageReadRefused);
    await expect(gone).rejects.toThrow(/no longer holds this image/);
    host.close();
  });
});

describe("the feedback channel", () => {
  const WELCOME = { type: "welcome", format: "aterm.daemon.v1", features: ["feedback"], version: "aos-v0.578.0" };
  const screen = { view: "Host list", host: "this Mac", viewport: { width: 390, height: 844, ratio: 3 }, build: "abc1234", app: true, at: "2026-11-11T10:00:00.000Z" };
  const png = (byte = 1) => new Blob([new Uint8Array(3).fill(byte)], { type: "image/png" });
  const framesOf = (socket: StubSocket, type: string) => socket.sent.map((line) => JSON.parse(line)).filter((frame) => frame.type === type);
  const next = async (socket: StubSocket, type: string, count: number) => {
    await vi.waitFor(() => expect(framesOf(socket, type)).toHaveLength(count));
    return framesOf(socket, type)[count - 1];
  };

  it("is offered only once the welcome lists the feature, and the event says which host it came from", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["send-new"], version: "aos-v0.517.0" });
    expect(host.feedback).toBeUndefined();
    expect(events.filter((event) => event.type === "features").at(-1)).toMatchObject({ daemonVersion: "aos-v0.517.0" });
    expect(events.filter((event) => event.type === "features").at(-1)).not.toHaveProperty("feedback");
    socket.receive(WELCOME);
    expect(host.feedback?.maxBytes).toBe(3_000_000);
    expect(events.filter((event) => event.type === "features").at(-1)).toMatchObject({ feedback: true });
    host.close();
  });

  it("sends a feedback_image per screenshot, then one closing frame whose context is the key screen", async () => {
    const { host, socket } = connect();
    socket.receive(WELCOME);
    const steps: string[] = [];
    const sent = host.feedback!.send({ text: "the card is cut off", context: screen, images: [png(1), png(2)] }, (done, total) => steps.push(`${done}/${total}`));
    const first = await next(socket, "feedback_image", 1);
    expect(first.data).toBe(btoa("\x01\x01\x01"));
    socket.receive({ type: "feedback_image_saved", id: first.id, image: "tok-a" });
    const second = await next(socket, "feedback_image", 2);
    expect(second.data).toBe(btoa("\x02\x02\x02"));
    socket.receive({ type: "feedback_image_saved", id: second.id, image: "tok-b" });
    const closing = await next(socket, "feedback", 1);
    expect(closing).toMatchObject({ text: "the card is cut off", screen, images: ["tok-a", "tok-b"] });
    expect(closing).not.toHaveProperty("context");
    socket.receive({ type: "feedback_saved", id: closing.id, record: "2026-11-11-1000-ab12" });
    await expect(sent).resolves.toBe("2026-11-11-1000-ab12");
    expect(steps).toEqual(["0/2", "1/2", "2/2"]);
    host.close();
  });

  it("takes a note alone, with no image frame", async () => {
    const { host, socket } = connect();
    socket.receive(WELCOME);
    const sent = host.feedback!.send({ text: "just words", context: screen, images: [] });
    const closing = await next(socket, "feedback", 1);
    expect(closing.images).toEqual([]);
    expect(framesOf(socket, "feedback_image")).toHaveLength(0);
    socket.receive({ type: "feedback_saved", id: closing.id, record: "r1" });
    await expect(sent).resolves.toBe("r1");
    host.close();
  });

  it("takes a screenshot alone, with an empty note", async () => {
    const { host, socket } = connect();
    socket.receive(WELCOME);
    const sent = host.feedback!.send({ text: "", context: screen, images: [png()] });
    const image = await next(socket, "feedback_image", 1);
    socket.receive({ type: "feedback_image_saved", id: image.id, image: "tok-a" });
    const closing = await next(socket, "feedback", 1);
    expect(closing).toMatchObject({ text: "", images: ["tok-a"] });
    socket.receive({ type: "feedback_saved", id: closing.id, record: "r2" });
    await expect(sent).resolves.toBe("r2");
    host.close();
  });

  it("words each refusal the daemon names, on the screenshot or the note", async () => {
    const { host, socket } = connect();
    socket.receive(WELCOME);
    for (const [reason, words] of [
      ["not_an_image", /did not read a screenshot as a PNG/],
      ["too_large", /over 3 MB/],
      ["too_many", /4 screenshots in one report/],
    ] as const) {
      const before = framesOf(socket, "feedback_image").length;
      const sent = host.feedback!.send({ text: "x", context: screen, images: [png()] });
      const image = await next(socket, "feedback_image", before + 1);
      socket.receive({ type: "error", id: image.id, code: 6, error: "daemon words", reason });
      await expect(sent).rejects.toThrow(words);
    }
    for (const [reason, words] of [
      ["text_too_long", /8,000 characters/],
      ["passkey_required", /not unlocked typing/],
      ["session_descendant", /not take feedback from inside a seat/],
    ] as const) {
      const before = framesOf(socket, "feedback").length;
      const sent = host.feedback!.send({ text: "x", context: screen, images: [] });
      const closing = await next(socket, "feedback", before + 1);
      socket.receive({ type: "error", id: closing.id, code: 6, error: "daemon words", reason });
      await expect(sent).rejects.toThrow(words);
    }
    host.close();
  });

  it("keeps the tokens through a refusal, so a retry sends only the closing frame", async () => {
    const { host, socket } = connect();
    socket.receive(WELCOME);
    const report = { text: "x".repeat(10), context: screen, images: [png()] };
    const first = host.feedback!.send(report);
    const image = await next(socket, "feedback_image", 1);
    socket.receive({ type: "feedback_image_saved", id: image.id, image: "tok-a" });
    const closing = await next(socket, "feedback", 1);
    socket.receive({ type: "error", id: closing.id, code: 6, error: "refused", reason: "text_too_long" });
    await expect(first).rejects.toThrow(/8,000/);
    const retry = host.feedback!.send(report);
    const again = await next(socket, "feedback", 2);
    expect(again.images).toEqual(["tok-a"]);
    expect(framesOf(socket, "feedback_image"), "the picture was not sent twice").toHaveLength(1);
    socket.receive({ type: "feedback_saved", id: again.id, record: "r3" });
    await expect(retry).resolves.toBe("r3");
    host.close();
  });

  it("sends the pictures again once when the host says a token has gone", async () => {
    const { host, socket } = connect();
    socket.receive(WELCOME);
    const sent = host.feedback!.send({ text: "x", context: screen, images: [png()] });
    const image = await next(socket, "feedback_image", 1);
    socket.receive({ type: "feedback_image_saved", id: image.id, image: "tok-old" });
    const closing = await next(socket, "feedback", 1);
    socket.receive({ type: "error", id: closing.id, code: 6, error: "refused", reason: "image_expired" });
    const reup = await next(socket, "feedback_image", 2);
    socket.receive({ type: "feedback_image_saved", id: reup.id, image: "tok-new" });
    const final = await next(socket, "feedback", 2);
    expect(final.images).toEqual(["tok-new"]);
    socket.receive({ type: "feedback_saved", id: final.id, record: "r4" });
    await expect(sent).resolves.toBe("r4");
    host.close();
  });

  it("says so, in words, when a token goes a second time", async () => {
    const { host, socket } = connect();
    socket.receive(WELCOME);
    const sent = host.feedback!.send({ text: "x", context: screen, images: [png()] });
    for (let round = 1; round <= 2; round += 1) {
      const image = await next(socket, "feedback_image", round);
      socket.receive({ type: "feedback_image_saved", id: image.id, image: `tok-${round}` });
      const closing = await next(socket, "feedback", round);
      socket.receive({ type: "error", id: closing.id, code: 6, error: "refused", reason: "image_expired" });
    }
    await expect(sent).rejects.toThrow(/after ten minutes/);
    host.close();
  });

  it("fails a send the connection dropped under", async () => {
    const { host, socket } = connect();
    socket.receive(WELCOME);
    const sent = host.feedback!.send({ text: "x", context: screen, images: [] });
    await next(socket, "feedback", 1);
    socket.drop();
    await expect(sent).rejects.toThrow(/closed the connection/);
    host.close();
  });
});

// the daemon holds an unlock per connection, so a locked phone redials locked.
// A held proof asks the daemon to restore it before a button shows.
describe("resuming an unlock after a redial", () => {
  const LOCKED = { allowed: false, reason: "passkey_required", device_key: "enrolled" };
  const OPEN = { allowed: true };
  const WITH = { ...WELCOME, features: ["typing-guard", "device-key", "resume"], typing: LOCKED };
  const lastSent = (socket: StubSocket) => sentFrames(socket).at(-1)!;
  const resumes = (socket: StubSocket) => sentFrames(socket).filter((frame) => frame.type === "resume");
  const states = (events: HostEvent[]) => events.filter((event) => event.type === "resume").map((event) => (event.type === "resume" ? event.state : undefined));

  // Unlocks with the phone's key, the daemon answering with `proof` when it has a window.
  async function unlocked(proof: string | null = "T1", welcome: Record<string, unknown> = WITH) {
    vi.useFakeTimers();
    vi.spyOn(Math, "random").mockReturnValue(0.5);
    StubSocket.all = [];
    vi.stubGlobal("__TAURI__", {
      core: {
        invoke: vi.fn(async (command: string) => (command.endsWith("status") ? { enrolled: true, key_id: "k1", biometric: "ready" } : { key_id: "k1", signature: "SIG" })),
      },
    });
    const dialed = connect();
    dialed.socket.receive(welcome);
    const done = dialed.host.deviceKey!.assert();
    await vi.waitFor(() => expect(lastSent(dialed.socket).type).toBe("device_assert_begin"));
    dialed.socket.receive({ type: "device_assert_challenge", id: lastSent(dialed.socket).id, challenge: "CHAL" });
    await vi.waitFor(() => expect(lastSent(dialed.socket).type).toBe("device_assert_finish"));
    dialed.socket.receive({ type: "device_asserted", id: lastSent(dialed.socket).id, ...(proof ? { resume: proof, expires_in: 600 } : {}) });
    await done;
    return dialed;
  }

  function redial(socket: StubSocket, welcome: Record<string, unknown> = WITH): StubSocket {
    socket.drop();
    vi.advanceTimersByTime(1000);
    StubSocket.last.opened();
    StubSocket.last.receive(welcome);
    // A link that held starts the waits over, so the next redial is 1 s again.
    vi.setSystemTime(Date.now() + 30_000);
    return StubSocket.last;
  }

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  });

  it("presents the proof before any frame the lock refuses, and says it is resuming until the daemon answers", async () => {
    const { host, events, socket } = await unlocked();
    const next = redial(socket);
    expect(states(events)).toEqual(["resuming"]);
    // Sessions and roster go out on open, and the lock lets both through.
    expect(sentFrames(next).map((frame) => frame.type)).toEqual(["hello", "subscribe", "roster", "resume"]);
    expect(resumes(next)[0]).toMatchObject({ resume: "T1" });
    next.receive({ type: "resumed", id: resumes(next)[0]!.id, resume: "T2", expires_in: 600 });
    await Promise.resolve();
    // Still resuming until typing is back, so no Unlock shows in between.
    expect(states(events)).toEqual(["resuming"]);
    next.receive({ type: "typing", typing: OPEN });
    expect(states(events)).toEqual(["resuming", null]);
    expect(typings(events).at(-1)).toEqual({ type: "typing", typing: OPEN });
    host.close();
  });

  it("stops saying resuming after a while even when no typing frame follows", async () => {
    const { host, events, socket } = await unlocked();
    const next = redial(socket);
    next.receive({ type: "resumed", id: resumes(next)[0]!.id, resume: "T2", expires_in: 600 });
    await Promise.resolve();
    expect(states(events)).toEqual(["resuming"]);
    vi.advanceTimersByTime(2000);
    expect(states(events)).toEqual(["resuming", null]);
    host.close();
  });

  it("replaces the proof with the one the daemon returned, because each is good once", async () => {
    const { host, socket } = await unlocked();
    const first = redial(socket);
    first.receive({ type: "resumed", id: resumes(first)[0]!.id, resume: "T2", expires_in: 600 });
    await vi.waitFor(() => expect(host).toBeDefined());
    const second = redial(first);
    expect(resumes(second)[0]).toMatchObject({ resume: "T2" });
    host.close();
  });

  it("goes back to the Unlock button and forgets the proof when the daemon says the window ended", async () => {
    const { host, events, socket } = await unlocked();
    const next = redial(socket);
    next.receive({ type: "error", id: resumes(next)[0]!.id, code: 6, error: "the unlock ended", reason: "resume_ended" });
    await vi.waitFor(() => expect(states(events)).toEqual(["resuming", "ended"]));
    // The refusal leaves the connection locked, so no typing push says otherwise.
    expect(typings(events).at(-1)).toMatchObject({ typing: { allowed: false, reason: "passkey_required" } });
    expect(resumes(redial(next))).toEqual([]);
    host.close();
  });

  it("keeps the proof when the link dies before the daemon answered, since it may not have been spent", async () => {
    const { host, events, socket } = await unlocked();
    const next = redial(socket);
    next.drop();
    await vi.waitFor(() => expect(states(events)).toEqual(["resuming", null]));
    vi.advanceTimersByTime(2000);
    expect(resumes(StubSocket.last)).toHaveLength(0);
    StubSocket.last.receive(WITH);
    expect(resumes(StubSocket.last)[0]).toMatchObject({ resume: "T1" });
    host.close();
  });

  it("sends nothing when the welcome does not list resume, and forgets the proof for good", async () => {
    const { host, events, socket } = await unlocked();
    const bare = { ...WITH, features: ["typing-guard", "device-key"] };
    const next = redial(socket, bare);
    expect(resumes(next)).toEqual([]);
    expect(states(events)).toEqual([]);
    expect(resumes(redial(next))).toEqual([]);
    host.close();
  });

  it("sends nothing when the connection is already allowed to type", async () => {
    const { host, socket } = await unlocked();
    expect(resumes(redial(socket, { ...WITH, typing: OPEN }))).toEqual([]);
    host.close();
  });

  it("holds no proof when the daemon names none, so a plain unlock redials as before", async () => {
    const { host, events, socket } = await unlocked(null);
    expect(resumes(redial(socket))).toEqual([]);
    expect(states(events)).toEqual([]);
    host.close();
  });

  it("never lets the proof out in an event", async () => {
    const { host, events, socket } = await unlocked("SECRET-PROOF");
    const next = redial(socket);
    next.receive({ type: "resumed", id: resumes(next)[0]!.id, resume: "SECRET-NEXT", expires_in: 600 });
    await Promise.resolve();
    next.receive({ type: "typing", typing: OPEN });
    await vi.waitFor(() => expect(states(events)).toEqual(["resuming", null]));
    expect(JSON.stringify(events)).not.toMatch(/SECRET/);
    host.close();
  });
});

describe("a seat's open_url", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const subscribedTo = (socket: StubSocket, channel: string) => socket.sent.some((line) => JSON.parse(line).type === "subscribe" && JSON.parse(line).channel === channel);

  it("subscribes only when the host can show a page, so the host's own browser still opens otherwise", () => {
    const withBoth = connect();
    withBoth.socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["open-url", "browser"] });
    expect(subscribedTo(withBoth.socket, "open_url")).toBe(true);
    withBoth.host.close();

    const noBrowser = connect();
    noBrowser.socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["open-url"] });
    expect(subscribedTo(noBrowser.socket, "open_url")).toBe(false);
    noBrowser.host.close();

    const oldDaemon = connect();
    oldDaemon.socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["browser"] });
    expect(subscribedTo(oldDaemon.socket, "open_url")).toBe(false);
    oldDaemon.host.close();
  });

  it("subscribes in the Android app even with no host browser, since the host's own never opens on a phone", () => {
    vi.stubGlobal("__TAURI__", { core: { invoke: vi.fn() } });
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 (Linux; Android 15; Pixel 7) AppleWebKit/537.36" });
    const phone = connect();
    phone.socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["open-url"] });
    expect(subscribedTo(phone.socket, "open_url")).toBe(true);
    phone.host.close();

    const oldDaemon = connect();
    oldDaemon.socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: [] });
    expect(subscribedTo(oldDaemon.socket, "open_url"), "a daemon with no open-url has nothing to subscribe to").toBe(false);
    oldDaemon.host.close();
  });

  it("stays out in the Mac app with no host browser, where the host's own browser is on the same screen", () => {
    vi.stubGlobal("__TAURI__", { core: { invoke: vi.fn() } });
    vi.stubGlobal("navigator", { userAgent: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15" });
    const mac = connect();
    mac.socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["open-url"] });
    expect(subscribedTo(mac.socket, "open_url")).toBe(false);
    mac.host.close();
  });

  it("turns the push into an event naming the seat and the address", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["open-url", "browser"] });
    socket.receive({ type: "open_url", session: "eng-platform-beetle-ox-gd85", url: "https://example.com/login" });
    expect(events.filter((event) => event.type === "open_url")).toEqual([{ type: "open_url", session: "eng-platform-beetle-ox-gd85", url: "https://example.com/login" }]);
    host.close();
  });

  it("ignores a push missing its seat or its address", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["open-url", "browser"] });
    socket.receive({ type: "open_url", url: "https://example.com/" });
    socket.receive({ type: "open_url", session: "s" });
    expect(events.filter((event) => event.type === "open_url")).toEqual([]);
    host.close();
  });
});

describe("a seat's transcript", () => {
  const welcome = { type: "welcome", format: "aterm.daemon.v1", features: ["transcript"] };
  const sent = (socket: StubSocket, type: string) => socket.sent.map((line) => JSON.parse(line)).filter((frame) => frame.type === type);

  it("is offered only when the host lists the feature", () => {
    const { host, socket } = connect();
    expect(host.transcripts).toBeUndefined();
    socket.receive(welcome);
    expect(host.transcripts).toBeDefined();
    host.close();
  });

  it("reads a reply with its cursors and takes a refusal as the transcript's own, including passkey_required", async () => {
    const { host, socket } = connect();
    socket.receive(welcome);
    const read = host.transcripts!.read("s1", { limit: 50 });
    await vi.waitFor(() => expect(sent(socket, "transcript")).toHaveLength(1));
    socket.receive({ type: "transcript", id: sent(socket, "transcript")[0].id, session: "s1", reader: "claude", items: [{ id: "1", kind: "prompt", text: "hi" }], cursor: "c", older: "o", more: true });
    expect(await read).toMatchObject({ reader: "claude", cursor: "c", older: "o", more: true, items: [{ id: "1" }] });
    const refused = host.transcripts!.read("s1");
    await vi.waitFor(() => expect(sent(socket, "transcript")).toHaveLength(2));
    socket.receive({ type: "error", id: sent(socket, "transcript")[1].id, reason: "passkey_required", error: "unlock first" });
    await expect(refused).rejects.toBeInstanceOf(TranscriptRefused);
    await expect(refused).rejects.toMatchObject({ reason: "passkey_required" });
    host.close();
  });

  // a read asked between the loss and the welcome never settled, so the
  // view's poll waited on it forever and showed a stale page until a reload.
  it("fails a read asked while the link is down, and reads again once it is back", async () => {
    vi.useFakeTimers();
    vi.spyOn(Math, "random").mockReturnValue(0.5);
    try {
      const { host, socket } = connect();
      socket.receive(welcome);
      socket.drop();
      await expect(host.transcripts!.read("s1")).rejects.toThrow();
      vi.advanceTimersByTime(1000);
      const again = StubSocket.last;
      expect(again).not.toBe(socket);
      again.receive(welcome);
      const read = host.transcripts!.read("s1");
      expect(sent(again, "transcript")).toHaveLength(1);
      again.receive({ type: "transcript", id: sent(again, "transcript")[0].id, session: "s1", reader: "claude", items: [], cursor: "c" });
      expect(await read).toMatchObject({ cursor: "c" });
      host.close();
    } finally {
      vi.restoreAllMocks();
      vi.useRealTimers();
    }
  });
});

describe("a seat's shared files", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  const subscriptions = (socket: StubSocket) => socket.sent.map((line) => JSON.parse(line)).filter((frame) => frame.type === "subscribe" && frame.channel === "media").length;
  const welcome = { type: "welcome", format: "aterm.daemon.v1", features: ["media"] };

  it("subscribes only when the host lists the feature", () => {
    const withIt = connect();
    withIt.socket.receive(welcome);
    expect(subscriptions(withIt.socket)).toBe(1);
    expect(withIt.host.media).toBeDefined();
    withIt.host.close();
    const without = connect();
    without.socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: [] });
    expect(subscriptions(without.socket)).toBe(0);
    expect(without.host.media).toBeUndefined();
    without.host.close();
  });

  it("subscribes again when typing turns allowed, since a client that may not type is refused", () => {
    const { host, socket } = connect();
    socket.receive({ ...welcome, typing: { allowed: false, reason: "passkey_required" } });
    expect(subscriptions(socket)).toBe(1);
    socket.receive({ type: "typing", typing: { allowed: true } });
    expect(subscriptions(socket)).toBe(2);
    socket.receive({ type: "typing", typing: { allowed: true } });
    expect(subscriptions(socket), "no third while it stays allowed").toBe(2);
    host.close();
  });

  it("turns a push into an event and ignores one that is not a file", () => {
    const { host, events, socket } = connect();
    socket.receive(welcome);
    socket.receive({ type: "media", session: "s1", media: { id: "m1", name: "frame.jpg", mime: "image/jpeg", kind: "image", size: 117000, at: "2026-11-10T21:00:00Z" } });
    socket.receive({ type: "media", session: "s1", media: { id: "m2", kind: "pdf" } });
    socket.receive({ type: "media", media: { id: "m3", name: "x", kind: "file" } });
    expect(events.filter((event) => event.type === "media")).toEqual([{ type: "media", item: { id: "m1", session: "s1", name: "frame.jpg", mime: "image/jpeg", kind: "image", size: 117000, at: Date.parse("2026-11-10T21:00:00Z") } }]);
    socket.receive({ type: "media_closed", session: "s1", media_id: "m1" });
    expect(events.filter((event) => event.type === "media_closed")).toEqual([{ type: "media_closed", session: "s1", id: "m1" }]);
    host.close();
  });

  it("carries a seat's ask to bring a page up, and ignores one that names no page (COI-3905)", () => {
    const { host, events, socket } = connect();
    socket.receive(welcome);
    socket.receive({ type: "artifact_focus", session: "s1", artifact_id: "desk-1" });
    socket.receive({ type: "artifact_focus", session: "s1" });
    expect(events.filter((event) => event.type === "artifact_focus")).toEqual([{ type: "artifact_focus", session: "s1", id: "desk-1" }]);
    host.close();
  });

  it("carries a seat's ask to focus a file, on a new share and on one already shared (COI-3895)", () => {
    const { host, events, socket } = connect();
    socket.receive(welcome);
    socket.receive({ type: "media", session: "s1", focus: true, media: { id: "m1", name: "a.png", mime: "image/png", kind: "image", size: 9, at: "2026-11-28T18:00:00Z" } });
    expect(events.find((event) => event.type === "media")).toMatchObject({ focus: true, item: { id: "m1" } });
    socket.receive({ type: "media_focus", session: "s1", media_id: "m1" });
    socket.receive({ type: "media_focus", session: "s1" });
    expect(events.filter((event) => event.type === "media_focus")).toEqual([{ type: "media_focus", session: "s1", id: "m1" }]);
    host.close();
  });

  it("reads a file in chunks until the host says it is done", async () => {
    const { host, socket } = connect();
    socket.receive(welcome);
    const item = { id: "m1", session: "s1", name: "a.bin", mime: "application/octet-stream", kind: "file" as const, size: 5 };
    const progress: number[] = [];
    const read = host.media!.read(item, (bytes) => progress.push(bytes));
    const ask = () => socket.sent.map((line) => JSON.parse(line)).filter((frame) => frame.type === "media_read");
    await vi.waitFor(() => expect(ask()).toHaveLength(1));
    expect(ask()[0]).toMatchObject({ media_id: "m1", offset: 0, length: 2_000_000 });
    socket.receive({ type: "media_data", id: ask()[0].id, media_id: "m1", size: 5, eof: false, data: btoa("abc") });
    await vi.waitFor(() => expect(ask()).toHaveLength(2));
    expect(ask()[1]).toMatchObject({ offset: 3 });
    socket.receive({ type: "media_data", id: ask()[1].id, media_id: "m1", size: 5, eof: true, offset: 3, data: btoa("de") });
    const blob = await read;
    expect(await blob.text()).toBe("abcde");
    expect(progress).toEqual([3, 5]);
    host.close();
  });

  it("says a file the host dropped in words", async () => {
    const { host, socket } = connect();
    socket.receive(welcome);
    const read = host.media!.read({ id: "gone", session: "s1", name: "a", mime: "image/png", kind: "image", size: 1 });
    await vi.waitFor(() => expect(socket.sent.some((line) => JSON.parse(line).type === "media_read")).toBe(true));
    const sent = socket.sent.map((line) => JSON.parse(line)).find((frame) => frame.type === "media_read");
    socket.receive({ type: "error", id: sent.id, reason: "media_unknown", error: "no such file" });
    await expect(read).rejects.toThrow("The host no longer has that file.");
    host.close();
  });
});

describe("a seat's staged command (COI-3306)", () => {
  it("reads the seat, the shell, the command and the note", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1", features: ["stage"] });
    socket.receive({ type: "staged", session: "terminal-2", label: "frontend-eng-imp-dragonfly", body: "git push origin main", text: "Push after the gate is green" });
    expect(events.filter((event) => event.type === "staged")).toEqual([
      { type: "staged", session: "terminal-2", label: "frontend-eng-imp-dragonfly", body: "git push origin main", text: "Push after the gate is green" },
    ]);
    host.close();
  });

  it("takes an empty note, and drops a frame that names no shell or seat", () => {
    const { host, events, socket } = connect();
    socket.receive({ type: "welcome", format: "aterm.daemon.v1" });
    socket.receive({ type: "staged", session: "terminal-2", label: "a-seat", body: "ls" });
    socket.receive({ type: "staged", label: "a-seat", body: "ls" });
    socket.receive({ type: "staged", session: "terminal-2", body: "ls" });
    expect(events.filter((event) => event.type === "staged")).toEqual([{ type: "staged", session: "terminal-2", label: "a-seat", body: "ls", text: "" }]);
    host.close();
  });
});

describe("seatLimitOf (COI-4110)", () => {
  it("takes a positive whole limit off a welcome, and nothing else", () => {
    expect(seatLimitOf({ type: "welcome", seat_limit: 8 })).toBe(8);
    expect(seatLimitOf({ type: "welcome" })).toBeUndefined();
    expect(seatLimitOf({ type: "welcome", seat_limit: 0 })).toBeUndefined();
    expect(seatLimitOf({ type: "welcome", seat_limit: "8" })).toBeUndefined();
    expect(seatLimitOf({ type: "welcome", seat_limit: 2.5 })).toBeUndefined();
  });
});

describe("widgets", () => {
  const set = { type: "widgets", widgets: [{ id: "wg_1", definition: { format: "treehouse.widget.v1", title: "Open", blocks: [{ type: "text", text: "hi" }] }, session: "s" }] };
  const sets = (events: HostEvent[]) => events.flatMap((event) => (event.type === "widgets" ? [event.widgets.map((widget) => widget.title)] : []));
  const dial = (features: string[]) => {
    const dialled = connect();
    dialled.socket.receive({ type: "welcome", format: "aterm.daemon.v1", features, typing: { allowed: true } });
    return dialled;
  };

  it("decodes the daemon's set, replays it, and asks it to remove one", () => {
    const { host, events, socket } = dial(["widgets"]);
    socket.receive(set);
    expect(sets(events)).toEqual([["Open"]]);
    const late: HostEvent[] = [];
    host.subscribe((event) => late.push(event));
    expect(sets(late)).toEqual([["Open"]]);
    expect(host.hasWidgets).toBe(true);
    host.removeWidget("wg_1");
    const sent = socket.sent.map((raw) => JSON.parse(raw)).find((frame) => frame.type === "widget_remove");
    expect(sent).toMatchObject({ widget_id: "wg_1" });
    socket.receive({ type: "error", id: sent.id, error: "no such widget", reason: "no_widget" });
    expect(events).toContainEqual({ type: "widget_refused", text: "Not removed. no such widget" });
  });

  it("offers none on a daemon without the feature", () => {
    const { host, events } = dial([]);
    expect(host.hasWidgets).toBe(false);
    expect(sets(events)).toEqual([]);
  });
});
