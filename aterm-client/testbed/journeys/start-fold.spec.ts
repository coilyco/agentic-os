// COI-4154: with a seat open, Start a seat is one folded row. Other pages keep the list.
import { expect, kindOf, SEATS, test } from "../harness.ts";

const opener = /Seats, starting a seat, hosts and settings/;

test("a seat open: Running, then one folded Start a seat row that unfolds in place", async ({ bed }, info) => {
  const phone = kindOf(info) === "phone";
  await bed.openSeat(SEATS.imp);
  if (phone) await bed.page.getByRole("button", { name: opener }).click();
  const row = bed.page.getByRole("button", { name: "Start a seat" });
  await expect(row, "one row, folded").toHaveAttribute("aria-expanded", "false");
  await expect(bed.page.locator('[id^="tab-role-"]'), "no role is listed while folded").toHaveCount(0);
  await expect(bed.page.getByRole("heading", { name: /^Running/ })).toBeVisible();
  await bed.step("folded");
  await row.click();
  await expect(row).toHaveAttribute("aria-expanded", "true");
  await expect(bed.page.locator("#tab-role-frontend-eng"), "the roles list in place").toBeVisible();
  await bed.step("unfolded");
  await row.click();
  await expect(bed.page.locator('[id^="tab-role-"]')).toHaveCount(0);
});

test("the row is reachable and works from the keyboard", async ({ bed }, info) => {
  if (kindOf(info) === "phone") test.skip(true, "a phone reaches it through its sheet, covered above");
  await bed.openSeat(SEATS.imp);
  const row = bed.page.getByRole("button", { name: "Start a seat" });
  await row.focus();
  await bed.page.keyboard.press("Enter");
  await expect(row).toHaveAttribute("aria-expanded", "true");
  await expect(row, "focus stays on the row").toBeFocused();
  await bed.page.keyboard.press("Space");
  await expect(row).toHaveAttribute("aria-expanded", "false");
});

test("a role picked from the unfolded list shows its panel, and a different seat folds it again", async ({ bed }, info) => {
  const phone = kindOf(info) === "phone";
  await bed.openSeat(SEATS.imp);
  if (phone) await bed.page.getByRole("button", { name: opener }).click();
  await bed.page.getByRole("button", { name: "Start a seat" }).click();
  await bed.page.locator("#tab-role-frontend-eng").click();
  await expect(bed.page.getByRole("group", { name: "Launch on a harness" })).toBeVisible();
  await bed.switchSeat(SEATS.beetle);
  if (phone) await bed.page.getByRole("button", { name: opener }).click();
  await expect(bed.page.getByRole("button", { name: "Start a seat" })).toHaveAttribute("aria-expanded", "false");
});

test("no seat open: the full list, with no fold", async ({ bed }, info) => {
  await bed.page.goto("/");
  await bed.page.getByRole("tab", { name: /this Mac/ }).click();
  if (kindOf(info) === "phone") await expect(bed.page.locator("#tab-role-frontend-eng")).toBeAttached();
  else await expect(bed.page.locator("#tab-role-frontend-eng")).toBeVisible();
  await expect(bed.page.getByRole("button", { name: "Start a seat" }), "no fold toggle without a seat").toHaveCount(0);
  await bed.step("home-full-list");
});
