// The seats on machines this page is not attached to. The attached machine's
// seats are the live list, so it never appears here.
import { ageText } from "./age";
import { daemonOf, daemonsOf, type DaemonRoutes, type MachineRow } from "./machine-rows";
import type { Host, Session } from "./protocol";
import type { Role } from "./roster";
import { nameSeats } from "./sessions";
import { limitText } from "./usage-limit";

export interface SeatGroup {
  /** The route a tap opens the seat through. */
  host: Host;
  label: string;
  sessions: Session[];
  listing: "listed" | "asking" | "failed" | "locked";
  /** The machine's row, shared by the groups of its daemons. */
  machine: string;
}

/** A daemon attached by any route has the live list, so it has no group. */
const elsewhere = (daemon: DaemonRoutes, attached: string | null): boolean => ![daemon.host, ...daemon.also].some((host) => host.id === attached);
const routesOf = (daemon: DaemonRoutes): Host[] => [daemon.host, ...daemon.also].filter((host) => host.kind === "daemon" && host.status.kind === "online");
export const machineKey = (row: MachineRow): string => [...row.ids].sort()[0]!;

/** One group per other answering daemon with seats, the attached machine's first. */
export function otherSeats(rows: readonly MachineRow[], attached: string | null): SeatGroup[] {
  const here = rows.find((row) => row.ids.includes(attached ?? ""));
  return rows
    .flatMap((row) =>
      daemonsOf(row).flatMap((daemon): SeatGroup[] => {
        if (!elsewhere(daemon, attached)) return [];
        const routes = routesOf(daemon);
        const about = { label: row.label, machine: machineKey(row) };
        const listed = routes.find((host) => host.seats);
        if (listed) return listed.seats!.length ? [{ ...about, host: listed, sessions: nameSeats(listed.seats!), listing: "listed" }] : [];
        const [first] = routes;
        return first ? [{ ...about, host: first, sessions: [], listing: routes.some((host) => host.seatsLocked) ? "locked" : routes.some((host) => host.seatsFailed) ? "failed" : "asking" }] : [];
      }),
    )
    .sort((a, b) => Number(b.machine === (here && machineKey(here))) - Number(a.machine === (here && machineKey(here))) || a.label.localeCompare(b.label) || a.machine.localeCompare(b.machine));
}

/** Broker routes worth a ticket: the ones no direct route to the same machine covers. */
export function brokeredToAsk(rows: readonly MachineRow[], attached: string | null): Host[] {
  return rows.flatMap(daemonsOf).flatMap((daemon) => {
    if (!elsewhere(daemon, attached)) return [];
    const routes = routesOf(daemon);
    if (routes.some((host) => !host.brokered)) return [];
    const brokered = routes.find((host) => host.brokered && daemonOf(host));
    return brokered ? [brokered] : [];
  });
}

/** Another machine's seat is pinned as its daemon says, else by its role's default. */
export const rolePinned = (session: Pick<Session, "role" | "pinned">, roles: readonly Role[]): boolean =>
  session.pinned ?? roles.find((role) => role.slug === session.role)?.pinnedByDefault === true;

/** A seat at a prompt wants a person, and says so before anything else. */
export const atPrompt = (session: Session): boolean => session.screen === "prompt";

export function remoteStateText(session: Session, now: number): string {
  if (session.state === "failed") return "launch failed";
  if (atPrompt(session)) return "waiting on a prompt";
  if (session.limit) return limitText(session.limit, now);
  if (session.screen === "starting") return "starting";
  if (session.state === "working") return "working";
  if (session.quietSince === undefined) return "idle";
  return `idle ${ageText(Math.max(0, (now - session.quietSince) / 1000))}`;
}

/** A hidden role's quiet seats leave these groups too. One that wants a person stays. */
export function withoutHidden(groups: readonly SeatGroup[], hidden: readonly string[]): { groups: SeatGroup[]; hidden: number } {
  let gone = 0;
  const shown = groups.flatMap((group): SeatGroup[] => {
    const sessions = group.sessions.filter((session) => !hidden.includes(session.role) || atPrompt(session) || session.state === "failed");
    gone += group.sessions.length - sessions.length;
    return group.listing === "listed" && sessions.length === 0 ? [] : [{ ...group, sessions }];
  });
  return { groups: shown, hidden: gone };
}
