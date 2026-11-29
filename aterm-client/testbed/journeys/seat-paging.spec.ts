// COI-3946: Ctrl+Tab and Ctrl+Shift+Tab (Cmd+Shift+] and [ on a Mac) page through seats
// in the Seats view's order, wrapping. Shift+Tab stays the terminal's, and drafts stay.
import type { Page } from "@playwright/test";
import { expect, kindOf, SEATS, test, type Bed } from "../harness.ts";

const seats = (page: Page) => page.getByRole("region", { name: "Seats", exact: true });
const composer = (page: Page) => page.getByRole("textbox", { name: /^Message / });
const heading = (page: Page, name: string) => page.getByRole("heading", { level: 1, name, exact: true });

test.beforeEach(({}, info) => test.skip(kindOf(info) !== "desktop", "a hardware keyboard, at desktop width"));

/** The Seats view's order, read off its rows, so the journey never restates it. */
async function order(bed: Bed): Promise<string[]> {
  await bed.page.goto("/");
  await bed.page.getByRole("tab", { name: /this Mac/ }).click();
  await expect(seats(bed.page)).toBeVisible();
  const rows = seats(bed.page).locator(".row .name");
  await expect.poll(() => rows.count(), { message: "enough seats to wrap" }).toBeGreaterThanOrEqual(3);
  return rows.allTextContents();
}

test("pages forward and back in the Seats order, wraps at both ends, and says where it landed", async ({ bed }) => {
  const names = await order(bed);
  const last = names.length - 1;
  await bed.page.keyboard.press("Control+Tab");
  await expect(heading(bed.page, names[0]!), "from Seats, forward opens the first").toBeVisible();
  await expect(bed.page.getByRole("status").filter({ hasText: `${names[0]}, 1 of ${names.length}` })).toHaveCount(1);
  await bed.page.keyboard.press("Control+Tab");
  await expect(heading(bed.page, names[1]!)).toBeVisible();
  await bed.page.keyboard.press("Control+Shift+Tab");
  await bed.page.keyboard.press("Control+Shift+Tab");
  await expect(heading(bed.page, names[last]!), "back from the first wraps to the last").toBeVisible();
  await bed.page.keyboard.press("Meta+Shift+BracketRight");
  await expect(heading(bed.page, names[0]!), "the Mac chord forward wraps to the first").toBeVisible();
  await bed.page.keyboard.press("Meta+Shift+BracketLeft");
  await expect(heading(bed.page, names[last]!)).toBeVisible();
  await bed.step("paged", { compare: false });
  await bed.page.goBack();
  await expect(seats(bed.page), "every page was one entry, so Back is Seats").toBeVisible();
});

test("from a focused terminal it pages, and Shift+Tab still goes to the seat", async ({ bed }) => {
  const names = await order(bed);
  await bed.page.keyboard.press("Control+Tab");
  await expect(heading(bed.page, names[0]!)).toBeVisible();
  const first = Object.values(SEATS).find((seat) => seat.name === names[0])!;
  await bed.page.locator(".xterm").first().click();
  await expect(bed.page.locator(".xterm-helper-textarea").first()).toBeFocused();
  await bed.page.keyboard.press("Shift+Tab");
  await expect.poll(() => bed.mock.typed(first.id).join(""), { message: "the seat got Shift+Tab" }).toContain("\x1b[Z");
  await expect(heading(bed.page, names[0]!), "Shift+Tab did not page").toBeVisible();
  await bed.page.keyboard.press("Control+Tab");
  await expect(heading(bed.page, names[1]!)).toBeVisible();
  expect(bed.mock.typed(first.id).join(""), "Ctrl+Tab never reached the seat").not.toContain("\t");
});

test("a draft stays with its seat across a page away and back", async ({ bed }) => {
  const names = await order(bed);
  await bed.page.keyboard.press("Control+Tab");
  await expect(heading(bed.page, names[0]!)).toBeVisible();
  await composer(bed.page).fill("half a thought");
  await bed.page.keyboard.press("Control+Tab");
  await expect(heading(bed.page, names[1]!)).toBeVisible();
  await expect(composer(bed.page), "the next seat starts empty").toHaveValue("");
  await bed.page.keyboard.press("Control+Shift+Tab");
  await expect(heading(bed.page, names[0]!)).toBeVisible();
  await expect(composer(bed.page), "the draft came back").toHaveValue("half a thought");
});
