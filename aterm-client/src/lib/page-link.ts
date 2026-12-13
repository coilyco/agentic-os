// A page named by the launch address or a tap waits here until the account can read it
// (COI-4648). Session storage, so it outlives the sign-in redirect in the same tab.
const KEY = "treehouse.openPage.v1";
const PAGE_ID = /^pg_[a-z2-7]{20}$/;

/** A page id as the pages service mints one, else null. */
export function pageId(value: unknown): string | null {
  return typeof value === "string" && PAGE_ID.test(value) ? value : null;
}

/** The page the address that opened the client names, in `?page=`. */
export function pageFromLocation(search: string): string | null {
  return pageId(new URLSearchParams(search).get("page"));
}

let held: string | null = null;

export function keepPage(page: string): void {
  held = page;
  try {
    sessionStorage.setItem(KEY, page);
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

export function dropPage(): void {
  held = null;
  try {
    sessionStorage.removeItem(KEY);
  } catch {
    // Nothing kept.
  }
}
