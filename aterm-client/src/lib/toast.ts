// The mobile signal for a seat that starts waiting: one toast, never a jump.

/** How long a toast stays untouched. A touch, hover or focus holds it (COI-3906). */
export const TOAST_MS = 8_000;

/** How far a swipe sideways, or half of it upward, carries the toast away. */
export const SWIPE_PX = 80;

export interface ToastSeat {
  sessionId: string;
  identity: string;
  kind: "asking" | "artifact" | "opened";
  pageId?: string;
}

export interface Toast {
  /** The seat a tap opens: the first one waiting. */
  sessionId: string;
  /** Seats the toast stands for, so the count can be read without the words. */
  count: number;
  text: string;
  /** For a page, the one a tap opens in the reader instead of the seat (COI-3330). */
  pageId?: string;
  /** For a coordinator ping, its id: a tap opens that row on the Notifications page. */
  noteId?: string;
}

/** Waiting seats but the one on screen, as one toast: first named, rest counted. */
export function toastFor(waiting: readonly ToastSeat[], open: string | null): Toast | null {
  const others = waiting.filter((seat) => seat.sessionId !== open);
  const first = others[0];
  if (!first) return null;
  const said = first.kind === "asking" ? `${first.identity} is asking` : first.kind === "opened" ? `${first.identity} opened a page` : `${first.identity} left you a page`;
  const more = others.length - 1;
  return { sessionId: first.sessionId, count: others.length, text: more > 0 ? `${said}, and ${more} more waiting` : said, ...(first.kind === "artifact" && first.pageId ? { pageId: first.pageId } : {}) };
}
