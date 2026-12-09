// COI-3238 item 3: a seat's row should say what it is doing, not only idle or working.
import { expect, kindOf, SEATS, test, seatEntry } from "../harness.ts";

test("a row says how long the seat has been in its state", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  // The phone keeps its rows in a sheet. Open it so the rows are on screen.
  if (kindOf(test.info()) === "phone") await bed.page.getByRole("button", { name: /Seats, starting a seat, hosts and settings/ }).click();
  await bed.step("rows");
  const row = seatEntry(bed.page, SEATS.imp.name);
  await expect(row, "the row shows no time in state").toContainText(/\b\d+\s?(s|m|h|sec|min|hr)\b/);
});

test("moving to another seat moves the green line and no row changes height", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  const opener = bed.page.getByRole("button", { name: /Seats, starting a seat, hosts and settings/ });
  const phone = kindOf(test.info()) === "phone";
  if (phone) await opener.click();
  const rows = bed.page.locator(".sidebar .seat");
  const heights = () => rows.evaluateAll((all) => all.map((row) => Math.round(row.getBoundingClientRect().height)));
  const lined = () => rows.evaluateAll((all) => all.filter((row) => / -3px 0px 0px inset/.test(getComputedStyle(row).boxShadow)).map((row) => row.id));
  const before = await heights();
  expect(await lined()).toEqual([`tab-session-${SEATS.imp.id}`]);
  await bed.page.locator('.sidebar .seat[aria-selected="false"]').first().click();
  if (phone) await opener.click();
  await expect(bed.page.locator(`#tab-session-${SEATS.imp.id}`)).toHaveAttribute("aria-selected", "false");
  expect(await lined()).toHaveLength(1);
  expect(await heights()).toEqual(before);
});
