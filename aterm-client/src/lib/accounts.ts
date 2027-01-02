// The client half of the Treehouse accounts server: passkey sign-up and sign-in, the
// session, and unlock tokens. A page holds the session in memory. An app given a store
// keeps the refresh token there (references/kept-session.md), and a hosted page given a
// session host keeps a cookie no script reads (references/web-session.md).
import type { TokenStore } from "./kept-session";
import { createCredential, getCredential, PasskeyError } from "./passkey";
import type { PageDecision } from "./protocol";
import type { SessionNews, WebSessionHost } from "./web-session";

export interface AccountsSession {
  accountId: string;
  name: string;
  accessToken: string;
  /** Milliseconds since the epoch, from the reply's expires_in. */
  accessExpiresAt: number;
}

export interface UnlockGrant {
  token: string;
  expiresIn: number;
}

/** One passkey on the account. A dated field is absent when accounts cannot say. */
export interface PasskeyInfo {
  id: string;
  label: string;
  /** The provider's name, from the authenticator's AAGUID. */
  provider?: string;
  created?: number;
  lastUsed?: number;
  /** The one that signed in this session. */
  current: boolean;
  transports: string[];
  backupEligible: boolean;
  backupState: boolean;
}

interface CredentialReply {
  id: string;
  label?: string;
  provider?: string;
  created?: number;
  last_used?: number;
  current?: boolean;
  transports?: string[];
  backup_eligible?: boolean;
  backup_state?: boolean;
}

const passkeyInfo = (each: CredentialReply): PasskeyInfo => ({
  id: each.id,
  label: each.label || "Passkey",
  ...(each.provider ? { provider: each.provider } : {}),
  ...(typeof each.created === "number" ? { created: each.created } : {}),
  ...(typeof each.last_used === "number" ? { lastUsed: each.last_used } : {}),
  current: each.current === true,
  transports: each.transports ?? [],
  backupEligible: each.backup_eligible === true,
  backupState: each.backup_state === true,
});

export interface OwnedDaemon {
  id: string;
  name: string;
  substrate: string;
  created: string;
}

/** A treehouse.error.v1 reply, or a network failure with status 0. */
export class AccountsError extends Error {
  constructor(
    readonly code: string,
    message: string,
    readonly status: number,
    readonly retryAfter?: number,
  ) {
    super(message);
  }
}

export interface AccountsOptions {
  /** The accounts origin, such as https://accounts.example.tech. */
  baseUrl: string;
  fetch?: typeof fetch;
  now?: () => number;
  /** The page host the passkey ceremony checks the relying party against. */
  hostname?: string;
  /** The app's secure store. With one, the hop asks accounts for a kept session. */
  store?: TokenStore;
  /** A hosted page's cookie session. With one, every tab signs in from it. */
  web?: WebSessionHost;
}

/** Renew this long before expiry, so a request never carries a dying token. */
const RENEW_BEFORE_MS = 60_000;

/** A cookie call holds the cross-tab lock, so a hung one is given up on. */
const WEB_TIMEOUT_MS = 15_000;

/** Accounts has no such route, or does not list this page. Nothing was spent. */
const noWebSession = (error: unknown) => error instanceof AccountsError && (error.status === 403 || error.status === 404);

interface SessionReply {
  access_token: string;
  expires_in: number;
  /** Absent from a cookie session, whose secret no reply carries. */
  refresh_token?: string;
  /** Once, on a kept session. Rests in the store with the refresh token. */
  uv_key?: string;
  account_id: string;
  name: string;
}

/** A kept entry: the refresh token, and the key that keeps its session verified. */
interface Kept {
  refresh: string;
  key: string | null;
}

// A token with no key stays a bare string, which is what every earlier build wrote.
function packKept(refresh: string, key: string | null): string {
  return key === null ? refresh : JSON.stringify({ refresh, key });
}

function unpackKept(value: string | null | undefined): Kept | null {
  if (!value) return null;
  if (!value.startsWith("{")) return { refresh: value, key: null };
  try {
    const parsed = JSON.parse(value) as { refresh?: unknown; key?: unknown };
    if (typeof parsed.refresh !== "string" || parsed.refresh === "") return null;
    return { refresh: parsed.refresh, key: typeof parsed.key === "string" && parsed.key !== "" ? parsed.key : null };
  } catch {
    return null;
  }
}

