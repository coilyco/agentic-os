// Treehouse pages client: the account's hosted pages and a signed URL to open
// one. The list needs no machine online, and the URL is never stored.

export interface PageEntry {
  page: string;
  title: string;
  files: number;
  bytes: number;
  created: string;
  updated: string;
}

export interface PageView {
  page: string;
  url: string;
  /** Seconds since the epoch, as treehouse.pages.view.v1 sends it. */
  expires: number;
}

/** A treehouse.error.v1 reply, or a network failure with status 0. */
export class PagesError extends Error {
  constructor(
    readonly code: string,
    message: string,
    readonly status: number,
  ) {
    super(message);
  }
}

export interface PagesOptions {
  /** The pages API origin. */
  baseUrl: string;
  /** A read-scope pages token. `fresh` asks for a new one after a refusal. */
  readToken: (fresh: boolean) => Promise<string>;
  fetch?: typeof fetch;
  now?: () => number;
}

// Less time left than this and a view URL is signed again: a page loads its assets under
// the same signature, so one opened just before expiry would lose them.
export const VIEW_REUSE_MS = 60_000;

/** What a person reads at a removed page, from a list, a link, or the open reader. */
export const PAGE_REMOVED = "This page was removed.";

/** The frame's sandbox, pinned by a test: scripts run and forms fire `submit`.
 *  The pages server's policy keeps form-action at 'none' (COI-5573). */
export const PAGE_SANDBOX = "allow-scripts allow-forms";

export class PagesClient {
  readonly #base: string;
  readonly #readToken: PagesOptions["readToken"];
  readonly #fetch: typeof fetch;
  readonly #now: () => number;
  readonly #views = new Map<string, PageView>();

  constructor(options: PagesOptions) {
    this.#base = options.baseUrl.replace(/\/+$/, "");
    this.#readToken = options.readToken;
    this.#fetch = options.fetch ?? ((...args) => fetch(...args));
    this.#now = options.now ?? Date.now;
  }

  /** The account's pages, newest update first. */
  async list(): Promise<PageEntry[]> {
    return (await this.#request<{ pages: PageEntry[] }>("GET", "/v1/pages")).pages;
  }

  /** A URL to open the page, reused with a minute left. `fresh` asks again. */
  async view(page: string, options: { fresh?: boolean } = {}): Promise<PageView> {
    const held = this.#views.get(page);
    if (!options.fresh && held && held.expires * 1000 - this.#now() > VIEW_REUSE_MS) return held;
    this.#views.delete(page);
    const view = await this.#request<PageView>("POST", `/v1/pages/${encodeURIComponent(page)}/view`);
    this.#views.set(page, view);
    return view;
  }

  /** Forgets one page's URL, as its removal does: a held one would serve a stale copy. */
  drop(page: string): void {
    this.#views.delete(page);
  }

  /** Forgets every URL, as signing out does. */
  forget(): void {
    this.#views.clear();
  }

  async #request<T>(method: string, path: string): Promise<T> {
    // A read token lives ten minutes at most, so a refusal retries once with a new one.
    try {
      return await this.#send<T>(method, path, await this.#readToken(false));
    } catch (error) {
      if (!(error instanceof PagesError) || error.status !== 401) throw error;
      return this.#send<T>(method, path, await this.#readToken(true));
    }
  }

  async #send<T>(method: string, path: string, token: string): Promise<T> {
    let response: Response;
    try {
      response = await this.#fetch(this.#base + path, { method, headers: { Authorization: `Bearer ${token}` } });
    } catch {
      throw new PagesError("network", "The pages server could not be reached.", 0);
    }
    const text = await response.text();
    let json: Record<string, unknown> = {};
    try {
      json = text ? (JSON.parse(text) as Record<string, unknown>) : {};
    } catch {
      // A proxy's HTML error page is still an error, and its status says which.
    }
    if (!response.ok) throw new PagesError(String(json.error ?? "bad_request"), String(json.message ?? "The pages server refused the request."), response.status);
    return json as T;
  }
}
