import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// A page link from the address to the reader (COI-4965), with the app layer scripted.
const PAGE = `pg_${"a".repeat(20)}`;
const DAEMON = "dmn_01HZX3KA4B8N";
type Row = { id: string; status: { kind: string } };
const script = vi.hoisted(() => ({
  app: null as unknown as {
    accounts: { status: string; hop: boolean };
    hostedPages: { configured: boolean; open: null };
    hosts: Row[];
    artifacts: Record<string, unknown>;
    attachedHostId: string | null;
  },
  calls: [] as string[],
}));

vi.mock("./app.svelte", () => ({
  get app() {
    return script.app;
  },
  brokeredHostOf: (id: string) => script.app.hosts.find((host) => host.id === `broker:${id}`),
  selectHost: (host: Row) => void script.calls.push(`select ${host.id}`),
  openPage: (id: string) => void script.calls.push(`kept ${id}`),
  openHostedPage: async (id: string) => void script.calls.push(`published ${id}`),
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

async function launch(search: string) {
  vi.stubGlobal("location", { search, pathname: "/", hash: "" });
  vi.stubGlobal("history", { replaceState: () => {} });
  const push = await import("./push.svelte");
  push.takeLaunchSeat();
  return push;
}

beforeEach(() => {
  vi.resetModules();
  store.clear();
  script.calls = [];
  script.app = { accounts: { status: "signed-out", hop: true }, hostedPages: { configured: true, open: null }, hosts: [], artifacts: {}, attachedHostId: null };
  vi.stubGlobal("sessionStorage", { getItem: (key: string) => store.get(key) ?? null, setItem: (key: string, value: string) => void store.set(key, value), removeItem: (key: string) => void store.delete(key) });
});

afterEach(() => vi.unstubAllGlobals());

describe("a page link in a signed-out browser", () => {
  it("goes straight to accounts, and opens the page once signed in", async () => {
    const push = await launch(`?page=${PAGE}`);
    expect(script.calls).toEqual(["redirect"]);
    expect(push.pageWait.page, "something on screen says why there is no page yet").toBe(PAGE);
    script.app.accounts.status = "signed-in";
    push.settlePage();
    await Promise.resolve();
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
    expect(script.calls).toEqual(["redirect"]);
    push.stopPageWait();
    push.settlePage();
    expect(push.pageWait.page).toBeNull();
  });
});

describe("a page tap in a window already open, on the hop path (COI-5136)", () => {
  it("goes to accounts, as the address does", async () => {
    const push = await launch("");
    push.openPageFromNotification(PAGE);
    expect(script.calls).toEqual(["redirect"]);
  });
});

describe("a page link where sign-in is a passkey on this page (COI-5136)", () => {
  beforeEach(() => void (script.app.accounts.hop = false));

  it("asks for the passkey by itself, once", async () => {
    const push = await launch(`?page=${PAGE}`);
    expect(script.calls).toEqual(["passkey"]);
    expect(push.pageWait.page, "the card stays up to say why there is no page yet").toBe(PAGE);
  });

  it("does not ask again after a cancel, however often the app re-reads its state", async () => {
    const push = await launch(`?page=${PAGE}`);
    Object.assign(script.app.accounts, { status: "signing-in" });
    Object.assign(script.app.accounts, { status: "signed-out" });
    push.settlePage();
    push.settlePage();
    expect(script.calls, "one prompt, then the button is the person's").toEqual(["passkey"]);
    expect(push.pageWait.page, "the page is still waiting behind the button").toBe(PAGE);
  });

  it("asks once for a page a tap names in a window already open", async () => {
    script.app.hostedPages.configured = true;
    const push = await launch("");
    push.openPageFromNotification(PAGE);
    expect(script.calls).toEqual(["passkey"]);
  });

  it("asks for nothing when the address names no page", async () => {
    await launch("");
    expect(script.calls).toEqual([]);
  });

  it("asks for nothing when this build keeps no hosted pages", async () => {
    script.app.hostedPages.configured = false;
    await launch(`?page=${PAGE}`);
    expect(script.calls).toEqual([]);
  });

  it("asks for nothing when the person is already signed in", async () => {
    script.app.accounts.status = "signed-in";
    await launch(`?page=${PAGE}`);
    expect(script.calls).toEqual([`published ${PAGE}`]);
  });
});

describe("a page link on a client a daemon serves", () => {
  it("opens that daemon's machine with no sign-in at all", async () => {
    script.app.hostedPages.configured = false;
    script.app.accounts.hop = false;
    script.app.hosts = [{ id: "local", status: { kind: "checking" } }];
    await launch(`?page=${PAGE}`);
    expect(script.calls).toEqual(["select local"]);
  });
});
