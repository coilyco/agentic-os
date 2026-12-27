// The notification area: mixed items heading the main column (COI-5213, COI-5263).
// A new kind is one more union member and one branch in NoticeStack.svelte.
import type { Ask, Note, SecretAsk, StashedDraft } from "./protocol";

export type StackItem =
  | { kind: "note"; key: string; at: number; note: Note }
  | { kind: "pages"; key: string; at: number }
  | { kind: "opened"; key: string; at: number }
  | { kind: "ask"; key: string; at: number; ask: Ask }
  | { kind: "secret"; key: string; at: number; secret: SecretAsk }
  | { kind: "link-failed"; key: string; at: number }
  | { kind: "sign-in"; key: string; at: number }
  | { kind: "stash"; key: string; at: number; unseen: StashedDraft[] };

/** Newest first. Equal times keep the order given, so a tie never reshuffles. */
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
