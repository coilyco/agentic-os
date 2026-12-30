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

/** A person put a "Needs you" row away as dealt with. It stays listed, under FYI. */
export const markDone = (id: string): void => keep(donePush(pushlog.list, id));
