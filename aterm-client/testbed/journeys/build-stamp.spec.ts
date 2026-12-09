// COI-4028: every screen names its build in the top left until v1. COI-4087: in a
// row of its own, as "client // daemon // time", covering nothing. The test bed pins
// the client's to `testbed` and its time to 2026-01-01. The mock daemon says `testbed`.
import type { Locator, Page } from "@playwright/test";
import { expect, SEATS, seatEntry, test } from "../harness.ts";

test.use({ buildStamp: true });

async function stamped(page: Page, below: Locator): Promise<void> {
  const stamp = page.locator(".build-stamp");
  await expect(stamp).toHaveText("testbed // testbed // 2026-01-01 00:00Z");
  const box = (await stamp.boundingBox())!;
  const root = await page.evaluate(() => {
    const style = getComputedStyle(document.documentElement);
    return { inset: parseFloat(style.getPropertyValue("--safe-top")) || 0, row: parseFloat(style.getPropertyValue("--stamp-row")) || 0 };
  });
  expect(box.y, "inside the safe area").toBeGreaterThanOrEqual(root.inset);
  expect(box.x, "at the left edge").toBeLessThanOrEqual(16);
  expect(root.row, "a row is reserved for it").toBe(14);
  expect(box.height, "one line, the reserved row's height").toBe(root.row);
  expect(await stamp.evaluate((el) => el.scrollWidth <= el.clientWidth), "the whole text fits").toBe(true);
  const shell = await page.locator(".shell").evaluate((el) => el.getBoundingClientRect().top + parseFloat(getComputedStyle(el).paddingTop));
  expect(shell, "the app starts below the stamp's row").toBeGreaterThanOrEqual(box.y + box.height);
  expect((await below.boundingBox())!.y, "the screen's first block starts below the stamp").toBeGreaterThanOrEqual(box.y + box.height);
  expect(await stamp.evaluate((el) => getComputedStyle(el).pointerEvents), "it takes no taps").toBe("none");
  expect(await stamp.getAttribute("aria-hidden"), "a screen reader skips it").toBe("true");
}

test("Seats and an open seat both show the build stamp in its own row, over nothing", async ({ page, bed }) => {
  await page.goto("/");
  await page.getByRole("tab", { name: /this Mac/ }).click();
  const seats = page.getByRole("region", { name: "Seats", exact: true });
  await expect(seats).toBeVisible();
  await stamped(page, seats);
  await bed.step("seats");

  await seatEntry(page, SEATS.imp.name).click();
  await expect(page.locator(".xterm-rows")).toBeVisible();
  await stamped(page, page.locator("#main-panel"));
  await bed.step("seat", { mask: [bed.screen()] });
});
