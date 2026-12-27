// What a hosted page's tabs share about one sign-in (references/web-session.md).
// The session is a cookie on the session host, which no script here can read.

export type SessionNews = { type: "signed-out" } | { type: "signed-in"; accountId: string };

export interface WebSessionHost {
  /** The accounts origin that holds the cookie, on the page's own site. */
  url: string;
  /** Runs one spend of the cookie at a time, across every tab. */
  exclusive<T>(run: () => Promise<T>): Promise<T>;
  /** Tells the other tabs, never this one. */
  tell(news: SessionNews): void;
  hear(listener: (news: SessionNews) => void): void;
  /** A sign-out accounts has not confirmed, which a reload must not undo. */
  signOutOwed(): boolean;
  oweSignOut(owed: boolean): void;
}

const NAME = "treehouse.session";
const OWED = "treehouse.signout-owed.v1";

export function browserSessionHost(url: string): WebSessionHost {
  const channel = typeof BroadcastChannel === "function" ? new BroadcastChannel(NAME) : null;
  return {
    url: url.replace(/\/+$/, ""),
    // Without Web Locks, accounts' short grace on a spent cookie is what covers a race.
    exclusive: <T>(run: () => Promise<T>) => (navigator.locks ? (navigator.locks.request(NAME, run) as Promise<T>) : run()),
    tell: (news) => channel?.postMessage(news),
    hear: (listener) => channel?.addEventListener("message", (event) => listener(event.data as SessionNews)),
    signOutOwed: () => {
      try {
        return localStorage.getItem(OWED) !== null;
      } catch {
        return false;
      }
    },
    oweSignOut: (owed) => {
      try {
        if (owed) localStorage.setItem(OWED, "1");
        else localStorage.removeItem(OWED);
      } catch {
        // Storage can be off. An unheard sign-out is then forgotten on reload.
      }
    },
  };
}

let restoring: Promise<void> | null = null;

/** Notes a restore while it runs, so a page link waits before leaving to sign in. */
export function trackRestore(run: Promise<void>): Promise<void> {
  const tracked: Promise<void> = run.finally(() => {
    if (restoring === tracked) restoring = null;
  });
  restoring = tracked;
  return tracked;
}

export const restoreUnderway = (): Promise<void> | null => restoring;
