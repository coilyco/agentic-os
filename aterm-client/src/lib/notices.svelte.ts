import type { Notify } from "./protocol";
import { addNotice, dropNotice, dropSeatNotices, loadNotices, storeNotices } from "./notices";

/** This device's unopened coordinator pings, kept until opened or cleared. */
export const notices = $state<{ list: Notify[] }>({ list: loadNotices() });

const keep = (list: Notify[]): void => {
  notices.list = list;
  storeNotices(list);
};

export const recordNotice = (note: Notify): void => keep(addNotice(notices.list, note, Date.now()));
export const clearNotice = (id: string): void => keep(dropNotice(notices.list, id));
export const clearAllNotices = (): void => keep([]);
export const seatOpenedNotices = (session: string): void => {
  const next = dropSeatNotices(notices.list, session);
  if (next.length !== notices.list.length) keep(next);
};
