// Finds the refs a user's connector can read in a message, and reads the daemon's
// `link_resolve` answers for them. references/link-resolve.md.
import { parseBlocks, type Block, type Inline } from "./markdown";

export interface LinkPattern {
  source: string;
  pattern: string;
}

export type LinkState = "ok" | "not_found" | "no_access" | "unavailable";

export interface LinkResult {
  ref: string;
  source: string;
  state: LinkState;
  /** The canonical ref, so two spellings share a row. None with no `source`. */
  key?: string;
  url?: string;
  title?: string;
  status?: { name: string; type: string };
  assignee?: string;
}

export interface LinkChannel {
  readonly patterns: readonly LinkPattern[];
  /** `LINK_BATCH` refs at most. A locked device rejects with `passkey_required`. */
  resolve(refs: readonly string[]): Promise<readonly LinkResult[]>;
}

export const LINK_BATCH = 20;

const STATES: readonly unknown[] = ["ok", "not_found", "no_access", "unavailable"];

const record = (raw: unknown): Record<string, unknown> => (raw && typeof raw === "object" ? (raw as Record<string, unknown>) : {});

/** A welcome's `link_patterns`, keeping the entries that name both halves. */
export function decodePatterns(raw: unknown): LinkPattern[] {
  return (Array.isArray(raw) ? raw : []).map(record).flatMap(({ source, pattern }) => (typeof source === "string" && typeof pattern === "string" && pattern ? [{ source, pattern }] : []));
}

/** A `link_resolve` reply's links. A connector's words may be missing or odd. */
export function decodeLinks(raw: unknown): LinkResult[] {
  return (Array.isArray(raw) ? raw : []).map(record).flatMap((each) => {
    if (typeof each.ref !== "string" || !STATES.includes(each.state)) return [];
    const link: LinkResult = { ref: each.ref, source: typeof each.source === "string" ? each.source : "", state: each.state as LinkState };
    for (const field of ["key", "url", "title", "assignee"] as const) {
      const value = each[field];
      if (typeof value === "string" && value) link[field] = value;
    }
    const { name, type } = record(each.status);
    if (typeof name === "string" && name) link.status = { name, type: typeof type === "string" ? type : "" };
    return [link];
  });
}

function compiled(patterns: readonly LinkPattern[]): RegExp[] {
  return patterns.flatMap(({ pattern }) => {
    try {
      return [new RegExp(pattern, "g")];
    } catch {
      return [];
    }
  });
}

/** One text's matches in order, less any inside a longer one (an ID in its URL). */
function matchesIn(text: string, rules: readonly RegExp[]): string[] {
  const spans = rules.flatMap((rule) => [...text.matchAll(rule)].map((match) => ({ ref: match[0], from: match.index, to: match.index + match[0].length })));
  const inside = (a: (typeof spans)[number]) => spans.some((b) => b.from <= a.from && b.to >= a.to && b.to - b.from > a.to - a.from);
  return spans.filter((span) => !inside(span)).sort((a, b) => a.from - b.from).map((span) => span.ref);
}

/** The words a pattern reads whole as a ref: its match spans the entire word. */
export function matchingRefs(words: readonly string[], patterns: readonly LinkPattern[]): string[] {
  const rules = compiled(patterns);
  return words.filter((word) => rules.some((rule) => [...word.matchAll(rule)].some((match) => match.index === 0 && match[0] === word)));
}

/** Each ref once, in the order written. A ref in code is being quoted, so it is left. */
export function findRefs(markdown: string, patterns: readonly LinkPattern[]): string[] {
  const rules = compiled(patterns);
  if (!rules.length) return [];
  const texts: string[] = [];
  const inline = (nodes: readonly Inline[]): void => {
    for (const node of nodes) {
      if (node.t === "text") texts.push(node.v);
      else if (node.t === "link") {
        inline(node.c);
        texts.push(node.href);
      } else if (node.t !== "code") inline(node.c);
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
  const found = texts.flatMap((text) => matchesIn(text, rules));
  return [...new Set(found.filter(Boolean))];
}
