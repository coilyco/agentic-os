// What this device saw of its own connections, kept until a daemon takes it (COI-3990).
// Client Sentry stays crashes-only, so this goes to the daemon log on the next welcome.
// See .agents/skills/tooling-aterm-client/references/conn-log.md.

export const CONN_LOG_FEATURE = "conn-log";

export type SocketKind = "main" | "probe" | "discovery";

/** One entry, in the wire shape the daemon's `conn_log` frame reads. */
export interface ConnLogEntry {
  at: number;
  event: "close" | "state";
  socket?: SocketKind;
  /** The first label of the host the socket went to, never an address. */
  host?: string;
  /** "client" when this page closed the socket itself. */
  closer?: "client" | "remote";
  code?: number;
  reason?: string;
  clean?: boolean;
  lived_ms?: number;
  state?: string;
}

/** Oldest entries go first once the buffer is full, so the latest drop is always kept. */
export const CONN_LOG_CAP = 64;
const STORE_KEY = "aterm.connLog";
const FIELD = 120;

// A drop that ends in a reload is the case most worth keeping, so the buffer is saved.
function load(): ConnLogEntry[] {
  try {
    const raw = globalThis.localStorage?.getItem(STORE_KEY);
    const parsed: unknown = raw ? JSON.parse(raw) : [];
    return Array.isArray(parsed) ? (parsed as ConnLogEntry[]).slice(-CONN_LOG_CAP) : [];
  } catch {
    return [];
  }
}

let entries: ConnLogEntry[] | undefined;

function held(): ConnLogEntry[] {
  entries ??= load();
  return entries;
}

function save(): void {
  try {
    globalThis.localStorage?.setItem(STORE_KEY, JSON.stringify(held()));
  } catch {
    // A private window or a full store loses the buffer on reload, nothing more.
  }
}

export function recordConn(entry: ConnLogEntry): void {
  const list = held();
  list.push({ ...entry, ...(entry.reason ? { reason: entry.reason.slice(0, FIELD) } : {}), ...(entry.state ? { state: entry.state.slice(0, FIELD) } : {}) });
  if (list.length > CONN_LOG_CAP) list.splice(0, list.length - CONN_LOG_CAP);
  save();
}

const shownListeners = new Set<() => void>();

/** Told when a visible state starts or ends, so a live link can post it. */
export function onShown(listener: () => void): () => void {
  shownListeners.add(listener);
  return () => void shownListeners.delete(listener);
}

/** Records a state the person can see, and returns what records its end (COI-3996). */
export function recordShown(state: string, url?: string): () => void {
  const host = url ? hostLabel(url) : "";
  const note = (text: string) => {
    recordConn({ at: Date.now(), event: "state", state: text, ...(host ? { host } : {}) });
    for (const tell of shownListeners) tell();
  };
  note(state);
  let ended = false;
  return () => {
    if (ended) return;
    ended = true;
    note(`${state}, ended`);
  };
}

/** What to post now, and a settle that drops exactly those once the daemon has them. */
export function takeConnLog(): { entries: ConnLogEntry[]; settle: () => void } {
  const batch = [...held()];
  return {
    entries: batch,
    settle: () => {
      const sent = new Set(batch);
      entries = held().filter((entry) => !sent.has(entry));
      save();
    },
  };
}

/** For tests: forget what is held, so the next read loads from the store. */
export function resetConnLog(): void {
  entries = undefined;
}

const IPV4 = /^\d{1,3}(\.\d{1,3}){3}$/;

/** A socket URL's host as a log may name it: the first label, or "address" for an IP. */
export function hostLabel(url: string): string {
  try {
    const { hostname } = new URL(url);
    if (IPV4.test(hostname) || hostname.includes(":") || hostname.startsWith("[")) return "address";
    return hostname.split(".")[0] ?? "";
  } catch {
    return "";
  }
}

// Sockets this page closed itself, with why, so the close record names the closer.
const ownCloses = new WeakMap<object, string>();
// What each socket is, so a close this page makes is recorded when it makes it.
const tracked = new WeakMap<object, { kind: SocketKind; url: string; openedAt: number }>();
const recorded = new WeakSet<object>();

/** Names a socket for its close record. */
export function trackSocket(socket: object, kind: SocketKind, url: string, openedAt: number): void {
  tracked.set(socket, { kind, url, openedAt });
}

/** Closes a socket as this page, recording it now: a half-open socket's close event
 * can come long after the next welcome has posted the log. */
export function closeAs(socket: { close(): void } | undefined, reason: string): void {
  if (!socket) return;
  if (!ownCloses.has(socket)) {
    ownCloses.set(socket, reason);
    const meta = tracked.get(socket);
    if (meta) record(socket, meta.kind, meta.url, meta.openedAt, {});
  }
  socket.close();
}

/** Records a socket's close event, unless this page already recorded closing it. */
export function recordClose(socket: object, kind: SocketKind, url: string, openedAt: number, event: { code?: number; reason?: string; wasClean?: boolean }): void {
  if (!recorded.has(socket)) record(socket, kind, url, openedAt, event);
}

function record(socket: object, kind: SocketKind, url: string, openedAt: number, event: { code?: number; reason?: string; wasClean?: boolean }): void {
  recorded.add(socket);
  const own = ownCloses.get(socket);
  recordConn({
    at: Date.now(),
    event: "close",
    socket: kind,
    host: hostLabel(url),
    closer: own === undefined ? "remote" : "client",
    code: event.code ?? 0,
    reason: own ?? event.reason ?? "",
    clean: event.wasClean === true,
    lived_ms: Math.max(0, Date.now() - openedAt),
  });
}
