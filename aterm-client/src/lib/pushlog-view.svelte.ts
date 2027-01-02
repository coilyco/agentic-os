// What the Notifications page and the Seats entry read (COI-6416). It sits apart from
// the store so the store never imports the app.
import { app } from "./app.svelte";
import { type Push, sections } from "./pushlog";
import { pushlog } from "./pushlog.svelte";

/** A page that no longer waits was answered, so its ping asks nothing now. */
export function answered(note: Push): boolean {
  const page = note.page ? Object.values(app.artifacts).find((each) => each.id === note.page) : undefined;
  return !!page && !page.waiting;
}

/** The history split into "Needs you" and "FYI". */
export const pushSections = () => sections(pushlog.list, answered);
