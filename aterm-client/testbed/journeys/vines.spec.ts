// COI-3898, COI-4140: vines grow on the vertical edges on a desktop, and a phone has one
// under its seat bar instead. They are hidden and take no pointer.
import { expect, kindOf, SEATS, test, openSidebar } from "../harness.ts";

// The edge decoration only. A loading vine (COI-4104) has its own journey.
const vines = (bed: { page: import("@playwright/test").Page }) => bed.page.locator(".vine:not(.loading)");

test.describe("on a desktop", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "desktop", "the vines are desktop only for now"));

  test("a vine grows on each edge of the transcript, hidden from the accessibility tree", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    await openSidebar(bed.page);
    await expect(vines(bed), "one on the sidebar's edge, one on the side panel's").toHaveCount(2);
    for (const vine of await vines(bed).all()) {
      await expect(vine).toHaveAttribute("aria-hidden", "true");
      expect(await vine.evaluate((node) => getComputedStyle(node).pointerEvents)).toBe("none");
      await expect(vine.locator(".leaf").first(), "it has leaves").toBeAttached();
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

  test("the grow-in lets go once it has played, so a restyle skips the leaves", async ({ bed }) => {
    await bed.page.emulateMedia({ reducedMotion: "no-preference" });
    await bed.openSeat(SEATS.imp);
    const held = () => bed.page.evaluate(() => document.getAnimations().filter((one) => (one.effect as KeyframeEffect).target?.closest(".vine:not(.loading)")).length);
    await expect.poll(held, { message: "no finished animation still applied", timeout: 8000 }).toBe(0);
    await expect(vines(bed).first().locator(".leaf").first()).toHaveCSS("opacity", "1");
  });

  test("a leaf never reaches past the transcript's own padding", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    const reach = await bed.page.evaluate(() => {
      const leaves = [...document.querySelectorAll(".vine:not(.loading):not(.across) .leaf")].map((leaf) => leaf.getBoundingClientRect());
      const vine = document.querySelector(".vine:not(.loading):not(.across)")!.getBoundingClientRect();
      return { count: leaves.length, reach: Math.max(...leaves.filter((leaf) => leaf.left < vine.left + 40).map((leaf) => leaf.right - vine.left)) };
    });
    expect(reach.count, "it has leaves to measure").toBeGreaterThan(5);
    expect(reach.reach, "inside the 16px the transcript keeps clear").toBeLessThan(14);
  });
});

test.describe("on a phone", () => {
  test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the phone layout"));

  test("the seat bar's lower edge is a vine, and no edge vine stands, held either way", async ({ bed }) => {
    await bed.openSeat(SEATS.imp);
    for (const vine of await bed.page.locator(".vine:not(.loading):not(.across)").all()) await expect(vine).toBeHidden();
    await expect(bed.page.locator(".bar-edge svg"), "the vine under the seat bar (COI-4130)").toBeVisible();
    await expect(bed.page.locator(".bar-edge .leaf").first()).toBeAttached();
    // On its side a phone is wider than the phone breakpoint, and still a phone.
    await bed.page.setViewportSize({ width: 844, height: 390 });
    for (const vine of await bed.page.locator(".vine:not(.loading):not(.across)").all()) await expect(vine, "a phone on its side").toBeHidden();
  });
});
