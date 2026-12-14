// Which address a page opens at in a browser of its own (COI-4965), and the system share
// sheet for it. Rules: tooling-aterm-client references/page-open.md.
import { bridge, type Invoke } from "./device-key";
import { pageId } from "./page-link";

/** A page a machine keeps, with what this client knows about reaching that machine. */
export interface KeptPageAt {
  page: string;
  /** Set only when the machine is on the signed-in account and online. */
  accountDaemonId?: string;
  /** The address this client dialed the machine on. Empty through the broker. */
  hostAddress?: string;
}

/** The address of this client, with the page it should open. */
function atClient(client: string, page: string, daemonId?: string): string {
  const url = new URL(client);
  url.search = "";
  url.hash = "";
  url.searchParams.set("page", page);
  if (daemonId) url.searchParams.set("host", daemonId);
  return url.href;
}

/** A published page opens at the client's own address, and only there can read it. */
export function publishedAddress(page: string, client: string | null): string | null {
  return client && pageId(page) ? atClient(client, page) : null;
}

/** The account route renders and answers, so it leads. The daemon address only reads. */
export function keptAddress(at: KeptPageAt, client: string | null): string | null {
  if (!pageId(at.page)) return null;
  if (client && at.accountDaemonId) return atClient(client, at.page, at.accountDaemonId);
  try {
    const url = new URL(at.hostAddress ?? "");
    if (url.protocol !== "wss:" && url.protocol !== "ws:") return null;
    return `${url.protocol === "wss:" ? "https" : "http"}://${url.host}/?page=${at.page}`;
  } catch {
    return null;
  }
}

/** An address only this machine can reach is no use to send anywhere. */
export function isLocalAddress(url: string): boolean {
  try {
    const { hostname } = new URL(url);
    return hostname === "localhost" || hostname === "127.0.0.1" || hostname === "[::1]";
  } catch {
    return false;
  }
}

export interface ShareIo {
  invoke: Invoke | null;
  agent: string;
  /** The browser's own share sheet, where it has one. */
  share?: (data: { title: string; url: string }) => Promise<void>;
}

const defaults = (): ShareIo => {
  const nav = globalThis.navigator;
  return { invoke: bridge(), agent: nav?.userAgent ?? "", share: nav && "share" in nav ? (data) => nav.share(data) : undefined };
};

/** Share is Android's: the app's plugin there, or the browser's sheet. */
export function canShare(io: ShareIo = defaults()): boolean {
  return /Android/i.test(io.agent) && (io.invoke !== null || io.share !== undefined);
}

export type Shared = { ok: true } | { ok: false; message: string };

/** Opens the share sheet for a page's address. Closing the sheet is not a failure. */
export async function sharePage(url: string, title: string, io: ShareIo = defaults()): Promise<Shared> {
  try {
    if (io.invoke) await io.invoke("plugin:sharetarget|share", { url, title });
    else await io.share?.({ title, url });
    return { ok: true };
  } catch (error) {
    if ((error as { name?: unknown } | null)?.name === "AbortError") return { ok: true };
    return { ok: false, message: "The share sheet did not open. The address is below to copy." };
  }
}
