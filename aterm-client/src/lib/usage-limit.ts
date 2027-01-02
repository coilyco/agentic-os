// A seat stopped on its plan's usage limit, read from its codex rollout.

export interface UsageLimit {
  /** When the binding window resets, in ms. Absent when the rollout did not say. */
  until?: number;
  /** The daemon read the reset as passed. */
  over?: boolean;
}

export function toUsageLimit(view: { until?: string; over?: boolean }): UsageLimit {
  const until = Date.parse(view.until ?? "");
  return { ...(Number.isFinite(until) ? { until } : {}), ...(view.over === true ? { over: true } : {}) };
}

/** Whether the reset has passed, so the seat can be told to carry on. */
export function limitOver(limit: UsageLimit, now: number): boolean {
  return limit.over === true || (limit.until !== undefined && now >= limit.until);
}

const DAY_MS = 86_400_000;

/** A clock time in this device's zone, with the weekday when it is a day or more away. */
export function localClock(at: number, now: number, zone?: string): string {
  const far = Math.abs(at - now) >= DAY_MS;
  return new Date(at).toLocaleString(undefined, { ...(far ? { weekday: "short" } : {}), hour: "numeric", minute: "2-digit", ...(zone ? { timeZone: zone } : {}) });
}

/** What the state slot says for a limited seat. This device's clock flips it to over. */
export function limitText(limit: UsageLimit, now: number, clock: (at: number, now: number) => string = localClock): string {
  if (limit.until === undefined) return "⚠ usage limit";
  if (now >= limit.until) return `⚠ limit over at ${clock(limit.until, now)}`;
  return `⚠ limit until ${clock(limit.until, now)}`;
}
