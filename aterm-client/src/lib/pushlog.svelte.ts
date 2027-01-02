import type { Notify } from "./protocol";
import { addPush, donePush, loadPushes, type Push, storePushes } from "./pushlog";

/** Every ping this device was sent in the last week, newest first (COI-6416). */
export const pushlog = $state<{ list: Push[] }>({ list: loadPushes() });

const keep = (list: Push[]): void => {
  pushlog.list = list;
  storePushes(list);
};

/** A ping from `host`, once per id, since a replay brings the same one again. */
export function recordPush(note: Notify, host?: string): void {
  if (pushlog.list.some((each) => each.id === note.id)) return;
  keep(addPush(pushlog.list, { ...note, ...(host ? { host } : {}) }, Date.now()));
}

/** What the daemon kept, added oldest first. Asks it says were cleared close. */
export function recordLog(pings: readonly Notify[], seen: readonly string[], host?: string): void {
  for (const note of [...pings].reverse()) recordPush(note, host);
  const cleared = pushlog.list.filter((note) => note.needs && !note.done && seen.includes(note.id));
  if (cleared.length) keep(cleared.reduce((list, note) => donePush(list, note.id), pushlog.list));
}

/** A person put a "Needs you" row away as dealt with. It stays listed, under FYI. */
export const markDone = (id: string): void => keep(donePush(pushlog.list, id));
