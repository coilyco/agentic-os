// Journey: sign out of the Treehouse account from Settings (COI-3980), on every project.
// The Treehouse build names accounts and a broker that never resolve, so it plays both.
import { expect, test as base, type Page, type Route } from "@playwright/test";
import { startMock, type Mock } from "../mock-daemon.ts";

const ACCOUNTS = "https://accounts.testbed.invalid";
const BROKER = "https://broker.testbed.invalid";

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

/** Accounts and the broker as the real ones answer, and every logout accounts saw. */
async function services(page: Page): Promise<{ logouts: string[] }> {
  const seen = { logouts: [] as string[] };
  await page.route(`${ACCOUNTS}/**`, async (route: Route) => {
    const url = new URL(route.request().url());
    if (route.request().method() === "OPTIONS") return route.fulfill({ status: 204, headers: cors });
    if (url.pathname === "/signin") {
      const back = new URL(url.searchParams.get("redirect_uri")!);
      back.search = new URLSearchParams({ code: "code-1", state: url.searchParams.get("state")! }).toString();
      return route.fulfill({ status: 200, contentType: "text/html", body: `<script>location.replace(${JSON.stringify(back.toString())})</script>` });
    }
    if (url.pathname === "/v1/auth/handoff") return route.fulfill({ status: 200, headers: cors, json: { access_token: "acc-1", expires_in: 900, refresh_token: "ref-1", account_id: "acct-1", name: "Tester" } });
    if (url.pathname === "/v1/auth/logout") {
      seen.logouts.push(route.request().headers().authorization ?? "");
      return route.fulfill({ status: 204, headers: cors });
    }
    return route.fulfill({ status: 404, headers: cors, json: { error: "not_found", message: "not here" } });
  });
  await page.route(`${BROKER}/**`, (route: Route) =>
    route.request().method() === "OPTIONS" ? route.fulfill({ status: 204, headers: cors }) : route.fulfill({ status: 200, headers: cors, json: { daemons: [] } }),
  );
  return seen;
}

/** Settings sits in the side list on a desktop, and behind the host menu on a phone. */
async function openSettings(page: Page): Promise<void> {
  const direct = page.getByRole("button", { name: "Settings", exact: true });
  if (!(await direct.first().isVisible())) await page.getByRole("button", { name: /Seats, starting a seat, hosts and settings/ }).click();
  await direct.first().click();
  await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toBeVisible();
}

test("sign out from Settings ends the session at accounts and lands on sign-in", async ({ page }, info) => {
  const seen = await services(page);
  await page.goto("/");
  await page.getByRole("button", { name: "Sign in with a passkey" }).click();
  await expect(page.getByText("Signed in as Tester.")).toBeVisible();

  await openSettings(page);
  const account = page.getByRole("region", { name: "Account" });
  await expect(account).toContainText("Signed in as Tester.");
  await expect(account, "it says what sign-out keeps").toContainText("This device keeps its passkey and its key");
  const signOut = account.getByRole("button", { name: "Sign out" });
  await signOut.scrollIntoViewIfNeeded();
  const box = (await signOut.boundingBox()) ?? { height: 0 };
  expect(box.height, "a 44px target").toBeGreaterThanOrEqual(44);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth), "no sideways scroll").toBe(true);
  await page.screenshot({ path: info.outputPath("1-settings-account.png") });

  await signOut.click();
  const signIn = page.getByRole("button", { name: "Sign in with a passkey" });
  await expect(signIn).toBeVisible();
  await expect(page.getByRole("heading", { name: "Settings", level: 1 })).toHaveCount(0);
  await expect(signIn, "focus lands on sign-in").toBeFocused();
  expect(seen.logouts, "accounts was told, with the session's token").toEqual(["Bearer acc-1"]);
  await page.screenshot({ path: info.outputPath("2-signed-out.png") });
});
