// The notification area: one stack of mixed items under the text entry, newest first (COI-5213).
// A new kind of item is one more member of this union and one more branch in NoticeStack.svelte.
import type { Note } from "./protocol";

export type StackItem =
  | { kind: "note"; key: string; at: number; note: Note }
  | { kind: "pages"; key: string; at: number }
  | { kind: "opened"; key: string; at: number }
  | { kind: "link-failed"; key: string; at: number };

/** Newest first. Equal times keep the order given, so a tie never reshuffles the stack. */
export function orderStack(items: readonly StackItem[]): StackItem[] {
  return items
    .map((item, index) => ({ item, index }))
    .sort((first, second) => second.item.at - first.item.at || first.index - second.index)
    .map(({ item }) => item);
}

/** The time a group of pages counts as: its newest page. */
export function newestOf(stamps: readonly string[]): number {
  return stamps.reduce((newest, stamp) => Math.max(newest, Date.parse(stamp) || 0), 0);
}
