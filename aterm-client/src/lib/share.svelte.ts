// The shared files waiting for a seat, and when to ask the plugin for more.
import { MAX_ATTACHMENTS } from "./attach";
import { skipWords, takeShared, type Shared } from "./share-target";

export const share = $state({
  /** Shared files and words no seat has taken yet. */
  pending: null as Shared | null,
  open: false,
});

/** Adds a take to what waits, so a second share while the sheet is open loses nothing. */
export function merge(pending: Shared | null, next: Shared): Shared {
  const have = pending?.files ?? [];
  const room = Math.max(0, MAX_ATTACHMENTS - have.length);
  const over = next.files.slice(room);
  for (const file of over) file.release?.();
  return {
    files: [...have, ...next.files.slice(0, room)],
    text: [pending?.text, next.text].filter(Boolean).join("\n"),
    notes: [...(pending?.notes ?? []), ...next.notes, ...over.map((file) => skipWords(file.name, "too_many"))],
  };
}

/** Asks the plugin what Android handed over, and opens the sheet if there is any. */
export async function checkShares(take: typeof takeShared = takeShared): Promise<void> {
  const got = await take();
  if (!got) return;
  share.pending = merge(share.pending, got);
  share.open = true;
}

export function discard(): void {
  for (const file of share.pending?.files ?? []) file.release?.();
  share.pending = null;
  share.open = false;
}
