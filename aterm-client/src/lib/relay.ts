// A worker's question relayed to a director (COI-3241). The asking seat answers it, and
// the director's pane points there (COI-4420).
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
