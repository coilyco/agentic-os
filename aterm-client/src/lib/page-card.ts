// The card a Treehouse page address draws in a message (COI-5135). It reads only this
// device's own connection, so the address's origin decides nothing and nothing is
// fetched. references/link-preview.md.
import type { Host, SeatArtifact } from "./protocol";
import type { PageEntry } from "./treehouse-pages";

export type PageState = "waiting" | "answered" | "open" | "ended" | "unread";

export interface PageCardFacts {
  title: string;
  /** The seat that hosts it, or what kind of page it is where no seat is known. */
  from: string;
  /** The machine that keeps it, when this device can name one. */
  where: string;
  state: PageState;
  /** One line a person reads, so a screen reader hears it as well. Never colour alone. */
  stateText: string;
}

export interface PageCardSources {
  artifacts: Readonly<Record<string, SeatArtifact>>;
  sessions: readonly { id: string; identity: string }[];
  published: readonly PageEntry[];
  hosts: readonly Pick<Host, "id" | "label" | "daemonId" | "brokered">[];
  attachedHostId: string | null;
}

const daemonOf = (host: PageCardSources["hosts"][number]): string | undefined => host.brokered?.daemonId ?? host.daemonId;

/** The state of a hosted page. A rev above 0 means someone wrote to its store. */
export function stateOf(page: Pick<SeatArtifact, "waiting" | "seatEnded" | "storeRev">): PageState {
  if (page.waiting && !page.seatEnded) return "waiting";
  if ((page.storeRev ?? 0) > 0) return "answered";
  return page.seatEnded ? "ended" : "open";
}

const WORDS: Record<PageState, string> = {
  waiting: "Waiting for your answer",
  answered: "Answered",
  open: "Open, not waiting",
  ended: "Its seat has ended",
  unread: "Not read yet. Open it to connect.",
};

/** What an address shows: the attached machine's page, a published one, else unread. */
export function pageCardFacts(page: string, host: string | null, from: PageCardSources): PageCardFacts {
  const attached = from.hosts.find((each) => each.id === from.attachedHostId);
  const seatPage = from.artifacts[page];
  if (seatPage && seatPage.origin === "treehouse") {
    const state = stateOf(seatPage);
    const seat = from.sessions.find((each) => each.id === seatPage.session)?.identity ?? seatPage.session;
    return { title: seatPage.title || "A page", from: seat, where: attached?.label ?? "", state, stateText: state === "answered" ? `Answered, rev ${seatPage.storeRev}` : WORDS[state] };
  }
  const published = from.published.find((each) => each.page === page);
  if (published) return { title: published.title || "A page", from: "Published page", where: "Treehouse pages", state: "open", stateText: WORDS.open };
  const named = host ? from.hosts.find((each) => daemonOf(each) === host) : undefined;
  return { title: "A Treehouse page", from: "", where: named?.label ?? (host ? "another machine" : ""), state: "unread", stateText: WORDS.unread };
}
