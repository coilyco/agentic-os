// Finds the refs a user's connector can read in a message, and names the frame the daemon
// is to answer them with (COI-4509, COI-4760). No host provides the channel yet.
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
