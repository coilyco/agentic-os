// The shared-files bubble can be put away until the seat shares something new (COI-4789).
// Only the bubble is hidden: the files stay on the shelf and in the Files view.
import type { MediaItem } from "./media";

const KEY = "aterm.media-chip";
const MAX_SEATS = 100;

function load(): Record<string, string[]> {
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(KEY) ?? "{}");
    if (typeof raw !== "object" || raw === null || Array.isArray(raw)) return {};
    return Object.fromEntries(Object.entries(raw).filter((entry): entry is [string, string[]] => Array.isArray(entry[1])));
  } catch {
    return {};
  }
}

const hidden = $state<Record<string, string[]>>(load());

export function putChipAway(sessionId: string, shelf: readonly MediaItem[]): void {
  delete hidden[sessionId];
  hidden[sessionId] = shelf.map((item) => item.id);
  for (const old of Object.keys(hidden).slice(0, -MAX_SEATS)) delete hidden[old];
  try {
    localStorage.setItem(KEY, JSON.stringify(hidden));
  } catch {
    // Private mode: it stays away until the page reloads.
  }
}

/** True while every file on the shelf was there when the bubble was put away. */
export function chipPutAway(sessionId: string, shelf: readonly MediaItem[]): boolean {
  const seen = hidden[sessionId];
  return !!seen && shelf.every((item) => seen.includes(item.id));
}
