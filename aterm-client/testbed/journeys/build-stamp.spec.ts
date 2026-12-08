// COI-4028: every screen names its build in the top left until v1, as "client // daemon".
// The test bed pins the client's to `testbed`, and the mock daemon says `testbed`.
import type { Page } from "@playwright/test";
import { expect, SEATS, seatEntry, test } from "../harness.ts";

test.use({ buildStamp: true });

async function stamped(page: Page): Promise<void> {
  const stamp = page.locator(".build-stamp");
  await expect(stamp).toHaveText("testbed // testbed");
  const box = (await stamp.boundingBox())!;
  const inset = await page.evaluate(() => parseFloat(getComputedStyle(document.documentElement).getPropertyValue("--safe-top")) || 0);
  expect(box.y, "inside the safe area").toBeGreaterThanOrEqual(inset);
  expect(box.x, "at the left edge").toBeLessThanOrEqual(16);
  expect(await stamp.evaluate((el) => getComputedStyle(el).pointerEvents), "it takes no taps").toBe("none");
  expect(await stamp.getAttribute("aria-hidden"), "a screen reader skips it").toBe("true");
}

test("Seats and an open seat both show the build stamp, and it takes nothing from the page", async ({ page, bed }) => {
  await page.goto("/");
  await page.getByRole("tab", { name: /this Mac/ }).click();
  await expect(page.getByRole("region", { name: "Seats", exact: true })).toBeVisible();
  await stamped(page);
  await bed.step("seats");

  await seatEntry(page, SEATS.imp.name).click();
  await expect(page.locator(".xterm-rows")).toBeVisible();
  await stamped(page);
  await bed.step("seat", { mask: [bed.screen()] });
});
