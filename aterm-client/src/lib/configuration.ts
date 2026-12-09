// What the Configuration Roles tab shows, from the roster the host already sends
// (COI-3348). Read only: nothing here writes to the host.
import type { Role, Seat } from "./roster";

export interface RoleRow {
  slug: string;
  name: string;
  /** The name a seat of this role takes now. */
  seat: string;
  /** The names later seats take, in the order the host lists them. */
  pool: string[];
  color: string;
  /** One line a harness, each with its model and effort. An older host gets one line. */
  runs: string[];
}

export type RolesState =
  | { kind: "no-host" }
  | { kind: "no-roles" }
  /** `unreported`: the host is too old to say which model any role launches on. */
  | { kind: "roles"; rows: RoleRow[]; stale: boolean; unreported: boolean };

/** `online` is a host answering. One that stopped keeps its last roles, marked stale. */
export function rolesState(attached: boolean, online: boolean, roles: Role[]): RolesState {
  if (!attached) return { kind: "no-host" };
  if (roles.length === 0) return { kind: "no-roles" };
  const unreported = roles.every((role) => role.seats.every((seat) => seat.model === undefined));
  return { kind: "roles", rows: roles.map(rowOf), stale: !online, unreported };
}

function launchLine({ harness, model, effort }: Seat): string {
  if (!model && !effort) return `${harness} // default`;
  return `${harness} // ${model || "default model"} // ${effort ? `${effort} effort` : "default effort"}`;
}

function runsOf(seats: Seat[]): string[] {
  // A launch is pinned by role and harness, so one seat speaks for its harness.
  const each = [...new Map(seats.map((seat) => [seat.harness, seat])).values()];
  if (!each.length) return [];
  if (each.some((seat) => seat.model === undefined)) return [each.map((seat) => seat.harness).join(", ")];
  return each.map(launchLine);
}

export function rowOf(role: Role): RoleRow {
  return {
    slug: role.slug,
    name: role.displayName,
    seat: role.identity,
    pool: role.alternates ?? [],
    color: role.color,
    runs: runsOf(role.seats),
  };
}
