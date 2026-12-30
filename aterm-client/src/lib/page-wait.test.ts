import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// A page link from the address to the reader, with the app layer scripted.
const PAGE = `pg_${"a".repeat(20)}`;
const DAEMON = "dmn_01HZX3KA4B8N";
type Row = { id: string; status: { kind: string } };
const script = vi.hoisted(() => ({
  app: null as unknown as {
    accounts: { status: string; hop: boolean; listed: boolean };
    hostedPages: { configured: boolean; open: { page: string } | null; list: { page: string }[] };
    hosts: Row[];
    artifacts: Record<string, unknown>;
    attachedHostId: string | null;
  },
  calls: [] as string[],
  // What the machines answer, and what the pages host holds (COI-5509).
  found: { found: null as string | null, silent: [] as string[], locked: [] as string[], answered: 0, removed: false },
  published: true,
}));

vi.mock("./app.svelte", () => ({
  get app() {
    return script.app;
  },
  brokeredHostOf: (id: string) => script.app.hosts.find((host) => host.id === `broker:${id}`),
  selectHost: (host: Row) => void script.calls.push(`select ${host.id}`),
  openPage: (id: string) => void script.calls.push(`kept ${id}`),
  openHostedPage: async (id: string) => {
    script.calls.push(`published ${id}`);
    if (script.published) script.app.hostedPages.open = { page: id };
  },
  findPageHost: async (id: string, byPerson = false) => {
    script.calls.push(`asked ${id}${byPerson ? " by person" : ""}`);
    return script.found;
  },
  refreshHostedPages: async () => {},
  signInThroughBrowser: async () => void script.calls.push("redirect"),
  signIn: async () => void script.calls.push("passkey"),
  appRegistrar: null,
  beforeSignOut: () => {},
  openByPerson: () => {},
  openSeat: () => null,
  placeNow: () => "",
}));

const store = new Map<string, string>();
const made = (): string[] => script.calls.filter((call) => !call.startsWith("address "));
const settled = () => new Promise((resolve) => setTimeout(resolve, 0));

async function launch(search: string) {
  const [path, query] = search.startsWith("/") ? [search, ""] : ["/", search];
  vi.stubGlobal("location", { search: query, pathname: path, hash: "" });
  vi.stubGlobal("history", { replaceState: (_state: unknown, _title: string, url: string) => void script.calls.push(`address ${url}`) });
  const push = await import("./push.svelte");
  push.takeLaunchSeat();
  return push;
}

beforeEach(() => {
  vi.resetModules();
  store.clear();
  script.calls = [];
  script.app = { accounts: { status: "signed-out", hop: true, listed: true }, hostedPages: { configured: true, open: null, list: [{ page: PAGE }] }, hosts: [], artifacts: {}, attachedHostId: null };
  script.found = { found: null, silent: [], locked: [], answered: 0, removed: false };
  script.published = true;
  vi.stubGlobal("sessionStorage", { getItem: (key: string) => store.get(key) ?? null, setItem: (key: string, value: string) => void store.set(key, value), removeItem: (key: string) => void store.delete(key) });
});

afterEach(() => vi.unstubAllGlobals());

