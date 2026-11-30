// Live sessions as peers: every instance on every harness gets its own tab,
// so two sessions of one name, or one on claude and one on codex, never fold into one.
import { originWords } from "./idle-close";
import type { Host, Session } from "./protocol";
import type { Role } from "./roster";

/** The pool slot after `<role>-<identity>` ("2", "3"), or "" for the bare name. */
export function sessionCode(session: Pick<Session, "id" | "role" | "identity">): string {
  const prefix = `${session.role}-${session.identity.toLowerCase()}-`;
  return session.id.startsWith(prefix) ? session.id.slice(prefix.length) : "";
}

/** Pinned first, then roster order so a role's instances sit together, then name. */
export function orderSessions(sessions: readonly Session[], roles: readonly Role[], pinned: (session: Session) => boolean = () => false): Session[] {
  const rank = new Map(roles.map((role, index) => [role.slug, index]));
  const place = (session: Session) => rank.get(session.role) ?? roles.length;
  return [...sessions].sort((a, b) => Number(pinned(b)) - Number(pinned(a)) || place(a) - place(b) || a.id.localeCompare(b.id));
}

/** A session whose role the roster does not list still gets a tab, drawn neutral. */
export function roleFor(session: Pick<Session, "role" | "identity" | "seat">, roles: readonly Role[]): Role {
  return (
    roles.find((role) => role.slug === session.role) ?? {
      slug: session.role,
      displayName: session.role,
      purpose: "",
      color: "var(--muted)",
      identity: session.identity,
      launchable: false,
      seats: [],
    }
  );
}

/** A session tab's accessible name, since identity repeats across instances. */
export function sessionLabel(session: Session, role: Role, activity: string): string {
  const code = sessionCode(session);
  const parts = [`${session.identity}, ${role.displayName} on ${session.seat}`];
  if (code) parts.push(`session ${code}`);
  parts.push(activity);
  const where = originWords(session.origin);
  if (where) parts.push(where);
  if (session.degraded.length) parts.push(`started without ${session.degraded.join(", ")}`);
  return parts.join(", ");
}

/** A failed launch keeps its tab but is not running. Count `.running`, not the list. */
export function splitSessions<T extends Pick<Session, "state">>(sessions: readonly T[]): { running: T[]; failed: T[] } {
  return {
    running: sessions.filter((session) => session.state !== "failed"),
    failed: sessions.filter((session) => session.state === "failed"),
  };
}

/** Live seats against the limit, "2 of 2", or the count alone with none (COI-4110). */
export function seatsText(running: number, limit?: number): string {
  return limit ? `${running} of ${limit}` : `${running}`;
}

/** Attached host: count the list the Running heading lists, not the connect probe. */
export function hostRunning(host: Host, attachedHostId: string | null, sessions: readonly Session[]): number | null {
  if (host.status.kind !== "online") return null;
  return host.id === attachedHostId ? splitSessions(sessions).running.length : host.status.sessionCount;
}
