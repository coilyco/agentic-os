// COI-3346: anyone can pin a seat. Pinned seats lead the list, the pin outlives a reload,
// and a role the roster marks pinned by default starts that way until a person unpins it.
import type { Page } from "@playwright/test";
import { expect, kindOf, listedSeats, SEATS, test } from "../harness.ts";

const order = (page: Page) => listedSeats(page);
const openList = async (page: Page, phone: boolean) => {
  if (phone) await page.getByRole("button", { name: /Seats, starting a seat, hosts and settings/ }).click();
};
// A reload rests on the seat overview, so the list is already on screen.
const reload = async (page: Page) => {
  await page.reload();
  await expect(page.getByRole("heading", { name: "Seats", level: 1 })).toBeVisible();
};
const first = (page: Page) => order(page).then((ids) => ids[0]);
// A seat pins from inside itself: the desktop header, or the phone's seat menu.
const ownPin = async (page: Page, phone: boolean) => {
  await openList(page, phone);
  return phone ? page.locator("#sidebar-menu .pin-seat") : page.locator("header").getByRole("button", { name: "Pin to the top" });
};

test.describe("pin a seat", () => {
  test("a pinned seat leads the list and the pin survives a reload", async ({ bed }, info) => {
    const phone = kindOf(info) === "phone";
    await bed.openSeat(SEATS.griffin);
    const pin = await ownPin(bed.page, phone);
    expect(await first(bed.page), "roster order before any pin").toBe(SEATS.beetle.id);
    await expect(pin).toHaveAttribute("aria-pressed", "false");
    await pin.click();
    await expect(pin).toHaveAttribute("aria-pressed", "true");
    await expect.poll(() => first(bed.page)).toBe(SEATS.griffin.id);
    await expect(bed.page.getByRole("tab", { name: /Griffin-Goose, .*pinned/ }), "the row says it is pinned").toHaveCount(1);
    await bed.step("pinned", { compare: false });
    await reload(bed.page);
    await expect.poll(() => first(bed.page)).toBe(SEATS.griffin.id);
  });

  test("a row carries no Pin or Close, and the seat's own pin toggles", async ({ bed }, info) => {
    const phone = kindOf(info) === "phone";
    await bed.openSeat(SEATS.imp);
    const own = await ownPin(bed.page, phone);
    const rows = bed.page.locator(".seat-row");
    await expect(rows.first()).toBeVisible();
    await expect(rows.getByRole("button", { name: "Pin to the top" })).toHaveCount(0);
    await expect(rows.getByRole("button", { name: /^Close / })).toHaveCount(0);
    await own.click();
    await expect(own).toHaveAttribute("aria-pressed", "true");
    await expect.poll(() => first(bed.page)).toBe(SEATS.imp.id);
    await own.click();
    await expect(own).toHaveAttribute("aria-pressed", "false");
    await expect.poll(() => first(bed.page)).toBe(SEATS.beetle.id);
  });
});

// COI-3562: the harness tag gives way before the name.
test("a long seat name shows whole in its row", async ({ bed }, info) => {
  const phone = kindOf(info) === "phone";
  await bed.openSeat(SEATS.imp);
  await openList(bed.page, phone);
  for (const identity of ["Imp-Dragonfly", "Griffin-Goose"]) {
    const name = bed.page.locator(".seat-row").filter({ hasText: identity }).locator(".name").first();
    await expect(name).toHaveText(identity);
    const cut = await name.evaluate((el) => el.scrollWidth > el.clientWidth);
    expect(cut, `${identity} is cut with an ellipsis`).toBe(false);
  }
});

test.describe("pinned by default", () => {
  test.use({ mockOptions: { pinnedRoles: ["prod-director"] } });

  test("a role with the attribute starts pinned, and unpinning it sticks", async ({ bed }, info) => {
    const phone = kindOf(info) === "phone";
    await bed.openSeat(SEATS.griffin);
    const pin = await ownPin(bed.page, phone);
    expect(await first(bed.page), "the coordinator is pinned with no tap").toBe(SEATS.griffin.id);
    await expect(pin).toHaveAttribute("aria-pressed", "true");
    await pin.click();
    await expect.poll(() => first(bed.page)).toBe(SEATS.beetle.id);
    await reload(bed.page);
    await expect.poll(() => first(bed.page), "unpinned stays unpinned after a reload").toBe(SEATS.beetle.id);
  });
});
