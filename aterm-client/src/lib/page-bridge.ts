// window.treehouse for a page a durable host keeps, as JSON-RPC 2.0 over
// postMessage. Walkthrough: tooling-aterm-client references/page-store.md.
import { pageDocument } from "./artifact-pages";
import type { PageStoreEntry, PageStoreRead } from "./protocol";

/** What the reader lends the bridge: one page's store on the attached host. */
export interface PageStoreHandle {
  read(sinceRev?: number): Promise<PageStoreRead>;
  write(key: string, value: unknown): Promise<{ rev: number }>;
}

/** A store request refused, or never asked. `reason` is the daemon's word. */
export class PageStoreRefused extends Error {
  constructor(
    readonly reason: string,
    message: string,
    readonly retryAfter?: number,
  ) {
    super(message);
  }
}

export const METHOD_NOT_FOUND = -32601;
export const INVALID_PARAMS = -32602;
/** A server error in JSON-RPC's reserved range. `data.reason` says which. */
export const STORE_REFUSED = -32000;

const KEY = /^[A-Za-z0-9._:-]{1,128}$/;

// The page side. PAGE is replaced with the page's id and title, as JSON with `<` escaped.
const SCRIPT = `(() => {
  const pending = new Map();
  const listeners = new Set();
  let next = 0;
  const call = (method, params) => new Promise((resolve, reject) => {
    const id = ++next;
    pending.set(id, { resolve, reject });
    parent.postMessage({ jsonrpc: "2.0", id, method, params }, "*");
  });
  addEventListener("message", (event) => {
    if (event.source !== parent) return;
    const message = event.data;
    if (!message || message.jsonrpc !== "2.0") return;
    if (message.method === "store.changed") {
      for (const listener of listeners) try { listener(message.params); } catch {}
      return;
    }
    const waiting = pending.get(message.id);
    if (!waiting) return;
    pending.delete(message.id);
    if (!message.error) return waiting.resolve(message.result);
    const error = new Error(message.error.message);
    error.code = (message.error.data && message.error.data.reason) || message.error.code;
    if (message.error.data && message.error.data.retry_after) error.retryAfter = message.error.data.retry_after;
    waiting.reject(error);
  });
  const store = Object.freeze({
    get: (key) => call("store.get", { key }),
    set: (key, value) => call("store.set", { key, value }),
    list: () => call("store.list", {}),
    onChange: (listener) => { listeners.add(listener); return () => listeners.delete(listener); },
  });
  // The reader cannot read a selection in this frame, so it is sent up. Sent after a
  // pause, since a touch selection keeps changing while its handles move.
  let settle = 0;
  const report = () => {
    const picked = document.getSelection();
    const text = picked && !picked.isCollapsed ? picked.toString() : "";
    const box = text ? picked.getRangeAt(0).getBoundingClientRect() : null;
    parent.postMessage({ treehouse: "selection", text, box: box && { left: box.left, top: box.top, right: box.right, bottom: box.bottom } }, "*");
  };
  const later = () => { clearTimeout(settle); settle = setTimeout(report, 200); };
  document.addEventListener("selectionchange", later);
  addEventListener("scroll", later, { passive: true, capture: true });
  addEventListener("message", (event) => {
    if (event.source === parent && event.data && event.data.treehouse === "clear-selection") document.getSelection().removeAllRanges();
  });
  // Where the page is scrolled goes up, so the app can return to it after a restart.
  let moved = 0;
  let touched = false;
  const where = () => parent.postMessage({ treehouse: "scroll", y: Math.round(scrollY) }, "*");
  addEventListener("scroll", () => { clearTimeout(moved); moved = setTimeout(where, 250); }, { passive: true });
  for (const kind of ["wheel", "touchstart", "keydown"]) addEventListener(kind, () => { touched = true; }, { passive: true, capture: true });
  addEventListener("message", (event) => {
    if (event.source !== parent || !event.data || event.data.treehouse !== "scroll-to") return;
    const y = Number(event.data.y);
    if (!(y >= 0)) return;
    const go = () => { if (!touched) scrollTo(0, y); };
    go(); setTimeout(go, 300); setTimeout(go, 1200);
  });
  Object.defineProperty(window, "treehouse", { value: Object.freeze({ store, page: Object.freeze(PAGE) }) });
})();`;

/** The page with its policy first, then the bridge, ahead of any script of its own. */
export function bridgedDocument(html: string, page: { id: string; title: string }): string {
  const doc = pageDocument(html);
  const json = JSON.stringify({ id: page.id, title: page.title }).replace(/</g, "\\u003c");
  const script = `<script>${SCRIPT.replace("PAGE", json)}</script>`;
  const meta = /<meta http-equiv="Content-Security-Policy"[^>]*>/.exec(doc)!;
  const at = meta.index + meta[0].length;
  return doc.slice(0, at) + script + doc.slice(at);
}

