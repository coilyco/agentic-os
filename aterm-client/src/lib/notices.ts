// The coordinator pings this device received, kept until a person opens or clears one
// (COI-6385). A `notify` frame is sent once and never replayed, so without this list a
// swiped banner, or one a style setting hid, left nothing in the app to find.
import type { Notify } from "./protocol";

/** A ping and the machine it arrived from, so it opens its seat there (COI-6385). */
export type Notice = Notify & { host?: string; kept?: true };

const KEY = "aterm.notices.v1";
/** Newest kept. A ping nobody opened in a week is no longer news. */
export const MAX_NOTICES = 50;
export const NOTICE_DAYS = 7;
const DAY_MS = 86_400_000;

const isNotice = (value: unknown): value is Notice => {
  const note = value as Partial<Notice> | null;
  return !!note && typeof note.id === "string" && typeof note.session === "string" && typeof note.title === "string" && typeof note.body === "string" && typeof note.at === "number" && typeof note.identity === "string" && typeof note.role === "string" && (note.page === undefined || typeof note.page === "string") && (note.host === undefined || typeof note.host === "string") && (note.kept === undefined || note.kept === true);
};

/** Newest first, with a bad entry, an old one and a repeat left out. */
export function tidy(list: readonly Notice[], now: number): Notice[] {
  const seen = new Set<string>();
  const kept: Notice[] = [];
  for (const note of [...list].sort((a, b) => b.at - a.at)) {
    if (now - note.at >= NOTICE_DAYS * DAY_MS || seen.has(note.id)) continue;
    seen.add(note.id);
    kept.push(note);
  }
  return kept.slice(0, MAX_NOTICES);
}

export function parseNotices(text: string | null, now: number): Notice[] {
  try {
    const raw: unknown = JSON.parse(text ?? "null");
    return Array.isArray(raw) ? tidy(raw.filter(isNotice), now) : [];
  } catch {
    return [];
  }
}

export function loadNotices(now = Date.now()): Notice[] {
  try {
    return parseNotices(localStorage.getItem(KEY), now);
  } catch {
    return [];
  }
}

export function storeNotices(list: readonly Notice[]): void {
  try {
    if (list.length) localStorage.setItem(KEY, JSON.stringify(list));
    else localStorage.removeItem(KEY);
  } catch {
    // Storage can be off (a private window). The list lasts until reload.
  }
}

/** The list with one more ping. The same id twice is one ping. */
export const addNotice = (list: readonly Notice[], note: Notice, now: number): Notice[] => tidy([note, ...list], now);

export const dropNotice = (list: readonly Notice[], id: string): Notice[] => list.filter((note) => note.id !== id);

/** Opening the seat is where a ping is read. A page ping waits for its page. */
export const dropSeatNotices = (list: readonly Notice[], session: string): Notice[] => list.filter((note) => note.session !== session || note.page !== undefined);

/** A note a person opened or cleared that the daemon holds. It is told, and until then
 * the note stays out of the list, so a replay never brings it back (COI-6389). */
export type SeenNote = { id: string; host?: string; at: number };
const SEEN_KEY = "aterm.notices-seen.v1";
export const MAX_SEEN = 100;

export function tidySeen(list: readonly SeenNote[], now: number): SeenNote[] {
  const ids = new Set<string>();
  const out: SeenNote[] = [];
  for (const each of [...list].sort((a, b) => b.at - a.at)) {
    if (now - each.at >= NOTICE_DAYS * DAY_MS || ids.has(each.id)) continue;
    ids.add(each.id);
    out.push(each);
  }
  return out.slice(0, MAX_SEEN);
}

export function loadSeen(now = Date.now()): SeenNote[] {
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(SEEN_KEY) ?? "null");
    const good = Array.isArray(raw) ? raw.filter((each): each is SeenNote => !!each && typeof each.id === "string" && typeof each.at === "number" && (each.host === undefined || typeof each.host === "string")) : [];
    return tidySeen(good, now);
  } catch {
    return [];
  }
}

export function storeSeen(list: readonly SeenNote[]): void {
  try {
    if (list.length) localStorage.setItem(SEEN_KEY, JSON.stringify(list));
    else localStorage.removeItem(SEEN_KEY);
  } catch {
    // Storage can be off. The list lasts until reload.
  }
}

/** What a machine says is still unseen leaves this machine's kept notes that are not on
 * it, which another device cleared. A note this device never had kept stays. */
export const reconcile = (list: readonly Notice[], host: string, unseen: readonly string[]): Notice[] => list.filter((note) => !(note.kept && note.host === host && !unseen.includes(note.id)));
