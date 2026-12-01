// Journey: the vine is the loading signal (COI-4104). It grows while the client waits on
// the link, and stops when the wait ends. A still vine means "done waiting".
import type { Page } from "@playwright/test";
import { expect, SEATS, test } from "../harness.ts";
import type { Mock } from "../mock-daemon.ts";

async function advanceUntil(page: Page, ms: number, done: () => boolean | Promise<boolean>): Promise<boolean> {
  for (let left = ms; left > 0; left -= 1000) {
    await page.clock.runFor(1000);
    await page.waitForTimeout(40);
    if (await done()) return true;
  }
  return false;
}

const attaches = (mock: Mock) => mock.heard.filter((type) => type === "roster").length;
const banner = (page: Page) => page.locator(".link .vine");

test.beforeEach(async ({ page }, info) => {
  test.skip(info.project.name === "desktop-1920", "the signal does not depend on the screen");
  test.setTimeout(120_000);
  await page.clock.install();
});

test("a lost link grows the vine under the banner, and it goes when the link is back", async ({ bed, mock }, info) => {
  // The bed runs with reduced motion, so this one asks for motion.
  await bed.page.emulateMedia({ reducedMotion: "no-preference" });
  await bed.openSeat(SEATS.imp);
  await bed.page.clock.pauseAt(new Date(Date.now() + 5000));
  const before = attaches(mock);
  mock.dials("refuse");
  mock.dropClients();
  expect(await advanceUntil(bed.page, 20_000, async () => (await banner(bed.page).count()) > 0)).toBe(true);
  await expect(banner(bed.page)).toHaveClass(/growing/);
  // A rule rounds its length down, so it never pushes the page sideways at 320px.
  expect(await bed.page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await bed.page.screenshot({ path: info.outputPath("1-reconnecting.png") });
  mock.dials("ok");
  expect(await advanceUntil(bed.page, 120_000, () => attaches(mock) > before)).toBe(true);
  await expect(banner(bed.page)).toHaveCount(0);
  await expect(bed.page.locator(".vine.growing")).toHaveCount(0);
});

test("with reduced motion the vine is there and still", async ({ bed, mock }) => {
  await bed.page.emulateMedia({ reducedMotion: "reduce" });
  await bed.openSeat(SEATS.imp);
  await bed.page.clock.pauseAt(new Date(Date.now() + 5000));
  mock.dials("refuse");
  mock.dropClients();
  expect(await advanceUntil(bed.page, 20_000, async () => (await banner(bed.page).count()) > 0)).toBe(true);
  await expect(banner(bed.page)).not.toHaveClass(/growing/);
  await expect(banner(bed.page).locator("svg")).toHaveCount(1);
});