interface Request {
  id: number | string;
  method: string;
  params?: unknown;
}

type Reply = { jsonrpc: "2.0"; id: number | string; result: unknown } | { jsonrpc: "2.0"; id: number | string; error: { code: number; message: string; data?: Record<string, unknown> } };

/** What a page sees of one entry. The rev stays with the host. */
export interface PageEntry {
  key: string;
  value: unknown;
  by: "person" | "seat";
  updated_at: string;
}

const shown = (entry: PageStoreEntry): PageEntry => ({ key: entry.key, value: entry.value, by: entry.by, updated_at: entry.updatedAt });

// The parent side for one frame: it answers only that frame's window, names the page
// itself whatever a message says, and speaks only the three store methods.
export class PageBridge {
  #entries = new Map<string, PageStoreEntry>();
  #rev: number | null = null;

  constructor(
    private readonly frame: () => Window | null | undefined,
    private readonly store: () => PageStoreHandle,
  ) {}

  /** The window's `message` listener. Anything not from the frame is dropped unread. */
  handle = (event: MessageEvent): void => {
    const own = this.frame();
    if (!own || event.source !== own) return;
    const message = event.data as Partial<Request> & { jsonrpc?: unknown };
    if (!message || typeof message !== "object" || message.jsonrpc !== "2.0") return;
    if (typeof message.id !== "number" && typeof message.id !== "string") return;
    if (typeof message.method !== "string") return;
    void this.#answer(message as Request).then((reply) => this.#post(reply));
  };

  /** A push from the host: what changed, for the page's onChange. It is not kept: only a
   *  read moves `#rev`, or the next one would skip whatever this bridge never saw. */
  changed(rev: number, entries: readonly PageStoreEntry[]): void {
    this.#post({ jsonrpc: "2.0", method: "store.changed", params: { rev, entries: entries.map(shown) } });
  }

  async #answer(message: Request): Promise<Reply> {
    const { id } = message;
    const params = (message.params && typeof message.params === "object" ? message.params : {}) as Record<string, unknown>;
    try {
      switch (message.method) {
        case "store.get": {
          if (typeof params.key !== "string" || !KEY.test(params.key)) return invalid(id, "store.get takes a key of 1 to 128 letters, digits and . _ : -.");
          await this.#read();
          return { jsonrpc: "2.0", id, result: this.#live().get(params.key)?.value ?? null };
        }
        case "store.list":
          await this.#read();
          return { jsonrpc: "2.0", id, result: Object.fromEntries([...this.#live()].map(([key, entry]) => [key, entry.value])) };
        case "store.set": {
          if (typeof params.key !== "string" || !KEY.test(params.key)) return invalid(id, "store.set takes a key of 1 to 128 letters, digits and . _ : -.");
          if (!("value" in params)) return invalid(id, "store.set takes a value. null deletes the key.");
          const { rev } = await this.store().write(params.key, params.value);
          return { jsonrpc: "2.0", id, result: { rev } };
        }
        default:
          return { jsonrpc: "2.0", id, error: { code: METHOD_NOT_FOUND, message: `No method ${message.method}. window.treehouse has store.get, store.set and store.list.` } };
      }
    } catch (error) {
      const refused = error instanceof PageStoreRefused ? error : new PageStoreRefused("failed", error instanceof Error ? error.message : String(error));
      return { jsonrpc: "2.0", id, error: { code: STORE_REFUSED, message: refused.message, data: { reason: refused.reason, ...(refused.retryAfter ? { retry_after: refused.retryAfter } : {}) } } };
    }
  }

  // Reads only what changed since the last read, so a missed push is caught up here.
  async #read(): Promise<void> {
    const read = await this.store().read(this.#rev ?? undefined);
    if (read.full) this.#entries.clear();
    for (const entry of read.entries) this.#entries.set(entry.key, entry);
    this.#rev = Math.max(this.#rev ?? 0, read.rev);
  }

  #live(): Map<string, PageStoreEntry> {
    return new Map([...this.#entries].filter(([, entry]) => entry.value !== null));
  }

  #post(message: unknown): void {
    // The frame's origin is opaque, so no target origin can name it.
    this.frame()?.postMessage(message, "*");
  }
}

function invalid(id: number | string, message: string): Reply {
  return { jsonrpc: "2.0", id, error: { code: INVALID_PARAMS, message } };
}
