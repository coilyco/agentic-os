// COI-4039: the seat header names the seat and little else. View, Find and Reload
// live in the side panel's Seat tab, a gear that keeps the strip unfolded.
import { expect, kindOf, SEATS, test } from "../harness.ts";

test.beforeEach(({}, info) => test.skip(kindOf(info) !== "desktop", "the header beside a desktop side panel"));

test("the header shows no state, and the Seat tab holds View, Find and Reload", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  const header = bed.page.locator("header").first();
  await expect(header.locator(".state"), "no idle or working pill on the seat being looked at").toHaveCount(0);
  await expect(header.locator("svg.origin"), "no origin box").toHaveCount(0);
  for (const name of [/^Find/, /^View: /, /^Reload connectors/]) await expect(header.getByRole("button", { name }), `no ${name} in the header`).toHaveCount(0);

  await bed.page.locator("#side-toggle").click();
  await expect(bed.page.locator("#side-switch"), "five tabs fit the strip unfolded").toHaveCount(0);
  const gear = bed.page.getByRole("tab", { name: "Seat settings" });
  await expect(gear, "the Seat tab reads as its name, not as a gear").toBeVisible();
  await gear.click();
  const panel = bed.page.locator("#side-panel");
  await expect(panel.getByRole("radiogroup", { name: "View" }).getByRole("radio")).toHaveCount(5);
  await expect(panel.getByRole("radio", { checked: true }), "the view on screen is the checked one").toHaveAccessibleName(/^Raw unwrapped/);
  await bed.step("seat-tab");
  await panel.getByRole("button", { name: /^Find in output/ }).click();
  await expect(bed.page.getByRole("textbox", { name: "Find in output" }), "the same find bar the key opens").toBeFocused();
});
