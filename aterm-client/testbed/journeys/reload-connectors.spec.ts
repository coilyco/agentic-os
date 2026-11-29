// COI-3787: an idle seat offers Reload connectors in its Seat tab, asks once,
// and says what the daemon answered, with no terminal on the path.
import { expect, kindOf, SEATS, test, type Bed } from "../harness.ts";

test.beforeEach(({}, info) => test.skip(kindOf(info) === "landscape", "the Seat tab beside the seat or as the sheet"));

/** The Seat tab: beside the seat on a desktop, the raised sheet on a phone. */
async function seatTab(bed: Bed) {
  const toggle = bed.page.locator("#side-toggle");
  if ((await toggle.isVisible()) && (await toggle.getAttribute("aria-expanded")) !== "true") await toggle.click();
  const tab = bed.page.locator("#side-tab-seat");
  if (await tab.isVisible()) await tab.click();
  else {
    await bed.page.locator("#side-switch").click();
    await bed.page.locator("#side-item-seat").click();
  }
  return bed.page.locator("#side-panel");
}

test("Reload connectors asks first, reloads the seat by its ref, and says it is back", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  const header = bed.page.locator("header");
  await expect(header.getByRole("button", { name: /^Reload connectors/ }), "the header carries no reload").toHaveCount(0);
  const panel = await seatTab(bed);
  const reload = panel.getByRole("button", { name: `Reload connectors for ${SEATS.imp.name}` });
  await expect(reload, "a seat the daemon has not read idle offers no reload").toHaveCount(0);
  await expect(panel.getByText(`Reload connectors shows here when ${SEATS.imp.name} is idle.`), "and says when it will").toBeVisible();
  bed.mock.patchSession(SEATS.imp.id, { tui: "idle", ref: "imp00001" });
  await expect(reload).toBeVisible();
  await reload.click();
  await expect(panel.getByRole("group", { name: `Reload ${SEATS.imp.name}?` })).toBeVisible();
  await bed.step("ask", { compare: false });
  await panel.getByRole("button", { name: "Reload", exact: true }).click();
  await expect.poll(() => bed.mock.reloads).toEqual([`${SEATS.imp.id}@imp00001`]);
  await expect(panel.getByRole("status")).toHaveText(`${SEATS.imp.id} is back on its conversation and idle.`);
  await bed.step("reloaded", { compare: false });
});
