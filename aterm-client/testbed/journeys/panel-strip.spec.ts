// COI-3324, then COI-4088: no strip under a phone's composer. The seat sidebar's tabs are
// 44px targets, and it opens on a tab with content.
import { expect, kindOf, openSidebar, SEATS, test } from "../harness.ts";

test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the sheet is the phone layout"));

test("no strip under the composer, and every tab in the sidebar is a 44px target", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  const tabs = bed.page.getByRole("tab", { name: /^(Messages|Views|Browser|Terminal)/ });
  await expect(tabs.first(), "no strip while the sidebar is shut").toBeHidden();
  await openSidebar(bed.page);
  await expect(tabs).toHaveCount(4);
  for (const tab of await tabs.all()) {
    const box = await tab.boundingBox();
    expect(box?.height, `${await tab.textContent()} is shorter than a finger`).toBeGreaterThanOrEqual(44);
    expect(box?.width, `${await tab.textContent()} is narrower than a finger`).toBeGreaterThanOrEqual(44);
  }
  await bed.step("strip");
});

test("a frontend seat with no browser page opens on Messages, not the empty Browser", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  await openSidebar(bed.page);
  await expect(bed.page.getByRole("tab", { name: /^Messages/ })).toHaveAttribute("aria-selected", "true");
  await expect(bed.page.getByRole("tab", { name: /^Browser/ })).toHaveAttribute("aria-selected", "false");
  await expect(bed.page.getByText(/doesn't stream a browser yet/), "the empty Browser text is not what it opens on").toBeHidden();
});
