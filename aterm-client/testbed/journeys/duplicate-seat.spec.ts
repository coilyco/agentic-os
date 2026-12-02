// COI-3742: a running seat starts another like it: same role, same harness, no
// conversation, and the app lands on the new seat as a launch does (COI-3480).
// The in-flight and read-only holds are app-duplicate.test.ts, since the mock
// answers a launch in one round trip.
import type { Page } from "@playwright/test";
import { expect, kindOf, SEATS, test, openSidebar, leaveSidebar } from "../harness.ts";

const SEATS_BUTTON = /Seats, starting a seat, hosts and settings/;
const newSeatHeading = (page: Page) => page.getByRole("heading", { name: "New-Seat", level: 1 });
const openList = async (page: Page, phone: boolean) => {
  if (phone) await page.getByRole("button", { name: SEATS_BUTTON }).click();
};
const rowOf = (page: Page, identity: string) => page.locator(".seat-row").filter({ hasText: identity });
// The harness key the row names, so the journey asserts what a person sees, not a guess.
const harnessOf = (page: Page, identity: string) => rowOf(page, identity).locator(".harness").first().innerText();

test.describe("duplicate a seat", () => {
  test("the row starts another seat of the same role and harness, and lands on it", async ({ bed }, info) => {
    const phone = kindOf(info) === "phone";
    await bed.openSeat(SEATS.beetle);
    await openList(bed.page, phone);
    const harness = await harnessOf(bed.page, SEATS.imp.name);
    const duplicate = rowOf(bed.page, SEATS.imp.name).getByRole("button", { name: "Duplicate this seat" });
    await expect(duplicate).toBeEnabled();
    const box = await duplicate.boundingBox();
    expect(box?.width, "a 44px target").toBeGreaterThanOrEqual(44);
    expect(box?.height, "a 44px target").toBeGreaterThanOrEqual(44);
    await bed.step("row", { compare: false });
    await duplicate.click();
    await expect.poll(() => bed.mock.launches).toEqual([{ role: "frontend-eng", seat: harness }]);
    await expect(newSeatHeading(bed.page)).toBeAttached();
    await expect(bed.page.locator(".xterm-rows")).toBeVisible();
    await bed.step("landed", { compare: false });
  });

  test("the open seat's sidebar duplicates it too", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    await openSidebar(bed.page);
    const own = bed.page.locator("aside.panel").getByRole("button", { name: "Duplicate this seat" });
    await expect(own).toContainText("Duplicate");
    await bed.step("sidebar", { compare: false });
    await own.click();
    await expect.poll(() => bed.mock.launches.map((each) => each.role)).toEqual(["frontend-eng"]);
    await leaveSidebar(bed.page);
    await expect(newSeatHeading(bed.page)).toBeAttached();
  });

  test("the sidebar button works by keyboard", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    await openSidebar(bed.page);
    const own = bed.page.locator("aside.panel").getByRole("button", { name: "Duplicate this seat" });
    await own.focus();
    await expect(own).toBeFocused();
    await bed.page.keyboard.press("Enter");
    await expect.poll(() => bed.mock.launches).toHaveLength(1);
  });

  test.describe("a host that stops answering", () => {
    test.beforeEach(async ({ page }) => {
      test.setTimeout(120_000);
      await page.clock.install();
    });

    test("Duplicate is held while reconnecting", async ({ bed }, info) => {
      const phone = kindOf(info) === "phone";
      await bed.openSeat(SEATS.beetle);
      await openList(bed.page, phone);
      const duplicate = rowOf(bed.page, SEATS.imp.name).getByRole("button", { name: "Duplicate this seat" });
      await expect(duplicate).toBeEnabled();
      await bed.page.clock.pauseAt(new Date(Date.now() + 5000));
      bed.mock.dials("refuse");
      bed.mock.dropClients();
      // A drop shows nothing in the quiet window (COI-4029), so fake time passes it.
      for (let left = 15_000; left > 0; left -= 1000) {
        await bed.page.clock.runFor(1000);
        await bed.page.waitForTimeout(40);
      }
      await expect(duplicate, "held while the redial is refused").toBeDisabled();
      await expect(duplicate).toHaveAttribute("title", "Reconnecting.");
      // bed.step waits on animation frames, which a paused clock never delivers.
      await bed.page.screenshot({ path: info.outputPath("reconnecting.png") });
      expect(bed.mock.launches).toHaveLength(0);
    });
  });
});
