import type { Note } from "./protocol";

// The dev host's notes: `?notes=1` leaves a long one and a short one, so the stack under
// the text entry can be looked at in a browser at 320px (COI-5244).
export function mockNotes(search: string): { on: boolean; list: () => Note[]; dismiss: (id: string) => Note[] } {
  const on = new URLSearchParams(search).get("notes") === "1";
  const at = Date.now();
  let notes: Note[] = on
    ? [
        { id: "n2", session: "eng-platform-curious-beetle", role: "eng-platform", identity: "Curious Beetle", text: `A near-full-length note.\n${"w".repeat(900)}`, at },
        { id: "n1", session: "sysadmin-senior-spry-turtle", role: "sysadmin-senior", identity: "Spry Turtle", text: "A short one.", at: at - 60_000 },
      ]
    : [];
  return { on, list: () => notes, dismiss: (id) => (notes = notes.filter((each) => each.id !== id)) };
}
