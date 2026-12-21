// The share sheet's seats: the attached host's live list and every other machine's
// (machine-seats.ts), newest reply first. Design: references/android-sharetarget.md.
import { daemonsOf, type MachineRow } from "./machine-rows";
import type { SeatGroup } from "./machine-seats";
import type { Host, Session } from "./protocol";

export interface SeatChoice {
  hostId: string;
  hostLabel: string;
  session: Session;
}

/** When a seat last had something to say: its last finished reply, else last output. */
export const recency = (session: Session): number => session.lastReplyAt ?? session.quietSince ?? session.stateSince ?? 0;

/** One key per seat, since two hosts may each hold a seat of the same name. */
export const seatKey = (hostId: string, sessionId: string): string => `${hostId}\n${sessionId}`;

export function rankSeats(lists: readonly { host: Host; label: string; sessions: readonly Session[] }[]): SeatChoice[] {
  return lists
    .flatMap(({ host, label, sessions }) => sessions.filter((session) => session.state !== "failed").map((session) => ({ hostId: host.id, hostLabel: label, session })))
    .sort((a, b) => recency(b.session) - recency(a.session) || a.session.id.localeCompare(b.session.id));
}

export interface Missing {
  label: string;
  why: "checking" | "unreachable" | "locked";
}

/** What the list is missing, said rather than left out in silence. */
export function missingSeats(rows: readonly MachineRow[], groups: readonly SeatGroup[], attachedId: string | null): Missing[] {
  const missing = rows.flatMap((row) =>
    daemonsOf(row).flatMap((daemon): Missing[] => {
      const all = [daemon.host, ...daemon.also];
      if (all.some((host) => host.id === attachedId)) return [];
      const routes = all.filter((host) => host.kind === "daemon");
      if (routes.length === 0) return [];
      const group = groups.find((each) => all.some((host) => host.id === each.host.id));
      if (group) return group.listing === "listed" ? [] : [{ label: row.label, why: group.listing === "asking" ? "checking" : group.listing === "locked" ? "locked" : "unreachable" }];
      // An online daemon with no group listed no seats, which leaves nothing out.
      if (routes.some((host) => host.status.kind === "online")) return [];
      return [{ label: row.label, why: routes.some((host) => host.status.kind === "checking") ? "checking" : "unreachable" }];
    }),
  );
  // One line per machine, the first daemon's reason standing for it.
  return missing.filter((one, index) => missing.findIndex((each) => each.label === one.label) === index);
}
