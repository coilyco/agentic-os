// COI-4150: the seat header carries no state chip and no token count. The count is in the
// sidebar's Info block and follows the daemon's reading.
import { expect, kindOf, SEATS, test, openSidebar } from "../harness.ts";

test("the header has no state or token chip, and Info shows the count live", async ({ bed }, info) => {
  await bed.openSeat(SEATS.imp);
  const phone = kindOf(info) !== "desktop";
  const chips = bed.page.locator("header .state, header .context, nav .switcher .state");
  await expect(chips, "no chip says working, idle or a token count").toHaveCount(0);
  await expect(bed.page.getByText(/\d+k? tokens/).first(), "the count is not in sight until the sidebar opens").toBeHidden();
  await openSidebar(bed.page);
  const block = bed.page.locator("aside.panel").getByRole("region", { name: `${SEATS.imp.name} info` });
  await expect(block).toContainText("Context");
  await expect(block).toContainText(/\d+k? tokens/);
  await bed.step("info", { compare: false });
  bed.mock.patchSession(SEATS.imp.id, { context: { tokens: 123_456, window: 200_000, source: "claude" } });
  await expect(block, "it follows the reading").toContainText("123k tokens // 62% of 200k");
  bed.mock.patchSession(SEATS.imp.id, { context: undefined });
  await expect(block, "no reading says so, never a bare 0").toContainText("Not read yet");
  expect(phone || (await bed.page.locator("header .role").count()) === 1, "the desktop header keeps the role").toBe(true);
});
