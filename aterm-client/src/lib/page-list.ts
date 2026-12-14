// "Pages for you" (COI-4790): seats' pages and published ones in one list, newest first,
// and which of them are put away. Pure, so the rules are testable without a screen.
import { ageText } from "./age";
import { fromText, pageRows } from "./artifact-pages";
import type { SeatArtifact } from "./protocol";
import type { PageEntry } from "./treehouse-pages";

export interface ListRow {
  id: string;
  /** A seat's page on this host, or one published to the account's pages server. */
  source: "seat" | "published";
  title: string;
  from: string;
  /** When published or replaced. Null for a seat's page: the daemon sends no time. */
  at: number | null;
  /** Shown as waiting on the owner. */
  waiting: boolean;
  /** Marked waiting, even where the seat ended and the row no longer says so. */
  held: boolean;
  seatEnded: boolean;
}

export interface Dismissal {
  at: number;
  /** Whether it was waiting then, so a page that starts waiting afterwards comes back. */
  waiting: boolean;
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

export function listRows(artifacts: readonly SeatArtifact[], sessions: readonly { id: string; identity: string }[], published: readonly PageEntry[]): ListRow[] {
  const sent = new Map(artifacts.map((page, index) => [page.id, { index, waiting: page.waiting }]));
  const seats: ListRow[] = pageRows(artifacts, sessions)
    // Newest arrival first, the nearest thing to a time a seat's page has.
    .sort((a, b) => sent.get(b.id)!.index - sent.get(a.id)!.index)
    .map((row) => ({ id: row.id, source: "seat", title: row.title, from: fromText(row), at: null, waiting: row.waiting, held: sent.get(row.id)!.waiting, seatEnded: row.seatEnded }));
  const account: ListRow[] = published.map((entry) => {
    const at = Date.parse(entry.updated);
    return { id: entry.page, source: "published", title: entry.title || "A page", from: "published page", at: Number.isNaN(at) ? null : at, waiting: false, held: false, seatEnded: false };
  });
  return [...seats, ...account].sort((a, b) => rank(a) - rank(b) || (b.at ?? 0) - (a.at ?? 0));
}

/** Why a row is not in "Pages for you", or null when it is. */
export function whyHidden(row: ListRow, memory: PageMemory, now: number): "dismissed" | "ended" | null {
  const put = memory.dismissed[row.id];
  const replaced = put && row.at !== null && row.at > put.at;
  const asksAgain = put && row.waiting && !put.waiting;
  if (put && !replaced && !asksAgain) return "dismissed";
  const ended = memory.endedSeen[row.id];
  if (!row.seatEnded || row.held || ended === undefined || memory.keepEndedHours <= 0) return null;
  return now - ended >= memory.keepEndedHours * 3_600_000 ? "ended" : null;
}

export function agoText(at: number, now: number): string {
  const age = ageText(Math.max(0, (now - at) / 1000));
  return age ? `${age} ago` : "just now";
}
