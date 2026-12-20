import { describe, expect, it } from "vitest";
import { AccountsClient } from "./accounts";
import type { SessionNews, WebSessionHost } from "./web-session";

const PAGE = "https://accounts.example";
const SITE = "https://accounts.site.example";
const UV_KEY = "k".repeat(43);

/** One browser against a strict accounts: a cookie spent twice ends it, with no grace. */
function browser(accountId = "acct_1") {
  const world = {
    accountId,
    cookie: 0, // what the cookie jar holds, 0 for none
    current: 0, // what accounts will accept next
    offline: false,
    webStatus: 0, // refuses every cookie route with this
    calls: [] as { url: string; body: Record<string, unknown>; init: RequestInit }[],
    owed: false,
    tabs: [] as ((news: SessionNews) => void)[],
    queue: Promise.resolve() as Promise<unknown>,
    fetch: (async (url: string | URL | Request, init: RequestInit = {}) => {
      const sentWith = world.cookie;
      world.calls.push({ url: String(url), body: init.body ? JSON.parse(String(init.body)) : {}, init });
      // Latency, so calls not held apart would overlap.
      await new Promise((done) => setTimeout(done, 2));
      if (world.offline) throw new TypeError("offline");
      const path = new URL(String(url)).pathname;
      const json = (status: number, body?: object) => new Response(body ? JSON.stringify(body) : null, { status });
      const session = (extra: object = {}) => ({ access_token: `a${world.current}`, expires_in: 600, account_id: world.accountId, name: "kai", ...extra });
      if (path.startsWith("/v1/auth/web/") && world.webStatus) return json(world.webStatus, { error: "forbidden" });
      if (path === "/v1/auth/web/handoff") {
        world.cookie = ++world.current;
        return json(200, session({ uv_key: UV_KEY }));
      }
      if (path === "/v1/auth/web/refresh") {
        if (sentWith === 0 || sentWith !== world.current) {
          world.current = 0;
          return json(401, { error: "unauthorized" });
        }
        world.cookie = ++world.current;
        return json(200, session());
      }
      if (path === "/v1/auth/web/logout") {
        world.cookie = world.current = 0;
        return json(204);
      }
      if (path === "/v1/auth/handoff") return json(200, { ...session(), refresh_token: "r1" });
      return json(204);
    }) as typeof fetch,
    paths: () => world.calls.map((call) => new URL(call.url).pathname),
  };
  return world;
}

/** A tab of that browser: lock and jar are shared, and news reaches the others. */
function tab(world: ReturnType<typeof browser>, locked = true) {
  let hear: (news: SessionNews) => void = () => {};
  const web: WebSessionHost = {
    url: SITE,
    exclusive: <T>(run: () => Promise<T>) => {
      if (!locked) return run();
      const next = world.queue.then(run, run);
      world.queue = next.catch(() => {});
      return next;
    },
    tell: (news) => world.tabs.filter((other) => other !== hear).forEach((other) => other(news)),
    hear: (listener) => {
      hear = listener;
      world.tabs.push(listener);
    },
    signOutOwed: () => world.owed,
    oweSignOut: (owed) => void (world.owed = owed),
  };
  const client = new AccountsClient({ baseUrl: PAGE, fetch: world.fetch, web });
  const news: string[] = [];
  client.onElsewhere((kind) => news.push(kind));
  return { client, news };
}

async function signedIn() {
  const world = browser();
  const first = tab(world);
  await first.client.handoff("code", "verifier");
  return { world, first };
}

