// COI-4027: a phone with two pinned seats, dead seats, and only the host selected,
// locked so the host's own page shows. The seat bar grew to fill the screen, and the
// host page was pushed below the menu.
import { expect, kindOf, loadFonts, test } from "../harness.ts";

test.use({ mockOptions: { lock: true, pinnedRoles: ["prod-director", "frontend-eng"], deadSeats: 8 }, viewport: { width: 390, height: 844 } });
test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the seat bar is a phone's"));

test("pinned seats keep the bar one row tall, and the host page sits above the menu", async ({ page, bed }) => {
  await page.goto("/");
  await loadFonts(page);
  await page.getByRole("tab", { name: /this Mac/ }).click();
  const bar = page.locator("nav.sidebar .bar");
  await expect(bar).toBeVisible();
  const heights = await page.evaluate(() => {
    const box = (selector: string) => document.querySelector(selector)?.getBoundingClientRect();
    return { bar: box("nav.sidebar .bar")?.height ?? 0, seats: box("nav.sidebar .bar .seats")?.height ?? 0, hostTop: box("#main-panel h1")?.top ?? -1, menuTop: box("#sidebar-menu")?.top ?? -1 };
  });
  expect(heights.bar, "the seat bar is one row of chips, not a band").toBeLessThanOrEqual(96);
  expect(heights.hostTop, "the host page shows on screen").toBeGreaterThanOrEqual(0);
  expect(heights.hostTop, "the host page sits above the menu").toBeLessThan(heights.menuTop);
  // The dead seats are a list on the page, not hidden off the side of the bar.
  await expect(page.getByRole("heading", { name: /^Dead/ })).toBeVisible();
  // The install card shows once the page has waited 2s for an install prompt, so a shot
  // taken near that mark came out with it or without it.
  await page.waitForTimeout(2500);
  await bed.step("locked-host");
});
