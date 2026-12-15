// One Hosts row per daemon, however many routes reach it (COI-4788). Only the daemon's
// own id joins two routes. A route that never gave one, because it does not answer, folds
// into the one machine of its short name as `stale` (COI-4933). Daemons whose welcomes
// name one machine then share its row, each still opened on its own (COI-5053).
import type { Host } from "./protocol";

/** One daemon's routes: the one that is opened, and the ones folded away. */
export interface DaemonRoutes {
  host: Host;
  also: Host[];
}

export interface MachineRow extends DaemonRoutes {
  /** The machine's name. `host` is the route the row opens. */
  label: string;
  /** Every route's host id, of every daemon, the shown one included. */
  ids: string[];
  /** Routes to this machine that do not answer. Never the shown one. */
  stale: Host[];
  /** The machine's other daemons, as a pod beside its host's own. */
  beside: DaemonRoutes[];
}

export const daemonsOf = (row: MachineRow): DaemonRoutes[] => [{ host: row.host, also: row.also }, ...row.beside];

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

/** A daemon's machine, as an answering route last said it, else any route. */
function nodeOfRow(row: MachineRow): Host["node"] {
  const routes = [row.host, ...row.also];
  return (routes.find((host) => host.node && host.status.kind === "online") ?? routes.find((host) => host.node))?.node;
}

/** Who names the machine: outside a container, then this device's, then the shortest. */
function nameOrder(a: MachineRow, b: MachineRow): number {
  const contained = (row: MachineRow): number => (nodeOfRow(row)?.contained ? 1 : 0);
  const away = (row: MachineRow): number => (row.ids.includes("local") ? 0 : 1);
  return contained(a) - contained(b) || away(a) - away(b) || a.label.length - b.label.length || a.label.localeCompare(b.label);
}

/** Joins the rows of one machine. The attached or picked daemon stays the one opened. */
function joinNodes(rows: MachineRow[], attached: string | null, selected: string | null): MachineRow[] {
  const nodes = new Map<string, MachineRow[]>();
  for (const row of rows) {
    const key = nodeOfRow(row)?.key ?? `row:${row.host.id}`;
    const group = nodes.get(key);
    if (group) group.push(row);
    else nodes.set(key, [row]);
  }
  return [...nodes.values()].map((group) => {
    const [named, ...rest] = [...group].sort(nameOrder) as [MachineRow, ...MachineRow[]];
    if (rest.length === 0) return named;
    const shown = group.find((row) => row.ids.includes(attached ?? "")) ?? group.find((row) => row.ids.includes(selected ?? "")) ?? named;
    return {
      host: shown.host,
      also: shown.also,
      label: named.label,
      ids: group.flatMap((row) => row.ids),
      stale: group.flatMap((row) => row.stale),
      beside: group.filter((row) => row !== shown).map(({ host, also }) => ({ host, also })),
    };
  });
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
  const daemons = [...groups.values()].map((group): MachineRow => {
    const host = group.reduce((best, each) => (rank(each, attached, selected) < rank(best, attached, selected) ? each : best));
    // This machine is "this Mac" by any route. Elsewhere the account's name shows.
    const named = group.find((each) => each.id === "local") ?? group.find((each) => each.brokered) ?? host;
    const stale = folded.get(group) ?? [];
    return { host, label: named.label, ids: [...group, ...stale].map((each) => each.id), also: group.filter((each) => each !== host), stale, beside: [] };
  });
  return joinNodes(daemons, attached, selected);
}
