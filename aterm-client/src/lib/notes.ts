// Notes a seat left for the person (COI-5213): the daemon's `notes` frame, decoded, and the
// words that say who left one. The frames: .agents/skills/tooling-aterm-client/references/notes.md
import type { Note } from "./protocol";
import type { Role } from "./roster";

/** The daemon's whole set, newest first. A row with no id or no text is not a note, and a time that does not parse reads as 0. */
export function decodeNotes(raw: unknown): Note[] {
  if (!Array.isArray(raw)) return [];
  const text = (value: unknown): string => (typeof value === "string" ? value : "");
  const notes = (raw as Record<string, unknown>[]).flatMap((each): Note[] => {
    const id = text(each?.id);
    const body = text(each?.text);
    if (!id || !body.trim()) return [];
    const at = Date.parse(text(each.at));
    return [{ id, session: text(each.session), role: text(each.role), identity: text(each.identity), text: body, at: Number.isNaN(at) ? 0 : at }];
  });
  // Stable, so notes with one time keep the daemon's order.
  return notes.sort((first, second) => second.at - first.at);
}

/** "Imp-Dragonfly, Frontend Engineer": the seat's name, then its role as the roster names it. */
export function noteWho(note: Note, roles: readonly Role[]): string {
  const role = roles.find((each) => each.slug === note.role)?.displayName ?? note.role;
  const who = note.identity || note.session || "A seat";
  return role && role !== who ? `${who}, ${role}` : who;
}