interface Ceremony {
  ceremony: string;
  options: unknown;
}

export class AccountsClient {
  #session: AccountsSession | null = null;
  #refreshToken: string | null = null;
  #uvKey: string | null = null;
  #kept = false;
  // The session is the browser's cookie, and no refresh token is held here.
  #cookie = false;
  #restored = false;
  // Bumped when the session ends or is replaced, so a late reply cannot bring it back.
  #epoch = 0;
  readonly #store: TokenStore | undefined;
  readonly #web: WebSessionHost | undefined;
  #elsewhere: (news: SessionNews["type"]) => void = () => undefined;
  // Refresh tokens work once and a spent one ends the session: callers share one request.
  #refreshing: Promise<AccountsSession> | null = null;
  #pages: { token: string; expiresAt: number } | null = null;
  #share: { token: string; expiresAt: number } | null = null;
  readonly #fetch: typeof fetch;
  readonly #now: () => number;
  readonly #base: string;
  readonly #hostname: string | undefined;

  constructor(options: AccountsOptions) {
    this.#base = options.baseUrl.replace(/\/+$/, "");
    this.#fetch = options.fetch ?? ((...args) => fetch(...args));
    this.#now = options.now ?? Date.now;
    this.#hostname = options.hostname;
    this.#store = options.store;
    this.#web = options.web;
    this.#web?.hear((news) => this.#heard(news));
  }

  /** Another tab signed in or out, and this one has already let go of what it must. */
  onElsewhere(listener: (news: SessionNews["type"]) => void): void {
    this.#elsewhere = listener;
  }

  /** True when this session came from the store, whatever it may now do. */
  get restored(): boolean {
    return this.#restored;
  }

  /** True when the session shows seats but cannot unlock typing: no key was kept. */
  get readOnly(): boolean {
    return this.#restored && this.#uvKey === null;
  }

  /** Who is signed in, or null. */
  get session(): AccountsSession | null {
    return this.#session;
  }

  async signUp(name: string): Promise<AccountsSession> {
    const begin = await this.#post<Ceremony>("/v1/auth/register/begin", { name });
    const credential = await this.#ceremony(() => createCredential({ publicKey: begin.options }, this.#hostname));
    return this.#begin(await this.#post<SessionReply>("/v1/auth/register/finish", { ceremony: begin.ceremony, credential }));
  }

  async signIn(): Promise<AccountsSession> {
    const begin = await this.#post<Ceremony>("/v1/auth/login/begin", {});
    const credential = await this.#ceremony(() => getCredential({ publicKey: begin.options }, this.#hostname));
    return this.#begin(await this.#post<SessionReply>("/v1/auth/login/finish", { ceremony: begin.ceremony, credential }));
  }

  /** The passkeys this account holds, and whether a Google sign-in is linked to it. */
  async passkeys(): Promise<{ passkeys: PasskeyInfo[]; googleLinked: boolean }> {
    const reply = await this.#authed<{ credentials: CredentialReply[]; google_linked?: boolean }>("GET", "/v1/auth/credentials");
    return { passkeys: reply.credentials.map(passkeyInfo), googleLinked: reply.google_linked === true };
  }

