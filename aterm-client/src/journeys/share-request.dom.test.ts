// a seat asked for a public link, and the owner answers on a card in the pages list. The
// pages server is played here, so what each answer carried is read back: the share token,
// the request id, and that no digest or expiry rides the approval (COI-5733).
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

declare const jsdom: { reconfigure(options: { url: string }): void };

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.restoreAllMocks();
});

const PAGE = `pg_${"a".repeat(20)}`;
const REQUEST = `rq_${"a".repeat(20)}`;
const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const PAGES = "https://pages.testbed.invalid";
const TOKEN = "t".repeat(32);
const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
const entry = { page: PAGE, title: "Launch checklist", files: 2, bytes: 9, created: "2026-12-21T00:00:00Z", updated: "2026-12-21T00:00:00Z" };
const link = { token: TOKEN, page: PAGE, url: `https://share.testbed.invalid/p/${TOKEN}/`, created: 1793827200, expires: 1794432000, files: 2, bytes: 9, digest: "0".repeat(64) };
const request = (findings: unknown[]) => ({ id: REQUEST, page: PAGE, title: "Launch checklist", digest: "0".repeat(64), expires: "30d", paths: ["index.html", "logo.png"], files: 2, bytes: 9, state: "pending", created: 1793827200, decided: null, findings });

/** What the pages server holds, and what each answer to a request carried. */
function services(pending: unknown[], approve: { status: number; body: unknown } = { status: 201, body: link }) {
  const calls: string[] = [];
  const bodies: unknown[] = [];
  let queue = pending;
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const asked = new Request(input, init);
    const url = new URL(asked.url);
    const auth = asked.headers.get("Authorization") ?? "";
    if (url.origin === ACCOUNTS) {
      if (url.pathname === "/v1/auth/handoff") return json(200, { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" });
      if (url.pathname === "/v1/pages/token") {
        const scope = ((await asked.json()) as { scope?: string }).scope ?? "read";
        return json(200, { token: `${scope}-1`, expires_in: 600, scope });
      }
      return json(404, { error: "not_found", message: "not here" });
    }
    if (url.origin === BROKER) return json(200, { daemons: [] });
    if (url.origin === PAGES) {
      if (url.pathname === "/v1/pages") return json(200, { pages: [entry] });
      if (url.pathname === "/v1/share-requests") return json(200, { requests: queue });
      if (url.pathname === `/v1/pages/${PAGE}/public` && asked.method === "POST") {
        calls.push(`approve ${auth}`);
        bodies.push(await asked.json());
        if (approve.status === 201) queue = [];
        return json(approve.status, approve.body);
      }
      if (url.pathname === `/v1/share-requests/${REQUEST}/deny`) {
        calls.push(`deny ${auth}`);
        queue = [];
        return json(200, { ...request([]), state: "denied" });
      }
    }
    return shut(input, init);
  });
  return { calls, bodies };
}

/** Signs in through the accounts hop, which lists the pages and the pending requests. */
async function signIn(): Promise<void> {
  vi.stubEnv("VITE_TREEHOUSE_ACCOUNTS_URL", ACCOUNTS);
  vi.stubEnv("VITE_TREEHOUSE_BROKER_URL", BROKER);
  vi.stubEnv("VITE_TREEHOUSE_PAGES_URL", PAGES);
  vi.stubEnv("VITE_TREEHOUSE_SIGNIN", "hop");
  bed = await startBed({ device: "phone" });
  await bed.load();
  void (await import("../lib/app.svelte")).signInThroughBrowser();
  const hop = await until(() => Object.values(sessionStorage).flatMap((value) => (value.startsWith("{") ? [JSON.parse(value) as { state?: string }] : [])).find((each) => each.state), "the hop to keep its state");
  jsdom.reconfigure({ url: `${location.origin}/?code=code-1&state=${hop.state}` });
  await bed.reload();
}

it("shows what the seat asked for and approves with the request id and a share token", async () => {
  const server = services([request([])]);
  await signIn();
  const card = await screen.findByRole("region", { name: "Public link requests" });
  within(card).getByText("Launch checklist");
  within(card).getByText(/Link lasts: 30 days\. 2 files\./);
  expect(within(card).getByRole("list", { name: "Files" }).textContent).toContain("logo.png");
  within(card).getByText(/People who open this can keep a copy, and revoking will not take it back/);
  within(card).getByRole("button", { name: "Preview" });

  fireEvent.click(within(card).getByRole("button", { name: "Make public" }));
  await until(() => screen.queryByRole("region", { name: "Public link requests" }) === null, "the answered card to go");
  expect(server.calls).toEqual(["approve Bearer share-1"]);
  expect(server.bodies, "the request fixes the digest and the expiry").toEqual([{ request: REQUEST, acknowledge: false }]);
});

it("lists personal data on the card and acknowledges it with the one click", async () => {
  const found = [{ rule: "email address", kind: "personal", file: "index.html", line: 12 }, { rule: "file not scanned", kind: "unscanned", file: "logo.png", line: 0 }];
  const server = services([request(found)]);
  await signIn();
  const card = await screen.findByRole("region", { name: "Public link requests" });
  within(card).getByText("email address in index.html, line 12");
  expect(within(card).getByRole("list", { name: "Not scannable" }).textContent).toContain("logo.png");
  fireEvent.click(within(card).getByRole("button", { name: "Make public anyway" }));
  await until(() => server.calls.length === 1, "the approval");
  expect(server.bodies).toEqual([{ request: REQUEST, acknowledge: true }]);
});

it("declines with the share token, and says why a changed page cannot be approved", async () => {
  const declined = services([request([])]);
  await signIn();
  fireEvent.click(within(await screen.findByRole("region", { name: "Public link requests" })).getByRole("button", { name: "Decline" }));
  await until(() => declined.calls.length === 1, "the decline");
  expect(declined.calls).toEqual(["deny Bearer share-1"]);
  await bed.stop();
  vi.restoreAllMocks();

  services([request([])], { status: 409, body: { error: "digest_changed", message: "the page changed" } });
  await signIn();
  fireEvent.click(within(await screen.findByRole("region", { name: "Public link requests" })).getByRole("button", { name: "Make public" }));
  await screen.findByText(/The page changed after the seat asked/);
});
