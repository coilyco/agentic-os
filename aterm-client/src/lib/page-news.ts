// Published pages this device has not seen, so a new one can offer itself (COI-4646).
import type { PageEntry } from "./treehouse-pages";

/** Page id to the `updated` stamp that was opened or put away. */
export type SeenPages = Record<string, string>;

/** Older than this is history, so a new device is not handed every page at once. */
export const NEWS_WINDOW_MS = 7 * 24 * 60 * 60 * 1000;

const KEY = "aterm.pagesSeen.v1";

export function unseenPages(list: readonly PageEntry[], seen: SeenPages, now: number): PageEntry[] {
  return list.filter((entry) => seen[entry.page] !== entry.updated && now - Date.parse(entry.updated) < NEWS_WINDOW_MS);
}

export function withSeen(seen: SeenPages, entries: readonly PageEntry[]): SeenPages {
  return { ...seen, ...Object.fromEntries(entries.map((entry) => [entry.page, entry.updated])) };
}

export function loadSeen(): SeenPages {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(KEY) ?? "{}");
    return stored && typeof stored === "object" && !Array.isArray(stored) ? (stored as SeenPages) : {};
  } catch {
    return {};
  }
}

export function saveSeen(seen: SeenPages): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(seen));
  } catch {
    // Storage can be off (a private window). The card comes back after a reload.
  }
}
