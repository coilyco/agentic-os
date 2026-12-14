// A page named by the launch address or a tap waits here until the account can read it
// (COI-4648). Session storage, so it outlives the sign-in redirect in the same tab.
const KEY = "treehouse.openPage.v1";
const HOST_KEY = "treehouse.openPageHost.v1";
const PAGE_ID = /^pg_[a-z2-7]{20}$/;
// The shape accounts mints, per treehouse.defs.v1.
const DAEMON_ID = /^dmn_[0-9A-Za-z]{10,40}$/;

/** A page id as the pages service mints one, else null. */
export function pageId(value: unknown): string | null {
  return typeof value === "string" && PAGE_ID.test(value) ? value : null;
}

/** The page the address that opened the client names, in `?page=`. */
export function pageFromLocation(search: string): string | null {
  return pageId(new URLSearchParams(search).get("page"));
}

/** The machine that keeps the page, in `?host=`, when a machine does (COI-4965). */
export function hostFromLocation(search: string): string | null {
  const value = new URLSearchParams(search).get("host");
  return value !== null && DAEMON_ID.test(value) ? value : null;
}

let held: string | null = null;
let heldHost: string | null = null;

export function keepPage(page: string, host: string | null = null): void {
  held = page;
  heldHost = host;
  try {
    sessionStorage.setItem(KEY, page);
    if (host) sessionStorage.setItem(HOST_KEY, host);
    else sessionStorage.removeItem(HOST_KEY);
  } catch {
    // Storage can be off. The page then opens only with no redirect in between.
  }
}

export function keptPage(): string | null {
  try {
    return held ?? pageId(sessionStorage.getItem(KEY));
  } catch {
    return held;
  }
}

export function keptHost(): string | null {
  try {
    if (held) return heldHost;
    const value = sessionStorage.getItem(HOST_KEY);
    return value !== null && DAEMON_ID.test(value) ? value : null;
  } catch {
    return heldHost;
  }
}

export function dropPage(): void {
  held = null;
  heldHost = null;
  try {
    sessionStorage.removeItem(KEY);
    sessionStorage.removeItem(HOST_KEY);
  } catch {
    // Nothing kept.
  }
}
