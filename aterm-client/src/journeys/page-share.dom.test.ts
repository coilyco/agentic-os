// the owner makes a page public from the reader's menu, then revokes it. The pages
// server is played here, so what it was sent is read back: which token each call carried,
// and that a revoked link is gone from its store (COI-5737).
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, screen, startBed, until, within, type Bed } from "./bed.ts";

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
const SHARE = "https://share.testbed.invalid";
const TOKEN = "t".repeat(32);
const json = (status: number, body?: unknown) => new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
const entry = { page: PAGE, title: "Launch checklist", files: 1, bytes: 1, created: new Date().toISOString(), updated: new Date().toISOString() };
const link = { token: TOKEN, page: PAGE, url: `${SHARE}/p/${TOKEN}/`, created: 1793827200, expires: 1794432000, files: 1, bytes: 1, digest: "0".repeat(64) };

/** What the pages server holds, and what each call to it carried. */
function services(options: { publicOn: boolean; scan?: { status: number; body: unknown } }) {
  const calls: string[] = [];
  const live = new Map<string, typeof link>();
  const shut = globalThis.fetch;
  vi.stubGlobal("fetch", async (input: string | URL | Request, init?: RequestInit) => {
    const request = new Request(input, init);
    const url = new URL(request.url);
    const auth = request.headers.get("Authorization") ?? "";
    if (url.origin === ACCOUNTS) {
      if (url.pathname === "/v1/auth/handoff") return json(200, { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" });
      if (url.pathname === "/v1/pages/token") {
        const scope = ((await request.json()) as { scope?: string }).scope ?? "read";
        return json(200, { token: `${scope}-1`, expires_in: 600, scope });
      }
      return json(404, { error: "not_found", message: "not here" });
    }
    if (url.origin === BROKER) return json(200, { daemons: [] });
    if (url.origin === PAGES) {
      const path = url.pathname;
      if (path === "/v1/pages") return json(200, { pages: [entry] });
      if (path === `/v1/pages/${PAGE}/view`) return json(200, { page: PAGE, url: `${PAGES}/s/1/sig/${PAGE}/index.html`, expires: 4_102_444_800 });
      if (path === `/v1/pages/${PAGE}/public`) {
        calls.push(`${request.method} public ${auth}`);
        if (!options.publicOn) return json(403, { error: "forbidden", message: "Public links are off." });
        if (request.method === "GET") return json(200, { links: [...live.values()] });
        if (options.scan) return json(options.scan.status, options.scan.body);
        if (auth !== "Bearer share-1") return json(401, { error: "unauthorized", message: "A share token is needed." });
        live.set(TOKEN, link);
        return json(201, link);
      }
      if (path === `/v1/pages/${PAGE}/public/${TOKEN}` && request.method === "DELETE") {
        calls.push(`DELETE public ${auth}`);
        live.delete(TOKEN);
        return json(204);
      }
    }
    return shut(input, init);
  });
  return { calls, live };
}

/** Signs in through the accounts hop, then opens the page from the list. */
async function openPage(): Promise<HTMLElement> {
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
  const card = await screen.findByRole("region", { name: "New pages for you" });
  fireEvent.click(within(card).getByRole("button", { name: "Launch checklist" }));
  return screen.findByRole("dialog", { name: "Launch checklist" });
}

it("makes a page public from the menu, shows the link with Copy, and Revoke ends it", async () => {
  const server = services({ publicOn: true });
  const reader = await openPage();
  fireEvent.click(within(reader).getByRole("button", { name: "More" }));
  fireEvent.click(await screen.findByRole("menuitem", { name: "Public link" }));

  const panel = await screen.findByRole("region", { name: "Public link" });
  fireEvent.click(within(panel).getByRole("button", { name: "Make public" }));
  const field = (await within(panel).findByLabelText("Public link")) as HTMLInputElement;
  expect(field.value).toBe(link.url);
  expect(server.calls, "the list read with the read token, the copy made with the share token").toEqual(["GET public Bearer read-1", "POST public Bearer share-1"]);
  within(panel).getByText(/People who open it can keep a copy, and revoking will not take that back/);

  fireEvent.click(within(panel).getByRole("button", { name: "Revoke" }));
  await until(() => within(panel).queryByRole("button", { name: "Make public" }), "the panel to offer a link again");
  expect(server.live.size, "the server no longer holds the copy").toBe(0);
  expect(server.calls.at(-1)).toBe("DELETE public Bearer share-1");
});

it("offers no Public link where the server has public links off", async () => {
  const server = services({ publicOn: false });
  const reader = await openPage();
  await until(() => server.calls.length > 0, "the reader to ask whether public links are offered");
  await new Promise((resolve) => setTimeout(resolve, 50));
  fireEvent.click(within(reader).getByRole("button", { name: "More" }));
  await screen.findByRole("menuitem", { name: "Open in browser" });
  expect(screen.queryByRole("menuitem", { name: "Public link" }), "the entry stays away").toBeNull();
  expect(screen.queryByRole("region", { name: "Public link" })).toBeNull();
});

it("asks again before making a page public that holds personal data, and says why a secret is refused", async () => {
  const found = [{ rule: "email address", kind: "personal", file: "index.html", line: 12 }];
  services({ publicOn: true, scan: { status: 409, body: { error: "needs_ack", message: "personal data", findings: found } } });
  const reader = await openPage();
  fireEvent.click(within(reader).getByRole("button", { name: "More" }));
  fireEvent.click(await screen.findByRole("menuitem", { name: "Public link" }));
  const panel = await screen.findByRole("region", { name: "Public link" });
  fireEvent.click(within(panel).getByRole("button", { name: "Make public" }));
  await within(panel).findByText("email address in index.html, line 12");
  within(panel).getByRole("button", { name: "Make public anyway" });
});
