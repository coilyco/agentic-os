// COI-3773 on every phone: sign in, the hosted pages list with no machine online,
// and one opens from its signed URL in a script-only sandbox. The Treehouse build names
// accounts, a broker and a pages API that never resolve, so this journey plays all three.
import { expect, test as base, type Page, type Route } from "@playwright/test";
import { startMock, type Mock } from "../mock-daemon.ts";

const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";
const PAGES = "https://pages.testbed.invalid";
const ORIGIN = "https://apps.testbed.invalid";
const PAGE = "pg_abcdefghijklmnopqrst";
const SIGNED = `/s/1893456000/NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs/${PAGE}/`;

const test = base.extend<{ mock: Mock }>({
  mock: async ({}, use) => {
    const mock = await startMock({ dist: "dist-treehouse" });
    await use(mock);
    await mock.stop();
  },
  baseURL: async ({ mock }, use) => {
    await use(mock.url);
  },
});

const cors = { "access-control-allow-origin": "*", "access-control-allow-headers": "authorization, content-type", "access-control-allow-methods": "GET, POST, OPTIONS" };

const HTML = `<!doctype html><html><head><meta name="viewport" content="width=device-width"><title>Launch checklist</title><link rel="stylesheet" href="style.css"></head>
<body><h1>Launch checklist</h1><p id="script">Scripts did not run</p><p id="storage">Storage not checked</p>
<script>document.getElementById("script").textContent = "Scripts ran";
try { localStorage.length; document.getElementById("storage").textContent = "Storage open"; } catch { document.getElementById("storage").textContent = "Storage blocked"; }</script></body></html>`;

/** Accounts, the broker and the pages host as the real ones answer, and what each saw. */
async function services(page: Page, list: unknown[]): Promise<{ views: string[] }> {
  const seen = { views: [] as string[] };
  await page.route(`${ACCOUNTS}/**`, async (route: Route) => {
    const url = new URL(route.request().url());
    if (route.request().method() === "OPTIONS") return route.fulfill({ status: 204, headers: cors });
    if (url.pathname === "/signin") {
      const back = new URL(url.searchParams.get("redirect_uri")!);
      back.search = new URLSearchParams({ code: "code-1", state: url.searchParams.get("state")! }).toString();
      return route.fulfill({ status: 200, contentType: "text/html", body: `<script>location.replace(${JSON.stringify(back.toString())})</script>` });
    }
    if (url.pathname === "/v1/auth/handoff") return route.fulfill({ status: 200, headers: cors, json: { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" } });
    if (url.pathname === "/v1/pages/token") return route.fulfill({ status: 200, headers: cors, json: { token: "read-1", scope: "read", expires_in: 600 } });
    return route.fulfill({ status: 404, headers: cors, json: { error: "not_found", message: "not here" } });
  });
  await page.route(`${BROKER}/**`, (route: Route) =>
    route.request().method() === "OPTIONS" ? route.fulfill({ status: 204, headers: cors }) : route.fulfill({ status: 200, headers: cors, json: { daemons: [] } }),
  );
  await page.route(`${PAGES}/**`, async (route: Route) => {
    const url = new URL(route.request().url());
    if (route.request().method() === "OPTIONS") return route.fulfill({ status: 204, headers: cors });
    if (url.pathname === "/v1/pages") return route.fulfill({ status: 200, headers: cors, json: { pages: list } });
    if (url.pathname === `/v1/pages/${PAGE}/view`) {
      seen.views.push(route.request().headers().authorization ?? "");
      return route.fulfill({ status: 200, headers: cors, json: { page: PAGE, url: `${ORIGIN}${SIGNED}index.html`, expires: 1893456000 } });
    }
    return route.fulfill({ status: 404, headers: cors, json: { error: "not_found", message: "no such page" } });
  });
  // The pages origin, with the headers its nginx sends (treehouse-servers pages.md).
  const headers = { "content-security-policy": `sandbox allow-scripts allow-forms; default-src 'none'; script-src ${ORIGIN} 'unsafe-inline'; style-src ${ORIGIN} 'unsafe-inline'; connect-src 'none'`, "referrer-policy": "no-referrer" };
  await page.route(`${ORIGIN}/**`, (route: Route) => {
    const path = new URL(route.request().url()).pathname;
    if (path === `${SIGNED}index.html`) return route.fulfill({ status: 200, contentType: "text/html", headers, body: HTML });
    if (path === `${SIGNED}style.css`) return route.fulfill({ status: 200, contentType: "text/css", headers, body: "h1 { color: rgb(22, 104, 47); }" });
    return route.fulfill({ status: 404, body: "" });
  });
  return seen;
}

const entry = { page: PAGE, title: "Launch checklist", files: 2, bytes: 900, created: "2026-11-28T18:00:00Z", updated: "2026-11-28T18:05:00Z" };

async function signIn(page: Page): Promise<void> {
  await page.goto("/");
  await page.getByRole("button", { name: "Sign in with a passkey" }).click();
  await expect(page.getByText("Signed in as Tester.")).toBeVisible();
}

test("signed in with no machine online, the account's page lists and opens in a script-only sandbox", async ({ page }, info) => {
  const seen = await services(page, [entry]);
  await signIn(page);
  const list = page.getByRole("region", { name: "Your pages" });
  await expect(list.getByRole("button", { name: /Launch checklist/ })).toBeVisible();
  await page.screenshot({ path: info.outputPath("list.png") });

  await list.getByRole("button", { name: /Launch checklist/ }).click();
  const reader = page.getByRole("dialog", { name: "Launch checklist" });
  await expect(reader).toBeVisible();
  const frame = reader.locator("iframe");
  await expect(frame, "scripts only, never the app's own origin").toHaveAttribute("sandbox", "allow-scripts");
  await expect(frame).toHaveAttribute("referrerpolicy", "no-referrer");
  const inside = page.frameLocator('iframe[title="Launch checklist"]');
  await expect(inside.getByText("Scripts ran")).toBeVisible();
  await expect(inside.getByText("Storage blocked"), "an opaque origin keeps no storage").toBeVisible();
  await expect(inside.getByRole("heading", { name: "Launch checklist" }), "its stylesheet loaded under the same signed prefix").toHaveCSS("color", "rgb(22, 104, 47)");
  expect(seen.views, "the view asked with the pages read token").toEqual(["Bearer read-1"]);
  await page.screenshot({ path: info.outputPath("open.png") });

  await reader.getByRole("button", { name: "Reload" }).click();
  await expect.poll(() => seen.views.length, "Reload signs a fresh URL").toBe(2);
  await reader.getByRole("button", { name: "Back" }).click();
  await expect(reader).toHaveCount(0);
  await expect(list.getByRole("button", { name: /Launch checklist/ }), "focus returns to the row").toBeFocused();
});

test("an account with no pages says so", async ({ page }) => {
  await services(page, []);
  await signIn(page);
  await expect(page.getByRole("region", { name: "Your pages" })).toContainText("No pages yet.");
});
