// COI-3324, COI-4088, COI-4144: no strip under a phone's composer and no tab row in the
// sidebar. One 44px switch picks what it shows, and it opens on a tab with content.
import { expect, kindOf, openSidebar, SEATS, test } from "../harness.ts";

test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the sheet is the phone layout"));

test("no strip under the composer, no tab row in the sidebar, and one 44px switch", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  const switcher = bed.page.locator("#side-switch");
  await expect(switcher, "nothing of it while the sidebar is shut").toBeHidden();
  await openSidebar(bed.page);
  await expect(bed.page.locator("aside.panel").getByRole("tab"), "no row of tabs").toHaveCount(0);
  const box = await switcher.boundingBox();
  expect(box?.height, "the switch is a finger's height").toBeGreaterThanOrEqual(44);
  expect(box?.width, "and a finger's width").toBeGreaterThanOrEqual(44);
  await switcher.click();
  await expect(bed.page.getByRole("menu", { name: "Side panel views" }).getByRole("menuitemradio")).toHaveCount(4);
  await bed.step("strip");
});

test("a frontend seat with no browser page opens on Messages, not the empty Browser", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  await openSidebar(bed.page);
  await expect(bed.page.locator("#side-panel")).toHaveAttribute("data-tab", "messages");
  await expect(bed.page.getByText(/doesn't stream a browser yet/), "the empty Browser text is not what it opens on").toBeHidden();
});
