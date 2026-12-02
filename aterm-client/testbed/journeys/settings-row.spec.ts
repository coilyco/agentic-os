// COI-4153: the seat sidebar's action buttons share the row in equal columns, with
// their outer edges on Send feedback's, with four buttons and with five (COI-3742).
import type { Page } from "@playwright/test";
import { expect, kindOf, SEATS, test, openSidebar } from "../harness.ts";

interface Cell {
  left: number;
  right: number;
  top: number;
  clipped: boolean;
}

const actions = (page: Page) =>
  page.evaluate(() => {
    const settings = document.querySelector("aside.panel .settings")!;
    const edge = (element: Element) => element.getBoundingClientRect();
    const feedback = edge(settings.querySelector(".feedback .entry")!);
    const cells = [...settings.querySelectorAll<HTMLElement>(".actions > button")].map((cell) => {
      const box = edge(cell);
      return { left: Math.round(box.left), right: Math.round(box.right), top: Math.round(box.top), clipped: cell.scrollWidth > cell.clientWidth + 1 };
    });
    return { feedback: { left: Math.round(feedback.left), right: Math.round(feedback.right) }, cells };
  });

/** Each row runs from Send feedback's left edge to its right edge, in equal columns. */
function expectEvenGrid(grid: { feedback: { left: number; right: number }; cells: Cell[] }, count: number) {
  expect(grid.cells, "every action button shows").toHaveLength(count);
  const rows = new Map<number, Cell[]>();
  for (const cell of grid.cells) rows.set(cell.top, [...(rows.get(cell.top) ?? []), cell]);
  for (const row of rows.values()) {
    const sorted = [...row].sort((a, b) => a.left - b.left);
    expect(sorted.at(0)!.left, "the row starts where Send feedback does").toBe(grid.feedback.left);
    expect(sorted.at(-1)!.right, "the row ends where Send feedback does").toBe(grid.feedback.right);
    const widths = sorted.map((cell) => cell.right - cell.left);
    expect(Math.max(...widths) - Math.min(...widths), "equal columns in a row").toBeLessThanOrEqual(1);
  }
  expect(rows.size, "an even grid, the odd last button spanning").toBeLessThanOrEqual(3);
  expect(grid.cells.some((cell) => cell.clipped), "no label is cut").toBe(false);
}

test("the action buttons share the row and line up with Send feedback, with four and with five", async ({ bed }, info) => {
  await bed.openSeat(SEATS.imp);
  await openSidebar(bed.page);
  expectEvenGrid(await actions(bed.page), 4);
  await bed.step("four-buttons", { compare: false });
  bed.mock.patchSession(SEATS.imp.id, { tui: "idle", ref: "imp00001" });
  await expect(bed.page.locator("aside.panel .settings").getByRole("button", { name: `Reload connectors for ${SEATS.imp.name}` })).toBeVisible();
  expectEvenGrid(await actions(bed.page), 5);
  await bed.step("five-buttons", { compare: false });
  // The reload question is a sentence and two buttons, and it takes the row whole.
  const settings = bed.page.locator("aside.panel .settings");
  await settings.getByRole("button", { name: `Reload connectors for ${SEATS.imp.name}` }).click();
  const ask = await settings.getByRole("group", { name: `Reload ${SEATS.imp.name}?` }).evaluate((node) => ({ left: Math.round(node.getBoundingClientRect().left), right: Math.round(node.getBoundingClientRect().right) }));
  const grid = await actions(bed.page);
  expect(ask, "the question spans the row").toEqual(grid.feedback);
  expectEvenGrid(grid, 4);
  await bed.step("reload-asked", { compare: false });
  await settings.getByRole("button", { name: "Keep" }).click();
  // A panel dragged wide has room for a label each: one row of five equal columns.
  if (kindOf(info) === "desktop") {
    await bed.page.getByRole("separator", { name: "Resize the side panel" }).focus();
    await bed.page.keyboard.press("Home");
    const wide = await actions(bed.page);
    expectEvenGrid(wide, 5);
    expect(new Set(wide.cells.map((cell) => cell.top)).size, "one row").toBe(1);
    await bed.step("four-in-a-row", { compare: false });
  }
});
