// One Hosts row per daemon, however many routes reach it (COI-4788). Only the daemon's
// own id joins routes, never a name or an address: an id that is absent joins nothing.
import type { Host } from "./protocol";

export interface MachineRow {
  /** The route the row shows and opens. */
  host: Host;
  label: string;
  /** Every route's host id, the shown one included. */
  ids: string[];
  /** The routes folded away. */
  also: Host[];
}

export const daemonOf = (host: Host): string | undefined => host.brokered?.daemonId ?? host.daemonId;

/** How a route got into the list, as the host page words it. */
export function routeOf(host: Host): string {
  if (host.brokered) return "through the broker";
  if (host.found) return "found on tailnet";
  return host.id.startsWith("saved:") ? "saved on this device" : "on this device";
}

/** Lower wins. The attached route stays the row, so it is never listed twice. */
function rank(host: Host, attached: string | null, selected: string | null): number {
  if (host.id === attached) return 0;
  if (host.id === selected) return 1;
  const online = host.status.kind === "online";
  // A broker row has no seat count, so a direct route that answers beats it.
  const route = host.id === "local" ? 0 : host.id.startsWith("saved:") ? 1 : host.found ? 2 : 3;
  if (online && !host.brokered) return 2 + route;
  if (online) return 6;
  return host.brokered ? 11 : 7 + route;
}

export function machineRows(hosts: readonly Host[], attached: string | null, selected: string | null): MachineRow[] {
  const groups = new Map<string, Host[]>();
  for (const host of hosts) {
    const key = daemonOf(host) ?? `row:${host.id}`;
    const group = groups.get(key);
    if (group) group.push(host);
    else groups.set(key, [host]);
  }
  return [...groups.values()].map((group) => {
    const host = group.reduce((best, each) => (rank(each, attached, selected) < rank(best, attached, selected) ? each : best));
    // This machine is "this Mac" by any route. Elsewhere the account's name shows.
    const named = group.find((each) => each.id === "local") ?? group.find((each) => each.brokered) ?? host;
    return { host, label: named.label, ids: group.map((each) => each.id), also: group.filter((each) => each !== host) };
  });
}
