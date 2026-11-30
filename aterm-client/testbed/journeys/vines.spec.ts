// COI-3898: vines grow on the transcript's two vertical edges on a desktop, and nowhere
// on a phone until a phone sample is approved. They are hidden and take no pointer.
import { expect, kindOf, SEATS, test } from "../harness.ts";

// The edge decoration only. A loading vine (COI-4104) has its own journey.
const vines = (bed: { page: import("@playwright/test").Page }) => bed.page.locator(".vine:not(.loading)");

test.describe("on a desktop", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "desktop", "the vines are desktop only for now"));

  test("a vine grows on each edge of the transcript, hidden from the accessibility tree", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    const toggle = bed.page.getByRole("button", { name: /side panel/i }).first();
    if (!(await bed.page.locator('[role="separator"]').isVisible())) await toggle.click();
    await expect(vines(bed), "one on the sidebar's edge, one on the side panel's").toHaveCount(2);
    for (const vine of await vines(bed).all()) {
      await expect(vine).toHaveAttribute("aria-hidden", "true");
      expect(await vine.evaluate((node) => getComputedStyle(node).pointerEvents)).toBe("none");
      await expect(vine.locator("path.leaf").first(), "it has leaves").toBeAttached();
    }
    const snapshot = await bed.page.locator("body").ariaSnapshot();
    expect(snapshot, "no vine in what a screen reader hears").not.toMatch(/vine|leaf/i);
    await bed.step("dark", { compare: false });

    await bed.page.emulateMedia({ colorScheme: "light" });
    await bed.page.evaluate(() => document.documentElement.setAttribute("data-theme", "light"));
    await bed.step("light", { compare: false });
  });

  test("the transcript keeps its width: the vine sits on the line and takes no room", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    const left = vines(bed).first();
    expect((await left.boundingBox())?.width ?? -1, "a zero-width slot").toBe(0);
    const sidebar = await bed.page.locator(".sidebar").first().boundingBox();
    const box = await left.boundingBox();
    expect(Math.abs((box?.x ?? 0) - ((sidebar?.x ?? 0) + (sidebar?.width ?? 0))), "on the sidebar's edge").toBeLessThanOrEqual(1);
  });

  test("a leaf never reaches past the transcript's own padding", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    const reach = await bed.page.evaluate(() => {
      const leaves = [...document.querySelectorAll(".vine:not(.loading) path.leaf")].map((leaf) => leaf.getBoundingClientRect());
      const vine = document.querySelector(".vine:not(.loading)")!.getBoundingClientRect();
      return Math.max(...leaves.filter((leaf) => leaf.left < vine.left + 40).map((leaf) => leaf.right - vine.left));
    });
    expect(reach, "inside the 16px the transcript keeps clear").toBeLessThan(14);
  });
});

test.describe("on a phone", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the phone layout"));

  test("no vine shows until a phone sample is approved, held either way", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    for (const vine of await vines(bed).all()) await expect(vine).toBeHidden();
    // On its side a phone is wider than the phone breakpoint, and still a phone.
    await bed.page.setViewportSize({ width: 844, height: 390 });
    for (const vine of await vines(bed).all()) await expect(vine, "a phone on its side").toBeHidden();
  });
});
