// Which addresses in a message of yours get a preview card, and the daemon's
// `link_preview` answer (COI-4809). references/link-preview.md.
import type { LinkPattern } from "./link-refs";
import { parseBlocks, type Block, type Inline } from "./markdown";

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

export const PREVIEW_MAX = 3;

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

/** Each address once, in the order written. One in code is quoted, so it is left. */
export function previewUrls(markdown: string, patterns: readonly LinkPattern[] = []): string[] {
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
  return [...new Set(found)].filter((href) => fetchable(href) && !hasRow(href, patterns)).slice(0, PREVIEW_MAX);
}
