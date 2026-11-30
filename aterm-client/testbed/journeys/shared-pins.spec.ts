// COI-3917: the daemon holds the pins, so a pin set on one client shows on another,
// an unpin clears both, and a device's own pins move to the daemon once.
import type { Browser, Page } from "@playwright/test";
import { expect, kindOf, listedSeats, loadFonts, SEATS, test } from "../harness.ts";

test.use({ mockOptions: { pins: true } });
test.beforeEach(({}, info) => test.skip(kindOf(info) === "landscape", "landscape is its own journey"));

const overview = (page: Page) => page.getByRole("region", { name: "Seats", exact: true });
const pinnedRows = (page: Page) => overview(page).locator('section[data-group="pinned"] li');
// A seat pins from inside itself: open it from the side list, then its header's Pin.
async function pinOf(page: Page, name: string) {
  await page.getByRole("tab", { name: new RegExp(name) }).first().click();
  return page.locator("header").getByRole("button", { name: "Pin to the top" });
}

async function client(page: Page): Promise<Page> {
  await page.goto("/");
  await loadFonts(page);
  await page.getByRole("tab", { name: /this Mac/ }).click();
  await expect(overview(page)).toBeVisible();
  return page;
}

// A second device: its own storage and a desktop's size, so a seat's header has Pin.
async function desktop(browser: Browser, url: string): Promise<Page> {
  const context = await browser.newContext({ viewport: { width: 1440, height: 900 }, baseURL: url });
  return client(await context.newPage());
}

test("a pin set on one client shows in the other's Pinned section, and an unpin clears both", async ({ page, mock, browser }) => {
  const here = await client(page);
  const there = await desktop(browser, mock.url);
  const pin = await pinOf(there, SEATS.griffin.name);
  await pin.click();
  await expect.poll(() => mock.pinsNow().pinned).toEqual([SEATS.griffin.id]);
  await expect(pinnedRows(here), "the other client's Pinned section").toHaveCount(1);
  await expect(pinnedRows(here)).toContainText(SEATS.griffin.name);
  await expect.poll(() => listedSeats(there).then((ids) => ids[0]), "the pinning client's own list").toBe(SEATS.griffin.id);
  await pin.click();
  await expect.poll(() => mock.pinsNow().unpinned).toEqual([SEATS.griffin.id]);
  await expect(pinnedRows(here)).toHaveCount(0);
  await expect(pin).toHaveAttribute("aria-pressed", "false");
  await there.context().close();
});

test("a device's own pins move to the daemon once, and the daemon's choice wins", async ({ page, mock, browser }) => {
  const there = await desktop(browser, mock.url);
  // The daemon already holds an unpin for Griffin-Goose, set on another device.
  const griffin = await pinOf(there, SEATS.griffin.name);
  await griffin.click();
  await griffin.click();
  await expect.poll(() => mock.pinsNow().unpinned).toEqual([SEATS.griffin.id]);
  await page.addInitScript(([beetle, griffin]) => {
    if (localStorage.getItem("aterm.pins-merged.v1") === null) localStorage.setItem("aterm.pins.v1", JSON.stringify({ pinned: [beetle, griffin], unpinned: [] }));
  }, [SEATS.beetle.id, SEATS.griffin.id]);
  const here = await client(page);
  await expect.poll(() => mock.pinsNow()).toEqual({ pinned: [SEATS.beetle.id], unpinned: [SEATS.griffin.id] });
  await expect(pinnedRows(here)).toHaveCount(1);
  await expect(pinnedRows(here)).toContainText(SEATS.beetle.name);
  await there.getByRole("tab", { name: /this Mac/ }).click();
  await expect(pinnedRows(there)).toContainText(SEATS.beetle.name);
  await expect.poll(() => here.evaluate(() => JSON.parse(localStorage.getItem("aterm.pins-merged.v1") ?? "[]").length), "the merge is remembered").toBe(1);
  // Unpinned elsewhere, it stays so after a reload: the local copy is not read again.
  await (await pinOf(there, SEATS.beetle.name)).click();
  await expect(pinnedRows(here)).toHaveCount(0);
  await here.reload();
  await here.getByRole("tab", { name: /this Mac/ }).click();
  await expect(overview(here)).toBeVisible();
  await expect.poll(() => mock.pinsNow().pinned).toEqual([]);
  await expect(pinnedRows(here)).toHaveCount(0);
  await there.context().close();
});

test("a locked device cannot pin, says why, and the pin goes back", async ({ mock, browser }) => {
  const there = await desktop(browser, mock.url);
  const pin = await pinOf(there, SEATS.griffin.name);
  await expect(pin).toBeVisible();
  mock.lockAll();
  await expect(there.getByText(/This device is locked/), "the banner").toHaveCount(1);
  await pin.click();
  // Once in the read-only banner, and once more as the pin's own refusal.
  await expect(there.getByText(/This device is locked/), "the refusal is said").toHaveCount(2);
  await expect(pin).toHaveAttribute("aria-pressed", "false");
  expect(mock.pinsNow()).toEqual({ pinned: [], unpinned: [] });
  await there.context().close();
});
