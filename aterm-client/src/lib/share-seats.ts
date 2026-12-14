// The share sheet's seats: every live one on every host this device can list, newest
// reply first. Design: references/android-sharetarget.md (COI-4928).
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

export function rankSeats(lists: readonly { host: Host; sessions: readonly Session[] }[]): SeatChoice[] {
  return lists
    .flatMap(({ host, sessions }) => sessions.filter((session) => session.state !== "failed").map((session) => ({ hostId: host.id, hostLabel: host.label, session })))
    .sort((a, b) => recency(b.session) - recency(a.session) || a.session.id.localeCompare(b.session.id));
}

/** Hosts to ask over a short socket: online daemons other than the attached one, each
 * machine once, however many addresses reach it. */
export function hostsToAsk(hosts: readonly Host[], attachedId: string | null): Host[] {
  const seen = new Set<string>();
  const attached = hosts.find((host) => host.id === attachedId);
  if (attached?.daemonId) seen.add(attached.daemonId);
  return hosts.filter((host) => {
    if (host.id === attachedId || host.kind !== "daemon" || host.brokered || host.status.kind !== "online") return false;
    if (!host.daemonId) return true;
    if (seen.has(host.daemonId)) return false;
    seen.add(host.daemonId);
    return true;
  });
}

export interface Missing {
  host: Host;
  why: "checking" | "unreachable" | "open";
}

/** What the list is missing, said rather than left out in silence. */
export function missingHosts(hosts: readonly Host[], attachedId: string | null, failed: ReadonlySet<string>): Missing[] {
  return hosts.flatMap((host): Missing[] => {
    if (host.id === attachedId || host.kind !== "daemon") return [];
    // A brokered host is listed only once opened, since its list needs the account.
    if (host.brokered) return [{ host, why: "open" }];
    if (host.status.kind === "checking") return [{ host, why: "checking" }];
    return host.status.kind === "unreachable" || failed.has(host.id) ? [{ host, why: "unreachable" }] : [];
  });
}
