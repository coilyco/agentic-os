// A page's own path, `/p/<id>`, opens that page in a fresh tab, names it in the tab, and
// finds the machine that keeps it with no `host=` in the address (COI-5509).
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

declare const jsdom: { reconfigure(options: { url: string }): void };

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.restoreAllMocks();
});

const PAGE = `pg_${"a".repeat(20)}`;
const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const PAGES = "https://pages.testbed.invalid";
const kept = { id: PAGE, origin: "treehouse", title: "Balance calls", url: "", html: "<p>four calls</p>", standing: true, waiting: false };
const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
const ogTitle = () => document.querySelector('meta[property="og:title"]')?.getAttribute("content");

/** The served index.html carries the meta, which the bed's blank document does not. */
function served(): void {
  document.head.insertAdjacentHTML("beforeend", '<meta property="og:title" content="Treehouse">');
}

const reader = () => until(() => screen.queryByRole("dialog", { name: "Balance calls" }), "the reader to open by itself");

it("opens the page in a fresh tab on the client a daemon serves, and names it", async () => {
  bed = await startBed({ artifacts: true, pageStore: true });
  served();
  bed.mock.addArtifact(SEATS.imp.id, kept);
  jsdom.reconfigure({ url: `${location.origin}/p/${PAGE}` });
  await bed.load();
  const dialog = await reader();
  await until(() => document.title === "Balance calls", "the tab title");
  expect(ogTitle()).toBe("Balance calls");
  expect(window.location.pathname).toBe(`/p/${PAGE}`);

  fireEvent.click(within(dialog).getByRole("button", { name: "Back" }));
  await until(() => window.location.pathname === "/", "the address to leave the page");
  await until(() => document.title === "Treehouse", "the title to leave it");
});

/** Accounts signs the hop in, and the broker's one machine is the mock daemon. */
function services(daemonUrl: string, published: unknown[]): { asked: () => number } {
  let tickets = 0;
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    if (url.origin === ACCOUNTS) {
      if (url.pathname === "/v1/auth/handoff") return json(200, { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" });
      if (url.pathname === "/v1/pages/token") return json(200, { token: "read-1", expires_in: 900, scope: "read" });
      return json(404, { error: "not_found", message: "not here" });
    }
    if (url.origin === PAGES) return url.pathname === "/v1/pages" ? json(200, { pages: published }) : json(404, { error: "not_found", message: "no such page" });
    if (url.origin === BROKER) {
      if (url.pathname === "/v1/daemons") return json(200, { daemons: [{ daemon_id: "dmn_01HZX3KA4B8N", name: "workstation", substrate: "mac", state: "online", channels: 0 }] });
      tickets++;
      return json(200, { url: daemonUrl, expires_in: 30 });
    }
    return shut(input, init);
  });
  return { asked: () => tickets };
}

it("finds the machine that keeps the page after sign-in, with no host in the address", async () => {
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_PAGES_URL", PAGES);
  vi.stubEnv("VITE_TREEHOUSE_SIGNIN", "hop");
  bed = await startBed({ device: "phone", artifacts: true, pageStore: true });
  bed.mock.addArtifact(SEATS.imp.id, kept);
  const broker = services(bed.mock.url.replace(/^http/, "ws"), []);
  served();
  const origin = location.origin;
  jsdom.reconfigure({ url: `${origin}/p/${PAGE}` });
  await bed.reload();
  // Signed out, the load goes to accounts, which sends the browser back to the root.
  const hop = await until(() => Object.values(sessionStorage).flatMap((value) => (value.startsWith("{") ? [JSON.parse(value) as { state?: string }] : [])).find((each) => each.state), "the hop to keep its state");
  jsdom.reconfigure({ url: `${origin}/?code=code-1&state=${hop.state}` });
  await bed.reload();

  await reader();
  expect(bed.mock.pageFinds, "a machine was asked whether it keeps the page").toContain(PAGE);
  expect(broker.asked()).toBeGreaterThan(0);
  await until(() => document.title === "Balance calls", "the tab title");
  expect(window.location.pathname).toBe(`/p/${PAGE}`);
  expect(window.location.search).toBe("");
});