  /** Renames one passkey. Needs a session made with a passkey. */
  async renamePasskey(id: string, label: string): Promise<PasskeyInfo> {
    return passkeyInfo(await this.#authed<CredentialReply>("PATCH", `/v1/auth/credentials/${encodeURIComponent(id)}`, { label }));
  }

  /** The account's dismissals. Sending some merges them, and the whole set returns. */
  async pageDismissals(send: readonly PageDecision[] = []): Promise<PageDecision[]> {
    const reply = send.length
      ? await this.#authed<{ dismissals: PageDecision[] }>("POST", "/v1/page-dismissals", { decisions: send })
      : await this.#authed<{ dismissals: PageDecision[] }>("GET", "/v1/page-dismissals");
    return reply.dismissals;
  }

  /** Drops one passkey. Refusal: forbidden (the last, or a session without a passkey). */
  async removePasskey(id: string): Promise<void> {
    await this.#authed("DELETE", `/v1/auth/credentials/${encodeURIComponent(id)}`);
  }

  /** Trades the hop's one-use code for this window's session. Refusals: code_invalid. */
  async handoff(code: string, verifier: string): Promise<AccountsSession> {
    const web = this.#web;
    if (web) {
      try {
        return await web.exclusive(async () => {
          const reply = await this.#webPost<SessionReply>("handoff", { code, verifier });
          web.oweSignOut(false);
          const session = this.#begin(reply, true);
          web.tell({ type: "signed-in", accountId: session.accountId });
          return session;
        });
      } catch (error) {
        // An unreached or unwilling session host leaves a sign-in only this window holds.
        if (!noWebSession(error) && !(error instanceof AccountsError && error.status === 0)) throw error;
      }
    }
    const exchange = (keep: object) => this.#post<SessionReply>("/v1/auth/handoff", { code, verifier, ...keep });
    let reply: SessionReply;
    try {
      reply = await exchange(this.#store ? { keep: true } : {});
    } catch (error) {
      // An older accounts refuses the field before it spends the code.
      if (!this.#store || !(error instanceof AccountsError) || error.code !== "bad_request") throw error;
      reply = await exchange({});
    }
    const old = this.#cookie ? null : this.#session;
    const session = this.#begin(reply);
    if (old) void this.#request("POST", "/v1/auth/logout", undefined, old.accessToken).catch(() => undefined);
    if (this.#kept) await this.#keep(reply.refresh_token!);
    else await this.#store?.clear();
    return session;
  }

  /** Signs back in from the stored token or the cookie, or null with neither. */
  async restore(): Promise<AccountsSession | null> {
    if (this.#web) return this.#restoreCookie(this.#web);
    const kept = unpackKept(await this.#store?.read());
    if (!kept || this.#session) return null;
    this.#refreshToken = kept.refresh;
    this.#uvKey = kept.key;
    this.#kept = true;
    this.#restored = true;
    return this.refresh();
  }

  /** An access token with at least a minute left, renewed first when it has less. */
  async accessToken(): Promise<string> {
    const session = this.#session;
    if (!session) throw new AccountsError("unauthorized", "Sign in first.", 401);
    if (session.accessExpiresAt - this.#now() > RENEW_BEFORE_MS) return session.accessToken;
    return (await this.refresh()).accessToken;
  }

  refresh(): Promise<AccountsSession> {
    if (this.#refreshing) return this.#refreshing;
    const token = this.#refreshToken;
    const cookie = this.#cookie ? this.#web : undefined;
    const gone = () => new AccountsError("unauthorized", "Sign in first.", 401);
    if (!token && !cookie) return Promise.reject(gone());
    const epoch = this.#epoch;
    const spend = () => {
      const key = this.#uvKey ? { uv_key: this.#uvKey } : {};
      if (!cookie) return this.#post<SessionReply>("/v1/auth/refresh", { refresh_token: token, ...key });
      return cookie.exclusive(async () => {
        // Signed out while waiting for the lock: nothing is spent.
        if (epoch !== this.#epoch) throw gone();
        return this.#webPost<SessionReply>("refresh", key);
      });
    };
    this.#refreshing = spend()
      .then(async (reply) => {
        if (epoch !== this.#epoch) throw gone();
        // Another tab signed a different account into this browser.
        if (cookie && reply.account_id !== this.#session?.accountId) {
          this.#clear();
          this.#elsewhere("signed-out");
          this.#elsewhere("signed-in");
          throw gone();
        }
        const session = this.#start(reply);
        // The old token is spent, so the new one is stored before the session is used.
        if (this.#kept) await this.#keep(reply.refresh_token!);
        return session;
      })
      .catch(async (error) => {
        // A refusal ends the session, and a retry with the spent token would repeat it.
        // A rate limit spends nothing, so it keeps the token.
        if (epoch === this.#epoch && error instanceof AccountsError && error.status >= 400 && error.status < 500 && error.status !== 429) {
          const kept = this.#kept;
          this.#clear();
          if (kept) await this.#store?.clear();
        }
        throw error;
      })
      .finally(() => {
        if (epoch === this.#epoch) this.#refreshing = null;
      });
    return this.#refreshing;
  }

  /** Ends the session here and at accounts. Gone locally even if the request fails. */
  async signOut(): Promise<void> {
    const session = this.#cookie ? null : this.#session;
    this.#clear();
    await this.#store?.clear();
    await this.#dropCookie();
    if (!session) return;
    await this.#request("POST", "/v1/auth/logout", undefined, session.accessToken).catch(() => undefined);
  }

  /** Ends every session of the account. A failure throws and keeps this one signed in. */
  async signOutEverywhere(): Promise<void> {
    await this.#authed("POST", "/v1/auth/logout-all");
    this.#clear();
    await this.#store?.clear();
    await this.#dropCookie();
  }

  /** Unlocks one channel of one daemon with the session, which needs no new prompt. */
  async unlockBySession(daemonId: string, nonce: string): Promise<UnlockGrant> {
    try {
      return this.#grant(await this.#authed<{ token: string; expires_in: number }>("POST", "/v1/unlock/finish", { daemon_id: daemonId, nonce, method: "session" }));
    } catch (error) {
      // A key accounts refuses would ride every refresh, so drop it and sign in once.
      if (error instanceof AccountsError && error.code === "forbidden" && this.#restored && this.#uvKey !== null && this.#refreshToken) {
        this.#uvKey = null;
        await this.#keep(this.#refreshToken);
      }
      throw error;
    }
  }

  /** Unlocks one channel with a fresh passkey, for a session no longer user-verified. */
  async unlockByPasskey(daemonId: string, nonce: string): Promise<UnlockGrant> {
    const begin = await this.#authed<{ method: string; options: unknown }>("POST", "/v1/unlock/begin", { daemon_id: daemonId, nonce, method: "passkey" });
    const credential = await this.#ceremony(() => getCredential({ publicKey: begin.options }, this.#hostname));
    return this.#grant(await this.#authed<{ token: string; expires_in: number }>("POST", "/v1/unlock/finish", { daemon_id: daemonId, nonce, method: "passkey", credential }));
  }

  /** An enrollment code to type into `treectl` on the box. */
  async mintEnrollmentCode(): Promise<{ code: string; expiresIn: number }> {
    const reply = await this.#authed<{ code: string; expires_in: number }>("POST", "/v1/daemons/codes");
    return { code: reply.code, expiresIn: reply.expires_in };
  }

  /** A pages read token, reused while it has a minute left. `fresh` asks anew. */
  async pagesToken(fresh = false): Promise<string> {
    const held = this.#pages;
    if (!fresh && held && held.expiresAt - this.#now() > RENEW_BEFORE_MS) return held.token;
    const reply = await this.#authed<{ token: string; scope: string; expires_in: number }>("POST", "/v1/pages/token", {});
    this.#pages = { token: reply.token, expiresAt: this.#now() + reply.expires_in * 1000 };
    return reply.token;
  }

  /** A pages share token, which makes and ends public links. Only a session earns one. */
  async shareToken(fresh = false): Promise<string> {
    const held = this.#share;
    if (!fresh && held && held.expiresAt - this.#now() > RENEW_BEFORE_MS) return held.token;
    const reply = await this.#authed<{ token: string; expires_in: number }>("POST", "/v1/pages/token", { scope: "share" });
    this.#share = { token: reply.token, expiresAt: this.#now() + reply.expires_in * 1000 };
    return reply.token;
  }

  async daemons(): Promise<OwnedDaemon[]> {
    return (await this.#authed<{ daemons: OwnedDaemon[] }>("GET", "/v1/daemons")).daemons;
  }

  /** treehouse.daemon.rename.v1, answered 204. A 400 carries accounts' reason. */
  async renameDaemon(id: string, name: string): Promise<void> {
    await this.#authed("POST", `/v1/daemons/${encodeURIComponent(id)}/name`, { name });
  }

  async removeDaemon(id: string): Promise<void> {
    await this.#authed("DELETE", `/v1/daemons/${encodeURIComponent(id)}`);
  }

  #grant(reply: { token: string; expires_in: number }): UnlockGrant {
    return { token: reply.token, expiresIn: reply.expires_in };
  }

  /** Rests the refresh token in the store, with its key when there is one. */
  async #keep(refreshToken: string): Promise<void> {
    await this.#store?.write(packKept(refreshToken, this.#uvKey));
  }

  async #restoreCookie(web: WebSessionHost): Promise<AccountsSession | null> {
    if (this.#session) return null;
    if (web.signOutOwed()) {
      await this.#dropCookie();
      return null;
    }
    const epoch = this.#epoch;
    let reply: SessionReply;
    try {
      reply = await web.exclusive(() => this.#webPost<SessionReply>("refresh", {}));
    } catch (error) {
      // No cookie is the ordinary signed-out browser, so it is not a failure to report.
      if (noWebSession(error) || (error instanceof AccountsError && error.status === 401)) return null;
      throw error;
    }
    if (epoch !== this.#epoch) return null;
    const session = this.#begin(reply, true);
    this.#restored = true;
    return session;
  }

  /** Ends the browser's session for every tab. One accounts did not hear is retried. */
  async #dropCookie(): Promise<void> {
    const web = this.#web;
    if (!web) return;
    web.oweSignOut(true);
    web.tell({ type: "signed-out" });
    try {
      await web.exclusive(() => this.#webPost("logout", {}));
    } catch (error) {
      if (!noWebSession(error)) return;
    }
    web.oweSignOut(false);
  }

  #heard(news: SessionNews): void {
    if (news.type === "signed-in" && news.accountId === this.#session?.accountId) return;
    const held = this.#session !== null;
    // Also with no session, so a restore still in flight cannot sign this tab back in.
    this.#clear();
    if (held) this.#elsewhere("signed-out");
    if (news.type === "signed-in") this.#elsewhere("signed-in");
  }

  /** A new sign-in, which replaces whatever was held. */
  #begin(reply: SessionReply, cookie = false): AccountsSession {
    this.#epoch++;
    this.#cookie = cookie;
    this.#refreshing = null;
    this.#uvKey = reply.uv_key ?? null;
    this.#kept = this.#uvKey !== null;
    this.#restored = false;
    return this.#start(reply);
  }

  #start(reply: SessionReply): AccountsSession {
    this.#refreshToken = reply.refresh_token ?? null;
    if (reply.account_id !== this.#session?.accountId) this.#pages = this.#share = null;
    this.#session = {
      accountId: reply.account_id,
      name: reply.name,
      accessToken: reply.access_token,
      accessExpiresAt: this.#now() + reply.expires_in * 1000,
    };
    return this.#session;
  }

  #clear(): void {
    this.#epoch++;
    this.#refreshing = null;
    this.#session = null;
    this.#refreshToken = null;
    this.#uvKey = null;
    this.#kept = false;
    this.#cookie = false;
    this.#restored = false;
    this.#pages = this.#share = null;
  }

  async #ceremony<T>(run: () => Promise<T>): Promise<T> {
    try {
      return await run();
    } catch (error) {
      if (error instanceof PasskeyError) throw new AccountsError("passkey", error.message, 0);
      throw error;
    }
  }

  async #authed<T>(method: string, path: string, body?: unknown): Promise<T> {
    return this.#request<T>(method, path, body, await this.accessToken());
  }

  #post<T>(path: string, body: unknown): Promise<T> {
    return this.#request<T>("POST", path, body);
  }

  /** A cookie route. keepalive lets a closing tab still receive the reply's cookie. */
  #webPost<T>(route: "handoff" | "refresh" | "logout", body: unknown): Promise<T> {
    return this.#request<T>("POST", `/v1/auth/web/${route}`, body, undefined, {
      base: this.#web!.url,
      init: { credentials: "include", keepalive: true, signal: AbortSignal.timeout(WEB_TIMEOUT_MS) },
    });
  }

  async #request<T>(method: string, path: string, body?: unknown, token?: string, to?: { base: string; init: RequestInit }): Promise<T> {
    const headers: Record<string, string> = {};
    if (body !== undefined) headers["Content-Type"] = "application/json";
    if (token) headers.Authorization = `Bearer ${token}`;
    let response: Response;
    try {
      response = await this.#fetch((to?.base ?? this.#base) + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body), ...to?.init });
    } catch {
      throw new AccountsError("network", "Accounts could not be reached.", 0);
    }
    const text = await response.text();
    const json = text ? (JSON.parse(text) as Record<string, unknown>) : {};
    if (!response.ok) {
      const retry = typeof json.retry_after === "number" ? json.retry_after : undefined;
      throw new AccountsError(String(json.error ?? "bad_request"), String(json.message ?? "Accounts refused the request."), response.status, retry);
    }
    return json as T;
  }
}
