// Where this build finds Treehouse accounts and the broker, from build config and never
// source. A build that sets neither has no accounts surface and keeps the direct path.

export interface TreehouseConfig {
  accountsUrl: string;
  brokerUrl: string;
  /** Sign in on accounts' own page in the system browser, as an app must. */
  hop: boolean;
  /** The pages API. Unset, no hosted pages list. */
  pagesUrl: string | null;
  /** Where a person's browser opens this client, for a page's own address. */
  clientUrl: string | null;
  /** The accounts origin on this page's own site, which keeps its sign-in in a cookie. */
  sessionUrl: string | null;
}

interface Env {
  VITE_TREEHOUSE_ACCOUNTS_URL?: string;
  VITE_TREEHOUSE_BROKER_URL?: string;
  VITE_TREEHOUSE_SIGNIN?: string;
  VITE_TREEHOUSE_PAGES_URL?: string;
  VITE_TREEHOUSE_PAGE_LINK?: string;
  VITE_TREEHOUSE_SESSION_URL?: string;
  VITE_ATERM_APP?: string;
}

function origin(value: string | undefined): string | null {
  if (!value) return null;
  try {
    const url = new URL(value);
    return url.protocol === "https:" || url.protocol === "http:" ? url.origin : null;
  } catch {
    return null;
  }
}

/** An address with its path kept, since a client can be served under one. */
function address(value: string | undefined): string | null {
  return origin(value) === null ? null : new URL(value!).href;
}

/** Both addresses, or null: half a configuration is no configuration. */
export function treehouseConfig(env: Env = import.meta.env): TreehouseConfig | null {
  const accountsUrl = origin(env.VITE_TREEHOUSE_ACCOUNTS_URL);
  const brokerUrl = origin(env.VITE_TREEHOUSE_BROKER_URL);
  return accountsUrl && brokerUrl ? { accountsUrl, brokerUrl, hop: env.VITE_TREEHOUSE_SIGNIN === "hop" || env.VITE_ATERM_APP === "1", pagesUrl: origin(env.VITE_TREEHOUSE_PAGES_URL), clientUrl: address(env.VITE_TREEHOUSE_PAGE_LINK), sessionUrl: origin(env.VITE_TREEHOUSE_SESSION_URL) } : null;
}
