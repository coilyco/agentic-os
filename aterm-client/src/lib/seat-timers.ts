import type { SeatTimer } from "./protocol";

// The daemon's timers on a seat (COI-4886), as the client reads and words them.

/** A timer with no id or a due time the clock cannot read is dropped, never guessed. */
export function toTimers(views: { id?: unknown; due?: unknown; note?: unknown }[]): SeatTimer[] {
  const timers: SeatTimer[] = [];
  for (const view of views) {
    const due = Date.parse(typeof view.due === "string" ? view.due : "");
    if (typeof view.id === "string" && view.id && Number.isFinite(due)) timers.push({ id: view.id, due, note: typeof view.note === "string" ? view.note : "" });
  }
  return timers.sort((a, b) => a.due - b.due);
}

/** How far off a timer is. One past due has fired and is waiting to reach the seat. */
export function dueText(due: number, now: number): string {
  const seconds = Math.floor((due - now) / 1000);
  if (seconds <= 0) return "due now, not delivered yet";
  if (seconds < 60) return "in under a minute";
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `in ${minutes}m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return minutes % 60 ? `in ${hours}h ${minutes % 60}m` : `in ${hours}h`;
  const days = Math.floor(hours / 24);
  return hours % 24 ? `in ${days}d ${hours % 24}h` : `in ${days}d`;
}
