// Which addresses in a message of yours get a preview card, and the daemon's
// `link_preview` answer. references/link-preview.md.
import type { LinkPattern } from "./link-refs";
import { parseBlocks, type Block, type Inline } from "./markdown";
import { hostFromLocation, pageFromLocation } from "./page-link";

export interface LinkPreview {
  url: string;
  state: "ok" | "none" | "refused" | "unavailable";
  title?: string;
  description?: string;
  site?: string;
  /** A `data:` address built from the daemon's bytes, so drawing it fetches nothing. */
  image?: string;
}

export interface PreviewChannel {
  /** A locked device rejects with `passkey_required`. */
  read(url: string): Promise<LinkPreview>;
}

/** A phone: the width where the session header folds too (SessionPanel). */
export const COMPACT_QUERY = "(max-width: 720px)";

/** A compact card keeps the real host (a page names its own site) and drops the rest. */
export function cardWords(card: LinkPreview, host: string, compact: boolean): { site: string; title: string; about?: string } {
  const title = card.title ?? "";
  if (compact) return { site: host, title };
  return { site: card.site ? `${card.site} // ${host}` : host, title, about: card.description || undefined };
}

/** A site's stock card says nothing about the address linked (COI-5466). */
const STOCK_CARDS: readonly { host: string; title: string }[] = [{ host: "claude.ai", title: "Claude Artifact" }];

export function isStockCard(card: LinkPreview): boolean {
  const { hostname } = new URL(card.url);
  return STOCK_CARDS.some(({ host, title }) => hostname === host && card.title === title);
}

/** Public addresses per message. Each is one daemon fetch, so a flood stops here. */
export const PREVIEW_MAX = 12;

const STATES: readonly unknown[] = ["ok", "none", "refused", "unavailable"];
const PICTURES: readonly unknown[] = ["image/png", "image/jpeg", "image/gif", "image/webp"];

const record = (raw: unknown): Record<string, unknown> => (raw && typeof raw === "object" ? (raw as Record<string, unknown>) : {});

/** A reply's preview. Anything odd reads as `unavailable`, which draws nothing. */
export function decodePreview(url: string, raw: unknown): LinkPreview {
  const each = record(raw);
  if (!STATES.includes(each.state)) return { url, state: "unavailable" };
  const preview: LinkPreview = { url, state: each.state as LinkPreview["state"] };
  for (const field of ["title", "description", "site"] as const) {
    const value = each[field];
    if (typeof value === "string" && value) preview[field] = value;
  }
  const { type, data } = record(each.image);
  if (PICTURES.includes(type) && typeof data === "string" && /^[A-Za-z0-9+/]+={0,2}$/.test(data)) preview.image = `data:${type as string};base64,${data}`;
  return preview;
}

function fetchable(href: string): boolean {
  try {
    const url = new URL(href);
    return url.protocol === "https:" && !url.username && !url.password;
  } catch {
    return false;
  }
}

/** A tracker address already has a ref row, so a card would say it twice. */
function hasRow(href: string, patterns: readonly LinkPattern[]): boolean {
  return patterns.some(({ pattern }) => {
    try {
      return new RegExp(pattern).test(href);
    } catch {
      return false;
    }
  });
}

/** A Treehouse page's address: `p/<id>`, or the older `?page=<id>` and `&host=`. */
export interface PageAddress {
  href: string;
  page: string;
  host: string | null;
}

/** The page an address names, else null. Its origin is never read. */
export function pageAddress(href: string): PageAddress | null {
  try {
    const url = new URL(href);
    if (url.protocol !== "https:" && url.protocol !== "http:") return null;
    const page = pageFromLocation(url.search, url.pathname);
    return page ? { href, page, host: hostFromLocation(url.search) } : null;
  } catch {
    return null;
  }
}

/** Each address written outside code, once and in order, labelled or bare. */
export function addressesIn(markdown: string): string[] {
  const found: string[] = [];
  const inline = (nodes: readonly Inline[]): void => {
    for (const node of nodes) {
      if (node.t === "link") found.push(node.href);
      else if (node.t !== "text" && node.t !== "code") inline(node.c);
    }
  };
  const blocks = (list: readonly Block[]): void => {
    for (const block of list) {
      if (block.t === "p" || block.t === "h") inline(block.c);
      else if (block.t === "quote") blocks(block.c);
      else if (block.t === "list") block.items.forEach(blocks);
      else if (block.t === "table") [block.head, ...block.rows].forEach((row) => row.forEach(inline));
    }
  };
  blocks(parseBlocks(markdown));
  return [...new Set(found)];
}

/** The Treehouse pages a message names. They hydrate locally, so nothing is fetched. */
export function pageAddresses(markdown: string): PageAddress[] {
  const seen = new Set<string>();
  return addressesIn(markdown).flatMap((href) => {
    const address = pageAddress(href);
    if (!address || seen.has(address.page)) return [];
    seen.add(address.page);
    return [address];
  });
}

/** The public addresses the daemon may read for a card. Page addresses are local. */
export function previewUrls(markdown: string, patterns: readonly LinkPattern[] = []): string[] {
  return addressesIn(markdown)
    .filter((href) => fetchable(href) && !pageAddress(href) && !hasRow(href, patterns))
    .slice(0, PREVIEW_MAX);
}
