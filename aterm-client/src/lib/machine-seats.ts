// The seats on machines this page is not attached to (COI-4933). The attached machine's
// seats are the live list, so it never appears here.
import { ageText } from "./age";
import { daemonOf, type MachineRow } from "./machine-rows";
import type { Host, Session } from "./protocol";
import { nameSeats } from "./sessions";
import { limitText } from "./usage-limit";

export interface SeatGroup {
  /** The route a tap opens the seat through. */
  host: Host;
  label: string;
  sessions: Session[];
  listing: "listed" | "asking" | "failed";
}

const elsewhere = (row: MachineRow, attached: string | null): boolean => !row.ids.includes(attached ?? "");
const routesOf = (row: MachineRow): Host[] => [row.host, ...row.also].filter((host) => host.kind === "daemon" && host.status.kind === "online");

/** One group per other answering machine, by name. One with no seats is left out. */
export function otherSeats(rows: readonly MachineRow[], attached: string | null): SeatGroup[] {
  return rows
    .flatMap((row): SeatGroup[] => {
      if (!elsewhere(row, attached)) return [];
      const routes = routesOf(row);
      const listed = routes.find((host) => host.seats);
      if (listed) return listed.seats!.length ? [{ host: listed, label: row.label, sessions: nameSeats(listed.seats!), listing: "listed" }] : [];
      const [first] = routes;
      return first ? [{ host: first, label: row.label, sessions: [], listing: routes.some((host) => host.seatsFailed) ? "failed" : "asking" }] : [];
    })
    .sort((a, b) => a.label.localeCompare(b.label));
}

/** Broker routes worth a ticket: the ones no direct route to the same machine covers. */
export function brokeredToAsk(rows: readonly MachineRow[], attached: string | null): Host[] {
  return rows.flatMap((row) => {
    if (!elsewhere(row, attached)) return [];
    const routes = routesOf(row);
    if (routes.some((host) => !host.brokered)) return [];
    const brokered = routes.find((host) => host.brokered && daemonOf(host));
    return brokered ? [brokered] : [];
  });
}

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