describe("a page link in a signed-out browser", () => {
  it("goes straight to accounts, and opens the page once signed in", async () => {
    const push = await launch(`?page=${PAGE}`);
    expect(made()).toEqual(["redirect"]);
    expect(push.pageWait.page, "something on screen says why there is no page yet").toBe(PAGE);
    script.app.accounts.status = "signed-in";
    push.settlePage();
    await settled();
    expect(script.calls.at(-1)).toBe(`published ${PAGE}`);
    expect(push.pageWait.page).toBeNull();
  });

  it("goes to the machine that keeps the page, then opens it when it is listed", async () => {
    const push = await launch(`?page=${PAGE}&host=${DAEMON}`);
    script.app.accounts.status = "signed-in";
    script.app.hosts = [{ id: `broker:${DAEMON}`, status: { kind: "online" } }];
    push.settlePage();
    push.settlePage();
    expect(script.calls.filter((call) => call.startsWith("select")), "picked once, so a person can still leave").toEqual([`select broker:${DAEMON}`]);
    expect(script.calls.join(), "the pages host never had it").not.toContain("published");
    script.app.artifacts[PAGE] = {};
    push.settlePage();
    expect(script.calls.at(-1)).toBe(`kept ${PAGE}`);
    expect(push.pageWait.page).toBeNull();
  });

  it("waits on a machine that is offline, and Not now ends the wait", async () => {
    const push = await launch(`?page=${PAGE}&host=${DAEMON}`);
    script.app.accounts.status = "signed-in";
    script.app.hosts = [{ id: `broker:${DAEMON}`, status: { kind: "unreachable" } }];
    push.settlePage();
    expect(made()).toEqual(["redirect"]);
    push.stopPageWait();
    push.settlePage();
    expect(push.pageWait.page).toBeNull();
  });
});

describe("a page tap in a window already open, on the hop path (COI-5136)", () => {
  it("goes to accounts, as the address does", async () => {
    const push = await launch("");
    push.openPageFromNotification(PAGE);
    expect(made()).toEqual(["redirect"]);
  });
});

describe("a page link where sign-in is a passkey on this page (COI-5136)", () => {
  beforeEach(() => void (script.app.accounts.hop = false));

  it("asks for the passkey by itself, once", async () => {
    const push = await launch(`?page=${PAGE}`);
    expect(made()).toEqual(["passkey"]);
    expect(push.pageWait.page, "the card stays up to say why there is no page yet").toBe(PAGE);
  });

  it("does not ask again after a cancel, however often the app re-reads its state", async () => {
    const push = await launch(`?page=${PAGE}`);
    Object.assign(script.app.accounts, { status: "signing-in" });
    Object.assign(script.app.accounts, { status: "signed-out" });
    push.settlePage();
    push.settlePage();
    expect(made(), "one prompt, then the button is the person's").toEqual(["passkey"]);
    expect(push.pageWait.page, "the page is still waiting behind the button").toBe(PAGE);
  });

  it("asks once for a page a tap names in a window already open", async () => {
    script.app.hostedPages.configured = true;
    const push = await launch("");
    push.openPageFromNotification(PAGE);
    expect(made()).toEqual(["passkey"]);
  });

  it("asks for nothing when the address names no page", async () => {
    await launch("");
    expect(made()).toEqual([]);
  });

  it("asks for nothing when this build keeps no hosted pages", async () => {
    script.app.hostedPages.configured = false;
    await launch(`?page=${PAGE}`);
    expect(made()).toEqual([]);
  });

  it("asks for nothing when the person is already signed in", async () => {
    script.app.accounts.status = "signed-in";
    await launch(`?page=${PAGE}`);
    await settled();
    expect(made()).toEqual([`published ${PAGE}`]);
  });
});

describe("a page link on a client a daemon serves", () => {
  it("opens that daemon's machine with no sign-in at all", async () => {
    script.app.hostedPages.configured = false;
    script.app.accounts.hop = false;
    script.app.hosts = [{ id: "local", status: { kind: "checking" } }];
    await launch(`?page=${PAGE}`);
    expect(made()).toEqual(["select local"]);
  });
});

