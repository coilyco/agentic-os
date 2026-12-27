import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// A page in a new tab, through the app layer and the real accounts client. Accounts, the
// broker and the channel between tabs are scripted.
const PAGE = `pg_${"a".repeat(20)}`;
const script = vi.hoisted(() => ({ cookie: true, calls: [] as string[], answer: Promise.resolve() as Promise<void>, removed: false, dropped: [] as string[] }));

vi.mock("./treehouse", () => ({
  treehouseConfig: () => ({ accountsUrl: "https://accounts.example.tech", brokerUrl: "https://broker.example.tech", pagesUrl: "https://pages.example.tech", hop: true, sessionUrl: "https://accounts.example.site" }),
}));
vi.mock("./broker", async (original) => {
  const real = await original<typeof import("./broker")>();
  class FakeBroker {
    async daemons() {
      return [];
    }
  }
  return { ...real, BrokerClient: FakeBroker };
});
vi.mock("./treehouse-pages", async (original) => {
  const real = await original<typeof import("./treehouse-pages")>();
  class FakePages {
    forget() {}
    drop(page: string) {
      script.dropped.push(page);
    }
    async list() {
      return script.removed ? [] : [{ page: PAGE, title: "Balance calls", updated: 1 }];
    }
    async view() {
      return { url: "https://pages.example.tech/view", expires: 9 };
    }
  }
  return { ...real, PagesClient: FakePages };
});
vi.mock("./daemon-host", async (original) => ({ ...(await original<typeof import("./daemon-host")>()), probe: vi.fn(async () => 0) }));
vi.mock("./reach", () => ({ diagnose: vi.fn(async () => ({ layer: "network", message: "Nothing answered." })) }));
vi.mock("./discovery", async (original) => ({ ...(await original<typeof import("./discovery")>()), discover: vi.fn(async () => []) }));

const assign = vi.fn();
const stored = new Map<string, string>();
const session = new Map<string, string>();
const storage = (map: Map<string, string>) => ({ getItem: (key: string) => map.get(key) ?? null, setItem: (key: string, value: string) => void map.set(key, value), removeItem: (key: string) => void map.delete(key) });
let otherTab: (news: unknown) => void = () => {};

async function openTab(search = "", pathname = "/") {
  vi.stubGlobal("location", { search, hostname: "app.example.site", protocol: "https:", host: "app.example.site", origin: "https://app.example.site", pathname, hash: "", href: `https://app.example.site/${search}`, assign });
  const app = await import("./app.svelte");
  const push = await import("./push.svelte");
  push.takeLaunchSeat();
  return { ...app, push };
}

/** Holds the cookie's answer back until the returned call. */
function holdAnswer(): () => void {
  let release = () => {};
  script.answer = new Promise((done) => (release = done));
  return release;
}

const settled = () => vi.waitFor(() => expect(script.calls).toContain("/v1/auth/web/refresh")).then(() => new Promise((done) => setTimeout(done, 20)));

beforeEach(() => {
  vi.resetModules();
  stored.clear();
  session.clear();
  assign.mockClear();
  Object.assign(script, { cookie: true, calls: [], answer: Promise.resolve(), removed: false, dropped: [] });
  vi.stubGlobal("history", { replaceState: () => {} });
  vi.stubGlobal("document", { visibilityState: "visible", title: "", addEventListener() {}, removeEventListener() {} });
  vi.stubGlobal("localStorage", storage(stored));
  vi.stubGlobal("sessionStorage", storage(session));
  vi.stubGlobal("WebSocket", class { addEventListener() {} send() {} close() {} });
  vi.stubGlobal("BroadcastChannel", class {
    postMessage() {}
    addEventListener(_: string, listener: (event: { data: unknown }) => void) {
      otherTab = (data) => listener({ data });
    }
  });
  vi.stubGlobal("fetch", async (url: string) => {
    const path = new URL(url).pathname;
    script.calls.push(path);
    const reply = (status: number, body: object) => new Response(JSON.stringify(body), { status });
    if (path === "/v1/auth/web/refresh") await script.answer;
    if (path === "/v1/auth/web/refresh" && !script.cookie) return reply(401, { error: "unauthorized" });
    if (path === "/v1/auth/web/refresh") return reply(200, { access_token: "a1", expires_in: 600, account_id: "acct_1", name: "kai" });
    return reply(200, { daemons: [], dismissals: [], pages: [] });
  });
});
afterEach(() => vi.unstubAllGlobals());

describe("a new tab of a signed-in browser", () => {
  it("comes up signed in, on a page link too, with no trip to accounts", async () => {
    const release = holdAnswer();
    const tab = await openTab(`?page=${PAGE}`);
    expect(tab.app.accounts.checking, "no sign-in is offered while the cookie is asked").toBe(true);
    release();
    await settled();
    expect(tab.app.accounts).toMatchObject({ status: "signed-in", name: "kai", checking: false, restored: true });
    expect(assign).not.toHaveBeenCalled();
  });

  it("opens the page a fresh tab's /p/ path names, once restored (COI-5509)", async () => {
    const release = holdAnswer();
    const tab = await openTab("", `/p/${PAGE}`);
    expect(tab.app.hostedPages.open).toBeNull();
    release();
    await settled();
    await vi.waitFor(() => expect(tab.app.accounts.listed).toBe(true));
    tab.push.settlePage();
    await vi.waitFor(() => expect(tab.app.hostedPages.open).toMatchObject({ page: PAGE, title: "Balance calls" }));
    expect(assign).not.toHaveBeenCalled();
  });

  it("drops a removed page's row and held URL, and marks the open one removed (COI-5636)", async () => {
    const tab = await openTab("", `/p/${PAGE}`);
    await settled();
    await vi.waitFor(() => expect(tab.app.accounts.listed).toBe(true));
    tab.push.settlePage();
    await vi.waitFor(() => expect(tab.app.hostedPages.open).toMatchObject({ page: PAGE }));
    script.removed = true;
    await tab.refreshHostedPages();
    expect(tab.app.hostedPages.list).toEqual([]);
    expect(tab.app.hostedPages.open).toMatchObject({ page: PAGE, removed: true });
    expect(script.dropped).toEqual([PAGE]);
  });

  it("leaves for accounts from a page link only once the browser is known to hold nothing", async () => {
    script.cookie = false;
    const release = holdAnswer();
    const tab = await openTab(`?page=${PAGE}`);
    expect(assign).not.toHaveBeenCalled();
    release();
    await settled();
    await vi.waitFor(() => expect(assign).toHaveBeenCalledOnce());
    expect(tab.app.accounts.error).toBe("");
  });

  it("signs out when another tab does", async () => {
    const tab = await openTab();
    await settled();
    otherTab({ type: "signed-out" });
    expect(tab.app.accounts).toMatchObject({ status: "signed-out", error: "" });
    expect(assign).not.toHaveBeenCalled();
  });

  it("signs in when another tab does", async () => {
    script.cookie = false;
    const tab = await openTab();
    await settled();
    expect(tab.app.accounts.status).toBe("signed-out");
    script.cookie = true;
    otherTab({ type: "signed-in", accountId: "acct_1" });
    await vi.waitFor(() => expect(tab.app.accounts.status).toBe("signed-in"));
  });
});
