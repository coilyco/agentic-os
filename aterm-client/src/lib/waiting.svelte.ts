// Everything that waits on Kai: the one list the Seats page and the pill read (COI-6385).
// A row is a thing, not a seat, so a seat with a question and a page left is two rows.
import { stalledAtStart, stalledText } from "./age";
import { app, goToAsk, openByPerson, openPage, openSeatOn, showPage } from "./app.svelte";
import { machineRows } from "./machine-rows";
import { atPrompt, otherSeats } from "./machine-seats";
import { clearNotice, notices } from "./notices.svelte";
import { openPageFromNotification, openSeatFromNotification } from "./push.svelte";

export interface WaitingItem {
  key: string;
  kind: "notice" | "ask" | "page" | "opened" | "seat";
  role: string;
  identity: string;
  /** What it waits for, in the words the row shows. */
  what: string;
  /** When a note arrived. Others have no time worth showing. */
  at: number | null;
  open: () => void;
  /** The seat it came from, whatever `open` goes to (COI-6385). */
  openSeat: () => void;
  /** Present on a note only: the others leave when what they wait for is answered. */
  clear?: () => void;
}

/** In the order a person meets them: notes, questions, pages, then parked seats. */
export function waitingItems(now: number): WaitingItem[] {
  // Another machine's seats come from the hosts list, so a prompt there counts too.
  const remote = otherSeats(machineRows(app.hosts, app.attachedHostId, app.selectedHostId), app.attachedHostId);
  const seat = (id: string) => app.sessions.find((session) => session.id === id);
  const items: WaitingItem[] = [];
  for (const note of notices.list) {
    const text = note.body ? `${note.title}: ${note.body}` : note.title;
    // The machine it came from, so a ping opens its seat there when attached elsewhere.
    const there = note.host && note.host !== app.attachedHostId ? app.hosts.find((host) => host.id === note.host) : undefined;
    const toSeat = () => (there ? openSeatOn(there, note.session) : openSeatFromNotification(note.session));
    items.push({
      key: `notice:${note.id}`, kind: "notice", role: note.role, identity: note.identity || note.session, what: text, at: note.at,
      open: () => {
        clearNotice(note.id);
        if (note.page) openPageFromNotification(note.page);
        else toSeat();
      },
      openSeat: toSeat,
      clear: () => clearNotice(note.id),
    });
  }
  for (const ask of Object.values(app.asks)) {
    const asker = seat(ask.session);
    if (asker) items.push({ key: `ask:${ask.id}`, kind: "ask", role: asker.role, identity: asker.identity, what: (ask.question || ask.header).trim(), at: null, open: () => goToAsk(ask), openSeat: () => openByPerson(ask.session) });
  }
  for (const page of Object.values(app.artifacts)) {
    const owner = seat(page.session);
    if (page.waiting && !page.seatEnded && owner) items.push({ key: `page:${page.id}`, kind: "page", role: owner.role, identity: owner.identity, what: page.title, at: null, open: () => openPage(page.id), openSeat: () => openByPerson(page.session) });
  }
  for (const page of app.openedPages) {
    const owner = seat(page.sessionId);
    if (owner) items.push({ key: `opened:${page.id}`, kind: "opened", role: owner.role, identity: owner.identity, what: "Opened a page", at: null, open: () => showPage(page.id), openSeat: () => openByPerson(page.sessionId) });
  }
  for (const each of app.sessions) {
    if (stalledAtStart(each, now)) items.push({ key: `seat:${each.id}`, kind: "seat", role: each.role, identity: each.identity, what: stalledText(each), at: null, open: () => openByPerson(each.id), openSeat: () => openByPerson(each.id) });
  }
  for (const group of remote) {
    for (const each of group.sessions.filter(atPrompt)) {
      items.push({ key: `seat:${group.host.id}:${each.id}`, kind: "seat", role: each.role, identity: each.identity, what: `Waiting on a prompt, on ${group.label}`, at: null, open: () => openSeatOn(group.host, each.id), openSeat: () => openSeatOn(group.host, each.id) });
    }
  }
  return items;
}
