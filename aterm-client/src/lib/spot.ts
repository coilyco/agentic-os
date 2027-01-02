// Where this device last was, kept in storage so an app the system discarded and started
// cold reopens there (COI-6279). Drafts and page answers are kept elsewhere.
import { daemonIdOf, pageId } from "./page-link";
import { isSideTab, type SideTab } from "./side-tab";

const KEY = "aterm.spot.v1";
/** An older spot is a place nobody means to return to. */
export const SPOT_MAX_AGE_MS = 7 * 24 * 60 * 60 * 1000;

export type Spot =
  | { kind: "page"; page: string; host: string | null; scroll: number; at: number }
  | { kind: "seat"; seat: string; tab: SideTab | null; sheet: boolean; at: number };

/** The same place, ignoring scroll and when it was saved. */
export function sameSpot(a: Spot, b: Spot): boolean {
  return a.kind === "page" ? b.kind === "page" && a.page === b.page : b.kind === "seat" && a.seat === b.seat;
}

export function parseSpot(text: string | null, now: number): Spot | null {
  try {
    const raw = JSON.parse(text ?? "null") as Record<string, unknown> | null;
    if (typeof raw !== "object" || raw === null || typeof raw.at !== "number") return null;
    if (now - raw.at > SPOT_MAX_AGE_MS || raw.at > now + 60_000) return null;
    if (raw.kind === "page") {
      const page = pageId(raw.page);
      const scroll = typeof raw.scroll === "number" && Number.isFinite(raw.scroll) ? Math.max(0, Math.round(raw.scroll)) : 0;
      return page ? { kind: "page", page, host: daemonIdOf(raw.host), scroll, at: raw.at } : null;
    }
    if (raw.kind === "seat" && typeof raw.seat === "string" && raw.seat) {
      return { kind: "seat", seat: raw.seat, tab: isSideTab(raw.tab) ? raw.tab : null, sheet: raw.sheet === true, at: raw.at };
    }
    return null;
  } catch {
    return null;
  }
}

export function loadSpot(now = Date.now()): Spot | null {
  try {
    return parseSpot(localStorage.getItem(KEY), now);
  } catch {
    return null;
  }
}

export function storeSpot(spot: Spot): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(spot));
  } catch {
    // Storage can be off. The next launch opens on the host list.
  }
}

export function clearSpot(): void {
  try {
    localStorage.removeItem(KEY);
  } catch {
    // Nothing kept.
  }
}
