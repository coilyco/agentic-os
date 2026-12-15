// What a seat card says under its name (COI-5075): one summary, never a row of labels.

export interface Summary {
  text: string;
  /** How long ago the line was set, once it stops looking current. */
  old: string;
  tone: "said" | "warn" | "danger" | "quiet";
}

export interface SummaryParts {
  /** Why a launch failed. A failed seat has no work to describe. */
  failure?: string | undefined;
  /** A state a person acts on that nothing else on the card shows. */
  blocked?: string | undefined;
  /** The seat's own line about its work, and its age once old. */
  said?: { text: string; old: string } | undefined;
  lastReply?: string | undefined;
  /** What the seat is at, for a card with nothing else to say. */
  state: string;
}

/** A reply is markdown over many lines. The card draws plain words. */
const plain = (text: string): string => text.replace(/\*\*|`/g, "").replace(/\s+/g, " ").trim();

export function seatSummary({ failure, blocked, said, lastReply, state }: SummaryParts): Summary {
  if (failure !== undefined) return { text: failure, old: "", tone: "danger" };
  if (blocked) return { text: blocked, old: "", tone: "warn" };
  if (said) return { text: said.text, old: said.old, tone: "said" };
  const reply = plain(lastReply ?? "");
  if (reply) return { text: reply, old: "", tone: "said" };
  return { text: state, old: "", tone: "quiet" };
}
