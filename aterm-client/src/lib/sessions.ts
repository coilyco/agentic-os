// Live sessions as peers: every instance on every harness gets its own tab,
// so two sessions of one name, or one on claude and one on codex, never fold into one.
import type { Host, Session } from "./protocol";
import type { Role } from "./roster";

type Named = Pick<Session, "id" | "role" | "identity" | "given">;

/** The pool slot after `<role>-<identity>` ("2", "3"), or "" for the bare name. */
export function sessionCode(session: Named): string {
  const prefix = `${session.role}-${(session.given ?? session.identity).toLowerCase().replace(/[^a-z0-9]+/g, "-")}-`;
  return session.id.startsWith(prefix) ? session.id.slice(prefix.length) : "";
}

/** The seats as Kai names them: a numbered pool slot, or a name held twice, carries an
 * ordinal, so no two live seats answer to one name (COI-4736). */
export function nameSeats(sessions: readonly Session[]): Session[] {
  const slot = (session: Session) => (/^\d+$/.test(sessionCode(session)) ? sessionCode(session) : "");
  return sessions.map((session) => {
    const twin = sessions.some((other) => other.id !== session.id && other.identity === session.identity && slot(other) !== "");
    const ordinal = slot(session) || (twin && sessionCode(session) === "" ? "1" : "");
    return ordinal ? { ...session, identity: `${session.identity} ${ordinal}`, given: session.identity } : session;
  });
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
  if (session.degraded.length) parts.push(`started without ${session.degraded.join(", ")}`);
  const warnings = session.notices?.length ?? 0;
  if (warnings) parts.push(`${warnings} ${warnings === 1 ? "warning" : "warnings"} from ${session.seat}`);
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
  if (host.id === attachedHostId) return splitSessions(sessions).running.length;
  return host.seats ? splitSessions(host.seats).running.length : host.status.sessionCount;
}
