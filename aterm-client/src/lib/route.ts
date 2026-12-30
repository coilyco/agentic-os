// The address hash naming what is on screen, so it links, reloads and steps (COI-6366).
// The hash, not the path: a page's own path (`/p/<id>`) is taken.

export interface Shown {
  selectedSession: string | null;
  selectedRole: string | null;
  settingsOpen: boolean;
  configurationOpen: boolean;
  linearOpen: boolean;
  notificationsOpen: boolean;
  notificationFocus: string | null;
}

export type Route = { kind: "seat"; id: string } | { kind: "role"; slug: string } | { kind: "settings" } | { kind: "configuration" } | { kind: "linear" } | { kind: "notifications"; note?: string };

const WORD = /^[A-Za-z0-9._~-]{1,160}$/;

/** The route a screen is on, null on the overview. A seat wins, as on screen. */
export function routeOf(shown: Shown): Route | null {
  if (shown.selectedSession) return { kind: "seat", id: shown.selectedSession };
  if (shown.settingsOpen) return { kind: "settings" };
  if (shown.configurationOpen) return { kind: "configuration" };
  if (shown.linearOpen) return { kind: "linear" };
  if (shown.notificationsOpen) return { kind: "notifications", ...(shown.notificationFocus ? { note: shown.notificationFocus } : {}) };
  if (shown.selectedRole) return { kind: "role", slug: shown.selectedRole };
  return null;
}

/** The hash for a route, with its leading `#`. */
export function hashOf(route: Route): string {
  if (route.kind === "seat") return `#/seat/${encodeURIComponent(route.id)}`;
  if (route.kind === "role") return `#/role/${encodeURIComponent(route.slug)}`;
  if (route.kind === "notifications" && route.note) return `#/notifications/${encodeURIComponent(route.note)}`;
  return `#/${route.kind}`;
}

/** The route a hash names, or null for any hash that is not one of these. */
export function parseHash(hash: string): Route | null {
  const [, area, rest, ...more] = hash.replace(/^#/, "").split("/");
  if (more.length) return null;
  const word = rest === undefined ? null : decodeWord(rest);
  if (area === "seat" && word) return { kind: "seat", id: word };
  if (area === "role" && word) return { kind: "role", slug: word };
  if (area === "notifications" && rest === undefined) return { kind: "notifications" };
  if (area === "notifications" && word) return { kind: "notifications", note: word };
  if (rest === undefined && (area === "settings" || area === "configuration" || area === "linear")) return { kind: area };
  return null;
}

function decodeWord(raw: string): string | null {
  try {
    const word = decodeURIComponent(raw);
    return WORD.test(word) ? word : null;
  } catch {
    return null;
  }
}

/** Whether two routes are the same screen. */
export function sameRoute(a: Route | null, b: Route | null): boolean {
  return a === b || (!!a && !!b && hashOf(a) === hashOf(b));
}
