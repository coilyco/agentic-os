// An operator login the daemon is running (COI-4701): aws or gcloud, not a seat's own
// sign-in, which is login.ts. Reference: references/operator-logins.md.

export type OperatorLoginState = "starting" | "waiting" | "finishing" | "done" | "failed";

export interface OperatorLogin {
  id: string;
  provider: string;
  title: string;
  state: OperatorLoginState;
  /** The sign-in page. Empty until this device may type, and once the login is over. */
  url: string;
  /** The code AWS shows, to compare with the page. */
  userCode: string;
  /** gcloud waits for the code its page shows. */
  needsCode: boolean;
  error: string;
  /** The seat that asked, empty for the person. */
  seat: string;
}

const STATES: readonly string[] = ["starting", "waiting", "finishing", "done", "failed"];

const text = (value: unknown): string => (typeof value === "string" ? value : "");

/** A link the card will open. The daemon already holds it to the provider's hosts. */
const webAddress = (value: unknown): string => (text(value).startsWith("https://") ? text(value) : "");

export function parseOperatorLogins(value: unknown): OperatorLogin[] {
  if (!Array.isArray(value)) return [];
  return value.flatMap((item: Record<string, unknown> | null) => {
    const id = text(item?.id);
    const state = text(item?.state);
    if (!item || !id || !STATES.includes(state)) return [];
    return [{
      id,
      provider: text(item.provider),
      title: text(item.title) || text(item.provider),
      state: state as OperatorLoginState,
      url: webAddress(item.url),
      userCode: text(item.user_code),
      needsCode: item.needs_code === true,
      error: text(item.error),
      seat: text(item.seat),
    }];
  });
}

export const loginOver = (login: OperatorLogin): boolean => login.state === "done" || login.state === "failed";

/** What the card list shows: live logins, and the end of one this page already showed. */
export function shownLogins(list: readonly OperatorLogin[], seen: ReadonlySet<string>, putOff: readonly string[]): OperatorLogin[] {
  return list.filter((each) => !putOff.includes(each.id) && (!loginOver(each) || seen.has(each.id)));
}
