// The only reads and writes of what has been dismissed from "Pages for you" (COI-4790).
// Kept on this device until the daemon can keep it for every device (COI-4804).
import type { ListRow, PageMemory } from "./page-list";

const KEY = "aterm.page-memory";
/** Entries kept per map, newest first, so storage cannot grow for ever. */
const MOST = 500;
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

export function dismissRows(rows: readonly Pick<ListRow, "id" | "waiting">[], now = Date.now()): void {
  for (const row of rows) pageMemory.dismissed[row.id] = { at: now, waiting: row.waiting };
  store();
}

/** Back in the list. An ended seat's page restarts its time, or it would leave again. */
export function restoreRow(row: Pick<ListRow, "id" | "seatEnded">, now = Date.now()): void {
  delete pageMemory.dismissed[row.id];
  if (row.seatEnded) pageMemory.endedSeen[row.id] = now;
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
