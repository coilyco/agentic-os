// COI-3323 item 6: a phone's seat sheet. Start a seat is on screen, none under the strip.
import { expect, kindOf, SEATS, test, seatEntry } from "../harness.ts";

const opener = /Seats, starting a seat, hosts and settings/;

test.beforeEach(({}, info) => test.skip(kindOf(info) !== "phone", "the sheet is a phone's"));

test("Start a seat is one folded row under the seats, and unfolds to the roles", async ({ bed }) => {
  await bed.openSeat(SEATS.imp);
  await bed.page.getByRole("button", { name: opener }).click();
  const height = bed.page.viewportSize()!.height;
  const row = bed.page.getByRole("button", { name: "Start a seat" });
  const start = await row.boundingBox();
  expect(start && start.y + start.height, "Start a seat is above the fold").toBeLessThan(height);
  await expect(row).toHaveAttribute("aria-expanded", "false");
  await expect(bed.page.locator(".chips"), "no role is listed while it is folded").toHaveCount(0);
  await bed.step("sheet-folded");
  await row.click();
  await expect(row).toHaveAttribute("aria-expanded", "true");
  await expect(bed.page.locator(".chips [role=tab]").first(), "the first role is on screen, the rest one swipe away").toBeInViewport();
  const menu = (await bed.page.locator("#sidebar-menu").boundingBox())!;
  const end = menu.y + menu.height;
  // The strip may sit behind the sheet's foot, never over it.
  const onTop = await bed.page.evaluate(({ x, y }) => !!document.elementFromPoint(x, y)?.closest("#sidebar-menu"), { x: menu.x + 8, y: end - 2 });
  expect(onTop, `the sheet's last row, at ${end}, is under nothing`).toBe(true);
  await expect(seatEntry(bed.page, SEATS.imp.name), "a row says more than idle").toContainText(/\b\d+\s?(s|m|h)\b/);
  await bed.step("sheet");
});

test("many seats scroll inside the sheet and still end at the screen's edge", async ({ bed }) => {
  for (let i = 0; i < 8; i++) {
    bed.mock.addSession({ name: `eng-platform-extra-${i}`, role: "eng-platform", identity: `Extra-Ox-${i}`, seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "claude-idle", quiet_seconds: 30 + i * 400 });
  }
  await bed.openSeat(SEATS.imp);
  await bed.page.getByRole("button", { name: opener }).click();
  const height = bed.page.viewportSize()!.height;
  const menu = await bed.page.locator("#sidebar-menu").boundingBox();
  expect((menu?.y ?? 0) + (menu?.height ?? 0), "a long sheet runs to the bottom edge").toBeGreaterThanOrEqual(height - 1);
  await bed.page.locator("#sidebar-menu").getByRole("button", { name: "Settings" }).scrollIntoViewIfNeeded();
  await bed.page.getByRole("button", { name: "Start a seat" }).click();
  await expect(bed.page.locator("#tab-role-frontend-eng")).toBeAttached();
  await bed.step("many-seats");
});
