// The only reads and writes of what has been dismissed from "Pages for you" (COI-4790).
// Kept here, and shared through any daemon that holds dismissals (COI-4804).
import type { ListRow, PageMemory } from "./page-list";
import type { PageDecision } from "./protocol";

const KEY = "aterm.page-memory";
/** Entries kept per map, newest first, so storage is bounded. The daemon's own cap. */
const MOST = 1024;
export const DEFAULT_KEEP_HOURS = 24;
export const KEEP_CHOICES = [
  { value: 1, label: "1 hour" },
  { value: 24, label: "1 day" },
  { value: 72, label: "3 days" },
  { value: 168, label: "1 week" },
  { value: 0, label: "Always" },
] as const;

export function parseMemory(raw: string | null): PageMemory {
  const empty: PageMemory = { dismissed: {}, endedSeen: {}, keepEndedHours: DEFAULT_KEEP_HOURS };
  try {
    const held = JSON.parse(raw ?? "null") as Partial<PageMemory> | null;
    if (!held || typeof held !== "object") return empty;
    return {
      dismissed: Object.fromEntries(Object.entries(held.dismissed ?? {}).filter(([, d]) => typeof d?.at === "number")),
      endedSeen: Object.fromEntries(Object.entries(held.endedSeen ?? {}).filter(([, at]) => typeof at === "number")),
      keepEndedHours: KEEP_CHOICES.some((choice) => choice.value === held.keepEndedHours) ? held.keepEndedHours! : DEFAULT_KEEP_HOURS,
    };
  } catch {
    return empty;
  }
}

function load(): PageMemory {
  try {
    return parseMemory(localStorage.getItem(KEY));
  } catch {
    return parseMemory(null);
  }
}

export const pageMemory = $state<PageMemory>(load());

function trim<T>(map: Record<string, T>, at: (value: T) => number): void {
  for (const [id] of Object.entries(map).sort(([, a], [, b]) => at(b) - at(a)).slice(MOST)) delete map[id];
}

function store(): void {
  trim(pageMemory.dismissed, (d) => d.at);
  trim(pageMemory.endedSeen, (at) => at);
  try {
    localStorage.setItem(KEY, JSON.stringify(pageMemory));
  } catch {
    // Storage off or full: the dismiss still holds for this window.
  }
}

export function dismissRows(rows: readonly Pick<ListRow, "id" | "waiting" | "changed">[], now = Date.now()): void {
  // Never before the version put away, or a device clock that runs behind shows it again.
  for (const row of rows) pageMemory.dismissed[row.id] = { at: Math.max(now, row.changed ?? 0), waiting: row.waiting };
  store();
}

/** Back in the list. An ended seat's page restarts its time, or it would leave again. */
export function restoreRow(row: Pick<ListRow, "id" | "seatEnded">, now = Date.now()): void {
  pageMemory.dismissed[row.id] = { at: now, waiting: false, dismissed: false };
  if (row.seatEnded) pageMemory.endedSeen[row.id] = now;
  store();
}

/** Whether the page is put away, and has not been replaced since. */
export function putAway(id: string, changed: number): boolean {
  const put = pageMemory.dismissed[id];
  return put !== undefined && put.dismissed !== false && !(changed > put.at);
}

/** Every decision held here, as a daemon takes them. */
export function decisions(): PageDecision[] {
  return Object.entries(pageMemory.dismissed).map(([pageId, put]) => ({ pageId, at: put.at, dismissed: put.dismissed !== false }));
}

/** A daemon's set, the later decision winning each page. `own` keeps its clock. */
export function takeDismissals(set: readonly PageDecision[], own?: string): void {
  for (const each of set) {
    const held = pageMemory.dismissed[each.pageId];
    if (held && each.pageId !== own && held.at >= each.at) continue;
    // The daemon brings an asking page back itself, so do not second-guess it here.
    pageMemory.dismissed[each.pageId] = { at: each.at, waiting: true, ...(each.dismissed ? {} : { dismissed: false as const }) };
  }
  store();
}

/** A seat's page arriving or changing: first sight of an ended seat starts the time. */
export function noteSeatEnded(id: string, ended: boolean, now = Date.now()): void {
  if (ended === (pageMemory.endedSeen[id] !== undefined)) return;
  if (ended) pageMemory.endedSeen[id] = now;
  else delete pageMemory.endedSeen[id];
  store();
}

export function setKeepEndedHours(hours: number): void {
  pageMemory.keepEndedHours = hours;
  store();
}
