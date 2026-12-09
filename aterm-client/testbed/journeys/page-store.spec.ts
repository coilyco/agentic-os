// COI-3760: a durable host's page opens live and answers through window.treehouse.
// Nothing it sends can name another page, call another method, or leave.
import { readFileSync } from "node:fs";
import { expect, SEATS, test, type Bed } from "../harness.ts";

const HOSTED = readFileSync(new URL("../fixtures/hosted-page.html", import.meta.url), "utf8");
const ID = "pg_abcdefghijklmnopqrst";
const OTHER = "pg_someoneelsesxxxxxx";
const hosted = (extra: Record<string, unknown> = {}) => ({ id: ID, origin: "treehouse", title: "Launch date", html: HOSTED, standing: true, waiting: true, store_rev: 0, ...extra });

const reader = (bed: Bed) => bed.page.getByRole("dialog");
const live = (bed: Bed) => bed.page.frameLocator('iframe[title="Launch date"]');
const row = (bed: Bed) => bed.page.getByRole("button", { name: /^Launch date, from / });

async function openHosted(bed: Bed): Promise<void> {
  await bed.page.goto("/");
  await bed.page.getByRole("tab", { name: /this Mac/ }).click();
  bed.mock.addArtifact(SEATS.beetle.id, hosted());
  await row(bed).click();
  await expect(reader(bed)).toBeVisible();
}

test.describe("on a durable host", () => {
  test.use({ mockOptions: { artifacts: true, pageStore: true } });

  test("a hosted page opens live, with the bridge, in a script-only sandbox, and no claude.ai link", async ({ bed }) => {
    await openHosted(bed);
    const frame = bed.page.locator('iframe[title="Launch date"]');
    await expect(frame, "scripts only, never the app's own origin").toHaveAttribute("sandbox", "allow-scripts");
    await expect(frame).toHaveAttribute("referrerpolicy", "no-referrer");
    const doc = (await frame.getAttribute("srcdoc")) ?? "";
    expect(doc.indexOf("Content-Security-Policy"), "the policy is pinned first").toBeLessThan(doc.indexOf("window.treehouse"));
    await expect(live(bed).getByText(`page ${ID}`), "window.treehouse names its own page").toBeVisible();
    await expect(reader(bed).getByRole("button").first()).toHaveAccessibleName("Back");
    await expect(reader(bed).getByText("Open on claude.ai")).toHaveCount(0);
    await expect(reader(bed)).toContainText("Answers on this page are kept on its machine");
    await bed.step("hosted-reader", { compare: false });
  });

  test("an answer is saved to the store, and a seat's write reaches the page", async ({ bed }) => {
    await openHosted(bed);
    await live(bed).getByRole("button", { name: "Tuesday" }).click();
    await expect(live(bed).locator("#status")).toHaveText("saved Tuesday");
    await expect(live(bed).locator("#pick")).toHaveText("Tuesday");
    expect(bed.mock.storeOf(ID)).toEqual({ pick: "Tuesday" });
    bed.mock.seatWrite(ID, "pick", "Friday");
    await expect(live(bed).locator("#pick"), "onChange hears the seat").toHaveText("Friday");
  });

  test("a page cannot call another method or write to another page", async ({ bed }) => {
    await openHosted(bed);
    await expect(live(bed).locator("#bridge")).toContainText("page");
    await live(bed).locator("body").evaluate(() => (window as unknown as { probe(): Promise<void> }).probe());
    await expect(live(bed).locator("#probe")).toHaveText(/^unknown -32601, foreign rev \d+$/);
    expect(bed.mock.storeOf(ID), "the write lands on the page that sent it").toEqual({ probe: 1 });
    expect(bed.mock.storeOf(OTHER)).toEqual({});
  });

  test("nothing the page loads leaves for a host outside the policy", async ({ bed }) => {
    // A route sees only what reaches the network. A request the policy blocks never does.
    const seen: string[] = [];
    await bed.page.context().route("https://**/*", (route) => {
      seen.push(route.request().url());
      return route.fulfill({ status: 404, body: "" });
    });
    await openHosted(bed);
    await expect(live(bed).locator("#leak")).toHaveText("blocked");
    await live(bed).getByRole("button", { name: "Tuesday" }).click();
    await expect(live(bed).locator("#status")).toHaveText("saved Tuesday");
    expect(seen, "no https request leaves the app").toEqual([]);
  });

  test("an offline machine says so in the reader", async ({ bed }) => {
    await openHosted(bed);
    // It stays down, so the redial outlasts the quiet window (COI-4029).
    bed.mock.dials("refuse");
    bed.mock.dropClients();
    await expect(reader(bed)).toContainText("The machine that keeps this page is offline", { timeout: 20_000 });
  });

  test("an unlock that lapses refuses an answer as locked, and the reader offers Unlock", async ({ bed }) => {
    await openHosted(bed);
    bed.mock.lockAll();
    await expect(reader(bed)).toContainText("This device is locked, so answers on this page are not saved");
    await expect(reader(bed).getByRole("button", { name: "Go to the host page" }), "a direct host unlocks on its page").toBeVisible();
    await live(bed).getByRole("button", { name: "Tuesday" }).click();
    await expect(live(bed).locator("#status")).toHaveText("refused: locked");
    await bed.step("locked-reader", { compare: false });
    expect(bed.mock.storeOf(ID)).toEqual({});
  });
});