describe("a page's own path (COI-5509)", () => {
  beforeEach(() => void (script.app.accounts.status = "signed-in"));

  it("moves the older query form to the path", async () => {
    await launch(`?page=${PAGE}`);
    expect(script.calls).toContain(`address /p/${PAGE}`);
  });

  it("opens a published page without asking any machine", async () => {
    await launch(`/p/${PAGE}`);
    await settled();
    expect(made()).toEqual([`published ${PAGE}`]);
  });

  it("finds the machine that keeps a page the account never published, then opens it", async () => {
    script.app.hostedPages.list = [];
    script.app.hosts = [{ id: `broker:${DAEMON}`, status: { kind: "online" } }];
    script.found = { found: `broker:${DAEMON}`, silent: [], locked: [], answered: 0, removed: false };
    const push = await launch(`/p/${PAGE}`);
    await settled();
    push.settlePage();
    await settled();
    expect(made()).toEqual([`asked ${PAGE}`, `select broker:${DAEMON}`]);
    expect(push.pageWait.found).toBe(`broker:${DAEMON}`);
    script.app.artifacts[PAGE] = {};
    push.settlePage();
    expect(script.calls.at(-1)).toBe(`kept ${PAGE}`);
    expect(push.pageWait.page).toBeNull();
  });

  it("says nothing opened, naming who could not answer, and asks again when a machine arrives", async () => {
    script.app.hostedPages.list = [];
    script.published = false;
    script.found = { found: null, silent: ["workstation"], locked: [], answered: 0, removed: false };
    const push = await launch(`/p/${PAGE}`);
    await settled();
    expect(push.pageWait.page).toBe(PAGE);
    expect(push.pageWait.missing).toEqual(["workstation"]);
    push.settlePage();
    await settled();
    expect(made().filter((call) => call.startsWith("asked")), "one search for one roster").toHaveLength(1);
    script.app.hosts = [{ id: `broker:${DAEMON}`, status: { kind: "online" } }];
    push.settlePage();
    await settled();
    expect(made().filter((call) => call.startsWith("asked"))).toHaveLength(2);
  });

  it("says removed once a machine saw it go, whoever else is silent (COI-5636)", async () => {
    script.app.hostedPages.list = [];
    script.published = false;
    script.found = { found: null, silent: ["workstation"], locked: [], answered: 0, removed: true };
    const push = await launch(`/p/${PAGE}`);
    await settled();
    expect(push.pageWait.removed).toBe(true);
  });

  it("waits for the machines to be listed before ruling one out", async () => {
    script.app.accounts.listed = false;
    const push = await launch(`/p/${PAGE}`);
    await settled();
    expect(made()).toEqual([]);
    script.app.accounts.listed = true;
    push.settlePage();
    await settled();
    expect(made()).toEqual([`published ${PAGE}`]);
  });

  it("names a machine that refused for want of a passkey apart from a silent one, and asks again once a person unlocks (COI-6420)", async () => {
    script.app.hostedPages.list = [];
    script.published = false;
    script.app.hosts = [{ id: `broker:${DAEMON}`, status: { kind: "online" } }];
    script.found = { found: null, silent: ["steamdeck"], locked: ["ser8"], answered: 0, removed: false };
    const push = await launch(`/p/${PAGE}`);
    await settled();
    expect(push.pageWait.locked, "ser8 would answer with a passkey").toEqual(["ser8"]);
    expect(push.pageWait.missing, "only the truly silent are listed as silent").toEqual(["steamdeck"]);
    expect(made().filter((call) => call.startsWith("asked")), "the clock asks without a passkey").toEqual([`asked ${PAGE}`]);

    script.found = { found: `broker:${DAEMON}`, silent: [], locked: [], answered: 0, removed: false };
    push.unlockPageSearch();
    await settled();
    expect(made()).toContain(`asked ${PAGE} by person`);
    expect(made().at(-1), "the machine that answers after the unlock is the one opened").toBe(`select broker:${DAEMON}`);
  });

  it("counts a machine that said it does not keep the page, and lists no one as locked (COI-6420)", async () => {
    script.app.hostedPages.list = [];
    script.published = false;
    script.found = { found: null, silent: [], locked: [], answered: 1, removed: false };
    const push = await launch(`/p/${PAGE}`);
    await settled();
    expect(push.pageWait.answered).toBe(1);
    expect(push.pageWait.locked).toEqual([]);
    expect(push.pageWait.missing).toEqual([]);
  });
});
