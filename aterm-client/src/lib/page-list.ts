// "Pages for you": seats' pages and published ones in one list, newest first,
// and which of them are put away. Pure, so the rules are testable without a screen.
import { ageText } from "./age";
import { fromText, pageRows } from "./artifact-pages";
import type { PageViewCount, SeatArtifact } from "./protocol";
import type { PageEntry } from "./treehouse-pages";

export interface ListRow {
  id: string;
  /** A seat's page on this host, or one published to the account's pages server. */
  source: "seat" | "published";
  title: string;
  from: string;
  /** When published or replaced. Null for a seat's page: the daemon sends no time. */
  at: number | null;
  /** When published or replaced, to weigh a dismissal against. Null if not sent. */
  changed: number | null;
  /** When its seat ended, where the daemon says. */
  endedAt: number | null;
  /** Shown as waiting on the owner. */
  waiting: boolean;
  /** Marked waiting, even where the seat ended and the row no longer says so. */
  held: boolean;
  seatEnded: boolean;
  /** The daemon counts this page and nobody opened it. An uncounted page is not. */
  unopened: boolean;
}

export interface Dismissal {
  at: number;
  /** Whether it was waiting then, so a page that starts waiting afterwards comes back. */
  waiting: boolean;
  /** False is a restore, kept so an older dismissal elsewhere cannot win (COI-4804). */
  dismissed?: false;
}

export interface PageMemory {
  dismissed: Record<string, Dismissal>;
  /** When an ended seat's page was first seen as ended, or last brought back. */
  endedSeen: Record<string, number>;
  /** How long an ended seat's page stays listed. 0 keeps it until dismissed. */
  keepEndedHours: number;
}

/** Waiting, then live seats' pages, then published by time, then ended seats' pages. */
function rank(row: ListRow): number {
  if (row.waiting) return 0;
  if (row.at !== null) return 2;
  return row.seatEnded ? 3 : 1;
}

export function listRows(artifacts: readonly SeatArtifact[], sessions: readonly { id: string; identity: string }[], published: readonly PageEntry[], views: Readonly<Record<string, PageViewCount>> = {}): ListRow[] {
  const unopened = (id: string) => views[id]?.views === 0;
  const sent = new Map(artifacts.map((page, index) => [page.id, { index, waiting: page.waiting, changed: page.updatedAt ?? null, endedAt: page.endedAt ?? null }]));
  const seats: ListRow[] = pageRows(artifacts, sessions)
    // Newest arrival first, the nearest thing to a time a seat's page has.
    .sort((a, b) => sent.get(b.id)!.index - sent.get(a.id)!.index)
    .map((row) => ({ id: row.id, source: "seat", title: row.title, from: fromText(row), at: null, changed: sent.get(row.id)!.changed, endedAt: sent.get(row.id)!.endedAt, waiting: row.waiting, held: sent.get(row.id)!.waiting, seatEnded: row.seatEnded, unopened: unopened(row.id) }));
  const account: ListRow[] = published.map((entry) => {
    const at = Date.parse(entry.updated);
    return { id: entry.page, source: "published", title: entry.title || "A page", from: "published page", at: Number.isNaN(at) ? null : at, changed: Number.isNaN(at) ? null : at, endedAt: null, waiting: false, held: false, seatEnded: false, unopened: unopened(entry.page) };
  });
  return [...seats, ...account].sort((a, b) => rank(a) - rank(b) || (b.at ?? 0) - (a.at ?? 0));
}

/** Why a row is not in "Pages for you", or null when it is. */
export function whyHidden(row: ListRow, memory: PageMemory, now: number): "dismissed" | "ended" | null {
  const put = memory.dismissed[row.id];
  const away = put !== undefined && put.dismissed !== false;
  const replaced = away && row.changed !== null && row.changed > put.at;
  const asksAgain = away && row.waiting && !put.waiting;
  if (away && !replaced && !asksAgain) return "dismissed";
  const ended = row.endedAt ?? memory.endedSeen[row.id];
  if (!row.seatEnded || row.held || ended === undefined || memory.keepEndedHours <= 0) return null;
  // A restore starts an ended page's time again, on whichever device it was made.
  const since = put?.dismissed === false ? Math.max(ended, put.at) : ended;
  return now - since >= memory.keepEndedHours * 3_600_000 ? "ended" : null;
}

export function agoText(at: number, now: number): string {
  const age = ageText(Math.max(0, (now - at) / 1000));
  return age ? `${age} ago` : "just now";
}
