// One Hosts row per daemon, however many routes reach it (COI-4788). Only the daemon's
// own id joins two routes. A route that never gave one, because it does not answer, folds
// into the one machine of its short name as `stale` (COI-4933).
import type { Host } from "./protocol";

export interface MachineRow {
  /** The route the row shows and opens. */
  host: Host;
  label: string;
  /** Every route's host id, the shown one included. */
  ids: string[];
  /** The routes folded away. */
  also: Host[];
  /** Routes to this machine that do not answer. Never the shown one. */
  stale: Host[];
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

/** `ser8`, from a label or an address's host name, `ser8` or `ser8.local`. */
function shortNames(host: Host): string[] {
  const names = [host.label];
  try {
    const { hostname } = new URL(host.address);
    // A number or loopback names no machine: `127` is shared by every local route.
    if (!/^[\d.]+$|^\[|^localhost$/.test(hostname)) names.push(hostname);
  } catch {
    // Not a URL, so the label is all the name it has.
  }
  return names.map((name) => name.toLowerCase().split(".")[0] ?? "").filter(Boolean);
}

/** Moves each dead route with no id into the one identified group of its name. */
function foldStale(groups: Map<string, Host[]>, attached: string | null): Map<Host[], Host[]> {
  const identified = [...groups.values()].filter((group) => group.some(daemonOf));
  const stale = new Map<Host[], Host[]>();
  for (const [key, group] of [...groups]) {
    const [only] = group;
    if (!only || group.length > 1 || daemonOf(only) || only.id === attached || only.status.kind !== "unreachable") continue;
    const names = shortNames(only);
    const matches = identified.filter((other) => other.some((each) => shortNames(each).some((name) => names.includes(name))));
    if (matches.length !== 1) continue;
    stale.set(matches[0]!, [...(stale.get(matches[0]!) ?? []), only]);
    groups.delete(key);
  }
  return stale;
}

export function machineRows(hosts: readonly Host[], attached: string | null, selected: string | null): MachineRow[] {
  const groups = new Map<string, Host[]>();
  for (const host of hosts) {
    const key = daemonOf(host) ?? `row:${host.id}`;
    const group = groups.get(key);
    if (group) group.push(host);
    else groups.set(key, [host]);
  }
  const folded = foldStale(groups, attached);
  return [...groups.values()].map((group) => {
    const host = group.reduce((best, each) => (rank(each, attached, selected) < rank(best, attached, selected) ? each : best));
    // This machine is "this Mac" by any route. Elsewhere the account's name shows.
    const named = group.find((each) => each.id === "local") ?? group.find((each) => each.brokered) ?? host;
    const stale = folded.get(group) ?? [];
    return { host, label: named.label, ids: [...group, ...stale].map((each) => each.id), also: group.filter((each) => each !== host), stale };
  });
}
