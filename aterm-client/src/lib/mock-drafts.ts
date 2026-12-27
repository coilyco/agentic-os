// The stash the dev Mock host holds with `?drafts` (COI-5489): one stashed on its own
// from a live seat, one from a seat that has since ended.
import type { HostEvent, StashedDraft } from "./protocol";

export const MOCK_DRAFT_SEAT = "frontend-eng-imp-dragonfly-dj99";

export function mockDrafts(search: string, emit: (event: HostEvent) => void) {
  const now = Date.now();
  const base = { role: "frontend-eng", ref: "", by: "auto", seen: false, stashedAt: now - 60_000 };
  let drafts: StashedDraft[] = new URLSearchParams(search).has("drafts")
    ? [
        { ...base, id: "d1", session: MOCK_DRAFT_SEAT, identity: "Imp-Dragonfly", typedAt: now - 25 * 3_600_000, text: "before you merge, check the card at 320px\nand walk it with the keyboard" },
        { ...base, id: "d2", session: "frontend-eng-gone", identity: "Spry-Turtle", by: "prod-director-griffin", seen: true, typedAt: now - 3 * 3_600_000, stashedAt: now - 120_000, text: "can you also look at the footer" },
      ]
    : [];
  const publish = (next: StashedDraft[]) => {
    drafts = next;
    emit({ type: "drafts", drafts });
  };
  return {
    current: (): HostEvent | null => (drafts.length ? { type: "drafts", drafts } : null),
    /** The draft restore typed back, or undefined when it has no seat to go to. */
    restore(id: string, live: (session: string) => boolean): StashedDraft | undefined {
      const draft = drafts.find((each) => each.id === id);
      if (!draft || !live(draft.session)) {
        emit({ type: "draft_refused", text: "That seat has ended, so copy the text instead." });
        return undefined;
      }
      publish(drafts.filter((each) => each.id !== id));
      return draft;
    },
    discard: (id: string) => publish(drafts.filter((each) => each.id !== id)),
    see: (id: string) => publish(drafts.map((each) => (each.id === id ? { ...each, seen: true } : each))),
  };
}
