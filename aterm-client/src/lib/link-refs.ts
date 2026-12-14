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
  const found = texts.flatMap((text) => rules.flatMap((rule) => [...text.matchAll(rule)].map((match) => match[0])));
  return [...new Set(found.filter(Boolean))];
}
