// The person's unsent drafts a daemon stashed out of seats' boxes (COI-5489).
// Frames: .agents/skills/tooling-aterm-client/references/draft-stash.md
import type { Session, StashedDraft } from "./protocol";
import type { Role } from "./roster";

/** The whole stash, newest first. A row with no id or text is dropped. */
export function decodeDrafts(raw: unknown): StashedDraft[] {
  if (!Array.isArray(raw)) return [];
  const text = (value: unknown): string => (typeof value === "string" ? value : "");
  const time = (value: unknown): number => Date.parse(text(value)) || 0;
  const drafts = (raw as Record<string, unknown>[]).flatMap((each): StashedDraft[] => {
    const id = text(each?.id);
    const body = text(each?.text);
    if (!id || !body) return [];
    return [{ id, session: text(each.session), ref: text(each.ref), role: text(each.role), identity: text(each.identity), by: text(each.by), text: body, typedAt: time(each.typed_at), stashedAt: time(each.stashed_at), seen: each.seen === true }];
  });
  return drafts.sort((first, second) => second.stashedAt - first.stashedAt);
}

/** "Imp-Dragonfly, Frontend Engineer": the seat's name, then its role's display name. */
export function draftSeat(draft: StashedDraft, roles: readonly Role[]): string {
  const role = roles.find((each) => each.slug === draft.role)?.displayName ?? draft.role;
  const who = draft.identity || draft.session;
  return role && role !== who ? `${who}, ${role}` : who;
}

/** The seat the draft was typed in, if it is still the same one and not a reused name. */
export function seatOf(draft: StashedDraft, sessions: readonly Session[]): Session | undefined {
  return sessions.find((each) => each.id === draft.session && (!draft.ref || !each.ref || each.ref === draft.ref));
}

/** A seat's own drafts, then those of ended seats, so none is stranded. */
export function draftsAt(drafts: readonly StashedDraft[], sessions: readonly Session[], session: Session): StashedDraft[] {
  const own = drafts.filter((draft) => seatOf(draft, sessions)?.id === session.id);
  return [...own, ...drafts.filter((draft) => !seatOf(draft, sessions))];
}

/** Stashes the person did not make and has not put away, which get one quiet line. */
export function unseenStashes(drafts: readonly StashedDraft[]): StashedDraft[] {
  return drafts.filter((draft) => !draft.seen && draft.by !== "operator");
}

export function stashedLine(unseen: readonly StashedDraft[], roles: readonly Role[]): string {
  if (unseen.length !== 1) return `Stashed ${unseen.length} unsent drafts.`;
  return `Stashed your unsent draft for ${draftSeat(unseen[0]!, roles)}.`;
}
