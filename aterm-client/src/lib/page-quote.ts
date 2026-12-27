// Select-to-quote on a hosted page (COI-5270). A page can post anything, so every value
// is checked, and the person still presses the button.

/** A quote past this is cut. */
export const QUOTE_LIMIT = 2000;

export interface Box {
  left: number;
  top: number;
  right: number;
  bottom: number;
}

export interface Selected {
  text: string;
  /** In the frame's own viewport. */
  box: Box;
}

const finite = (value: unknown): value is number => typeof value === "number" && Number.isFinite(value);

/** What a frame posted, or null for a cleared selection or anything else. */
export function selectionFrom(data: unknown): Selected | null {
  if (!data || typeof data !== "object") return null;
  const message = data as { treehouse?: unknown; text?: unknown; box?: Partial<Box> | null };
  if (message.treehouse !== "selection" || typeof message.text !== "string" || !message.box) return null;
  const { left, top, right, bottom } = message.box;
  if (!finite(left) || !finite(top) || !finite(right) || !finite(bottom)) return null;
  const text = message.text.trim();
  if (!text) return null;
  return { text, box: { left, top, right, bottom } };
}

/** The selection with each line behind "> ", blank lines dropped, cut at the limit. */
export function quoteBlock(text: string): string {
  const flat = text.replace(/\r\n?/g, "\n").trim();
  const cut = flat.length > QUOTE_LIMIT ? `${flat.slice(0, QUOTE_LIMIT).trimEnd()}…` : flat;
  return cut
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .map((line) => `> ${line}`)
    .join("\n");
}

/** The draft with the quote added under it, and room left to write beneath. */
export function addQuote(draft: string, text: string): string {
  const block = quoteBlock(text);
  if (!block) return draft;
  const kept = draft.trimEnd();
  return `${kept ? `${kept}\n\n` : ""}${block}\n\n`;
}

export interface Place {
  left: number;
  top: number;
}

/** Where the button sits: above the selection, else below, always inside the reader. */
export function buttonPlace(box: Box, frame: Box, size: { width: number; height: number }, within: { width: number; height: number }): Place {
  const gap = 8;
  const middle = frame.left + (box.left + box.right) / 2;
  const left = Math.min(Math.max(middle - size.width / 2, gap), Math.max(within.width - size.width - gap, gap));
  const above = frame.top + box.top - size.height - gap;
  const below = frame.top + box.bottom + gap;
  const top = above >= gap ? above : below;
  return { left, top: Math.min(Math.max(top, gap), Math.max(within.height - size.height - gap, gap)) };
}
