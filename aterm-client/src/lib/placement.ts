// Starting a seat with no host picked (COI-4101): each daemon's own weight, then the
// fewest running seats, then the name. Why: tooling-aterm-client/references/placement.md.
import type { Host } from "./protocol";

/** One host that will not take the seat, and why, in words for the person. */
export interface Passed {
  host: string;
  reason: string;
}

export interface PlacementPlan {
  /** The hosts to try, best first. A launch the host refuses moves on to the next. */
  order: Host[];
  passed: Passed[];
}

/** Each host as placement weighs it. `attachedLive` is false while that link is down. */
export function planPlacement(hosts: readonly Host[], running: (host: Host) => number | null, attachedHostId: string | null, attachedLive: boolean): PlacementPlan {
  const order: Host[] = [];
  const passed: Passed[] = [];
  for (const host of hosts) {
    const reason = passReason(host, attachedHostId, attachedLive);
    if (reason) passed.push({ host: host.label, reason });
    else order.push(host);
  }
  const load = (host: Host) => running(host) ?? Number.POSITIVE_INFINITY;
  order.sort((a, b) => weightOf(b) - weightOf(a) || load(a) - load(b) || a.label.localeCompare(b.label));
  return { order, passed };
}

/** A daemon that predates placement takes seats at 1, as a host never configured does. */
export function weightOf(host: Host): number {
  return host.placement ?? 1;
}

function passReason(host: Host, attachedHostId: string | null, attachedLive: boolean): string | null {
  // The scripted dev host never ran a seat anywhere, so it never takes one.
  if (host.kind === "mock") return "the scripted mock host runs no seats";
  if (host.id === attachedHostId && !attachedLive) return "not answering, the connection is down";
  if (host.status.kind === "unreachable") return `not answering, ${host.status.reason}`;
  if (host.status.kind === "checking") return "still being checked";
  // A brokered host is unlocked through accounts, so only the attached one is reachable.
  if (host.brokered && host.id !== attachedHostId) return "reached through the broker, open it to start a seat there";
  if (weightOf(host) <= 0) return "set to take no seat started without a host (placement 0)";
  return null;
}

/** The failure in one line, naming every host and its reason. */
export function placementFailure(role: string, passed: readonly Passed[]): string {
  if (passed.length === 0) return `No host is listed, so ${role} has nowhere to start. Add a host first.`;
  return `No host could start ${role}. ${passed.map((each) => `${each.host}: ${each.reason}.`).join(" ")}`;
}

// The last roster this device read, so a start needs no host attached first.
const KNOWN_ROLES = "aterm.known-roles.v1";

export function parseKnownRoles<T extends { slug: string; seats: unknown[] }>(text: string | null): T[] {
  try {
    const raw: unknown = JSON.parse(text ?? "null");
    if (!Array.isArray(raw)) return [];
    return raw.filter((each): each is T => typeof each === "object" && each !== null && typeof each.slug === "string" && Array.isArray(each.seats));
  } catch {
    return [];
  }
}

export function loadKnownRoles<T extends { slug: string; seats: unknown[] }>(): T[] {
  try {
    return parseKnownRoles<T>(localStorage.getItem(KNOWN_ROLES));
  } catch {
    return [];
  }
}

export function storeKnownRoles(roles: readonly unknown[]): void {
  try {
    localStorage.setItem(KNOWN_ROLES, JSON.stringify(roles));
  } catch {
    // Storage can be off (a private window). The roster then waits for a host.
  }
}
