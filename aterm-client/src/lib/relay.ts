// A worker's question relayed to a director. The asking seat answers it, and
// the director's pane points there.
import type { Ask } from "./protocol";

/** The director seat whose pane points at this ask, or null when none does. */
export function pointerSeatOf(ask: Ask, live: ReadonlySet<string>): string | null {
  const { cardSeat, session } = ask;
  return cardSeat && cardSeat !== session && live.has(cardSeat) && live.has(session) ? cardSeat : null;
}

/** What a row says about the asks that concern its seat, or null when none does. */
export function askerLine(asks: readonly Ask[], seat: string, live: ReadonlySet<string>, nameOf: (id: string) => string): string | null {
  if (asks.some((ask) => ask.session === seat)) return "asking you";
  const pointed = asks.find((ask) => pointerSeatOf(ask, live) === seat);
  return pointed ? `${nameOf(pointed.session)} asks you` : null;
}

/** The ask that arrived first, so a seat with several leads with the longest waiting. */
export function oldestAsk(asks: readonly Ask[], arrived: Readonly<Record<string, number>>): Ask | undefined {
  return [...asks].sort((a, b) => (arrived[a.id] ?? Infinity) - (arrived[b.id] ?? Infinity))[0];
}

/** What a row says in place of "asking you": the ask card's question, else its header.
 * A director's row names the worker. Null when no ask concerns the seat. */
export function askTitle(asks: readonly Ask[], seat: string, live: ReadonlySet<string>, nameOf: (id: string) => string, arrived: Readonly<Record<string, number>>): string | null {
  const own = oldestAsk(
    asks.filter((ask) => ask.session === seat),
    arrived,
  );
  const pointed = own ? undefined : oldestAsk(asks.filter((ask) => pointerSeatOf(ask, live) === seat), arrived);
  const ask = own ?? pointed;
  const title = (ask?.question || ask?.header || "").trim();
  if (!ask || !title) return null;
  return pointed ? `${nameOf(pointed.session)} asks: ${title}` : title;
}
