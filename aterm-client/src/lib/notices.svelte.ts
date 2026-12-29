import type { Notify } from "./protocol";
import { addNotice, type Notice, dropNotice, dropSeatNotices, loadNotices, loadSeen, reconcile, storeNotices, storeSeen, tidySeen, type SeenNote } from "./notices";

/** This device's unopened coordinator pings, kept until opened or cleared. */
export const notices = $state<{ list: Notice[] }>({ list: loadNotices() });
// Notes put away that a daemon keeps, until that daemon has been told.
let seen: SeenNote[] = loadSeen();
// Set by the app, which holds the connection this file must not import.
let tell: (host: string | undefined, id: string) => void = () => {};
export const onNoticeSeen = (send: typeof tell): void => void (tell = send);

const keep = (list: Notice[]): void => {
  notices.list = list;
  storeNotices(list);
};

// A note a daemon keeps is marked seen there, so no device lists it again (COI-6389).
const putAway = (gone: readonly Notice[]): void => {
  const held = gone.filter((note) => note.kept);
  if (!held.length) return;
  const now = Date.now();
  seen = tidySeen([...held.map((note) => ({ id: note.id, ...(note.host ? { host: note.host } : {}), at: now })), ...seen], now);
  storeSeen(seen);
  for (const note of held) tell(note.host, note.id);
};

/** A ping from `host`. `kept` is a daemon that holds it. Returns false for one already
 * put away, which a replay brings back before the daemon has heard. */
export function recordNotice(note: Notify, host?: string, kept = false): boolean {
  if (seen.some((each) => each.id === note.id)) return false;
  keep(addNotice(notices.list, { ...note, ...(host ? { host } : {}), ...(kept ? { kept: true as const } : {}) }, Date.now()));
  return true;
}
/** A ping read where it arrived, the seat on screen. */
export const noticeRead = (note: Notify, host: string | undefined): void => putAway([{ ...note, ...(host ? { host } : {}), kept: true }]);
export const clearNotice = (id: string): void => {
  putAway(notices.list.filter((note) => note.id === id));
  keep(dropNotice(notices.list, id));
};
export const clearAllNotices = (): void => {
  putAway(notices.list);
  keep([]);
};
export const seatOpenedNotices = (session: string): void => {
  const next = dropSeatNotices(notices.list, session);
  if (next.length === notices.list.length) return;
  putAway(notices.list.filter((note) => !next.includes(note)));
  keep(next);
};
/** What `host` still holds unseen, after any device cleared one. */
export function noticesHeld(host: string, unseen: readonly string[]): void {
  const next = reconcile(notices.list, host, unseen);
  if (next.length !== notices.list.length) keep(next);
}
/** The put-away notes `host` has not been told, sent when it is attached. */
export const pendingSeen = (host: string): string[] => seen.filter((each) => !each.host || each.host === host).map((each) => each.id);
/** `host` has heard these, so they are no longer owed. */
export function heardSeen(host: string, unseen: readonly string[]): void {
  const next = seen.filter((each) => !each.host || each.host !== host || unseen.includes(each.id));
  if (next.length !== seen.length) {
    seen = next;
    storeSeen(seen);
  }
}
