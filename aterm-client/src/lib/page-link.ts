// A page named by the launch address or a tap waits here until the account can read it
// . Session storage, so it outlives the sign-in redirect in the same tab.
const KEY = "treehouse.openPage.v1";
const HOST_KEY = "treehouse.openPageHost.v1";
const PAGE_ID = /^pg_[a-z2-7]{20}$/;
// The shape accounts mints, per treehouse.defs.v1.
const DAEMON_ID = /^dmn_[0-9A-Za-z]{10,40}$/;

/** A machine's account id as accounts mints one, else null. */
export function daemonIdOf(value: unknown): string | null {
  return typeof value === "string" && DAEMON_ID.test(value) ? value : null;
}

/** A page id as the pages service mints one, else null. */
export function pageId(value: unknown): string | null {
  return typeof value === "string" && PAGE_ID.test(value) ? value : null;
}

// A page's own path, `p/<id>` under the client's base, with an optional slug (COI-5509).
const PAGE_PATH = /\/p\/(pg_[a-z2-7]{20})(?:\/[^/]*)?$/;

/** The page an address names, by its path, else by the older `?page=`. */
export function pageFromLocation(search: string, pathname = ""): string | null {
  return pageId(PAGE_PATH.exec(pathname)?.[1]) ?? pageId(new URLSearchParams(search).get("page"));
}

/** A page's own path under the client's base, which ends in a slash. */
export function pagePath(base: string, page: string): string {
  return `${base}p/${page}`;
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
