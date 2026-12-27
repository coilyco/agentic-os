/// <reference types="vite/client" />

interface ImportMetaEnv {
  readonly VITE_ATERM_DAEMON_WS?: string;
  readonly VITE_ATERM_HOSTED?: string;
  readonly VITE_ATERM_APP?: string;
  readonly VITE_ATERM_LOCAL_HOST?: string;
  readonly VITE_ATERM_LOCAL_LABEL?: string;
  readonly VITE_SENTRY_DSN?: string;
  /** Set only by the Windows app's build. Nothing is sent without the person's yes. */
  readonly VITE_TREEHOUSE_APP_SENTRY_DSN?: string;
  /** Where Treehouse accounts and the broker answer. Set both or neither. */
  readonly VITE_TREEHOUSE_ACCOUNTS_URL?: string;
  readonly VITE_TREEHOUSE_BROKER_URL?: string;
  /** "hop" signs in on accounts' page in the system browser. An app build always does. */
  readonly VITE_TREEHOUSE_SIGNIN?: string;
  /** The Treehouse pages API. Unset, no hosted pages list. */
  readonly VITE_TREEHOUSE_PAGES_URL?: string;
  /** Where a browser opens this client. Unset, a browser build uses its own address. */
  readonly VITE_TREEHOUSE_PAGE_LINK?: string;
  /** The accounts origin on the page's own site. Set, one sign-in covers every tab. */
  readonly VITE_TREEHOUSE_SESSION_URL?: string;
}

declare const __ATERM_BUILD__: string;
/** The client commit's time as the stamp shows it, or "" when unread. */
declare const __ATERM_BUILD_TIME__: string;