describe("a page's kept sign-in", () => {
  it("asks the page's own site for the cookie, and holds no refresh token", async () => {
    const { world, first } = await signedIn();
    expect(world.calls[0]!.url).toBe(`${SITE}/v1/auth/web/handoff`);
    expect(world.calls[0]!.init).toMatchObject({ credentials: "include", keepalive: true });
    await first.client.refresh();
    expect(world.calls[1]!.body, "the tab that signed in keeps its key").toEqual({ uv_key: UV_KEY });
    expect(first.client.restored).toBe(false);
  });

  it("signs a new tab in with nothing asked, to read", async () => {
    const { world } = await signedIn();
    const second = tab(world);
    expect((await second.client.restore())?.name).toBe("kai");
    expect(second.client.readOnly).toBe(true);
    expect(world.calls.at(-1)!.body).toEqual({});
  });

  it("is quietly signed out in a browser with no cookie", async () => {
    await expect(tab(browser()).client.restore()).resolves.toBeNull();
  });

  it("reports a session host it cannot reach", async () => {
    const world = browser();
    world.offline = true;
    await expect(tab(world).client.restore()).rejects.toMatchObject({ code: "network" });
  });

  it("spends the cookie one tab at a time, so tabs that race keep the session", async () => {
    const { world, first } = await signedIn();
    const others = [tab(world), tab(world), tab(world)];
    await Promise.all(others.map((each) => each.client.restore()));
    await Promise.all([first, ...others].map((each) => each.client.refresh()));
    expect(world.current).toBeGreaterThan(0);
  });

  it("would lose the session to the same race with no lock, which is what the lock is for", async () => {
    const { world } = await signedIn();
    const results = await Promise.all([tab(world, false), tab(world, false)].map((each) => each.client.restore()));
    expect(results).toContain(null);
    expect(world.current).toBe(0);
  });

  it("ends every tab on a sign-out in one", async () => {
    const { world, first } = await signedIn();
    const second = tab(world);
    await second.client.restore();
    await second.client.signOut();
    expect(first.client.session).toBeNull();
    expect(first.news).toEqual(["signed-out"]);
    expect(world.paths().at(-1)).toBe("/v1/auth/web/logout");
    expect(world.owed).toBe(false);
    await expect(tab(world).client.restore()).resolves.toBeNull();
  });

  it("does not sign back in after a sign-out accounts never heard, and sends it again", async () => {
    const { world, first } = await signedIn();
    world.offline = true;
    await first.client.signOut();
    expect(world.owed).toBe(true);
    world.offline = false;
    await expect(tab(world).client.restore()).resolves.toBeNull();
    expect(world.paths().at(-1)).toBe("/v1/auth/web/logout");
    expect(world.owed).toBe(false);
  });

  it("drops a restore that a sign-out overtakes", async () => {
    const { world, first } = await signedIn();
    const second = tab(world);
    const restoring = second.client.restore();
    await first.client.signOut();
    await expect(restoring).resolves.toBeNull();
    expect(second.client.session).toBeNull();
  });

  it("tells a signed-out tab that another signed in", async () => {
    const world = browser();
    const waiting = tab(world);
    await tab(world).client.handoff("code", "verifier");
    expect(waiting.news).toEqual(["signed-in"]);
    expect((await waiting.client.restore())?.accountId).toBe("acct_1");
  });

  it("moves an open tab to the account that signed in over it", async () => {
    const { world, first } = await signedIn();
    world.accountId = "acct_2";
    await tab(world).client.handoff("code", "verifier");
    expect(first.news).toEqual(["signed-out", "signed-in"]);
    expect(first.client.session).toBeNull();
  });

  it("leaves a tab on the same account alone when it verifies again elsewhere", async () => {
    const { world, first } = await signedIn();
    await tab(world).client.handoff("code", "verifier");
    expect(first.news).toEqual([]);
    expect(first.client.session).not.toBeNull();
    // The one cookie session is kept, so the tab that replaced nothing logs nothing out.
    expect(world.paths()).not.toContain("/v1/auth/logout");
  });

  it.each([403, 404])("keeps a sign-in in the window when the session host answers %i", async (status) => {
    const world = browser();
    world.webStatus = status;
    const only = tab(world);
    await only.client.handoff("code", "verifier");
    expect(world.paths()).toEqual(["/v1/auth/web/handoff", "/v1/auth/handoff"]);
    await only.client.refresh();
    expect(world.calls.at(-1)!.url).toBe(`${PAGE}/v1/auth/refresh`);
    expect(world.calls.at(-1)!.body).toEqual({ refresh_token: "r1" });
  });
});
