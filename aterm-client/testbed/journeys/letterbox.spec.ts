// COI-4197: a PTY smaller than its box shows its edge, and a look says focus.
// The mock sizes each socket alone, so the journey holds the PTY's size.
import { expect, kindOf, leaveSidebar, pickView, SEATS, test } from "../harness.ts";
import { sceneFor } from "../scenes.ts";

test.use({ mockOptions: { transcript: true } });

const terminal = (page: Parameters<typeof pickView>[0]) => page.getByRole("region", { name: /^Terminal for / });

const open = async (bed: Parameters<Parameters<typeof test>[2]>[0]["bed"]) => {
  await bed.openSeat(SEATS.imp);
  if (kindOf(test.info()) === "desktop") {
    await pickView(bed.page, "Raw unwrapped");
    await leaveSidebar(bed.page);
  }
  bed.mock.setScene(SEATS.imp.id, sceneFor("claude-fresh", {} as never));
  await expect(bed.screen()).toContainText("Hello. What should I work on?");
};

test("a PTY the size of its box is not letterboxed", async ({ bed }) => {
  await open(bed);
  await expect(terminal(bed.page)).not.toHaveClass(/boxed/);
  await expect(bed.page.getByRole("note").filter({ hasText: "Sized for another screen" })).toHaveCount(0);
});

test("a PTY smaller than the box stays solid at its size, the rest is empty, and it says why", async ({ bed }) => {
  await open(bed);
  const box = bed.mock.boxOf(SEATS.imp.id)!;
  bed.mock.holdBox(SEATS.imp.id, { rows: Math.max(8, Math.floor(box.rows / 2)), cols: Math.max(16, Math.floor(box.cols / 2)) });
  await expect(terminal(bed.page), "no edge shows where the PTY ends").toHaveClass(/boxed/);
  await expect(bed.page.getByRole("note").filter({ hasText: "Sized for another screen. Typing here takes it back." })).toBeVisible();
  await bed.step("held-smaller");
  bed.mock.holdBox(SEATS.imp.id, null);
  await expect(terminal(bed.page), "the edge stayed after the box was the PTY's again").not.toHaveClass(/boxed/);
  await expect(bed.page.getByRole("note").filter({ hasText: "Sized for another screen" })).toHaveCount(0);
});

test("focus goes when a person comes back to the seat, not when it attaches or resizes", async ({ bed }) => {
  await open(bed);
  await bed.page.waitForTimeout(1000);
  expect(bed.mock.focused, "attach said focus").toEqual([]);
  bed.mock.holdBox(SEATS.imp.id, { rows: 20, cols: 60 });
  await bed.page.setViewportSize({ width: bed.page.viewportSize()!.width, height: bed.page.viewportSize()!.height - 80 });
  await bed.page.waitForTimeout(800);
  expect(bed.mock.focused, "a resize said focus").toEqual([]);
  await bed.page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect.poll(() => bed.mock.focused).toEqual([SEATS.imp.id]);
  await bed.page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await bed.page.waitForTimeout(300);
  expect(bed.mock.focused, "two focus events in one moment said it twice").toEqual([SEATS.imp.id]);
  await bed.page.waitForTimeout(700);
  await bed.page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await expect.poll(() => bed.mock.focused.length, { message: "a later look was not said" }).toBe(2);
});

test("focusing the terminal says focus", async ({ bed }) => {
  await open(bed);
  await terminal(bed.page).click();
  await expect.poll(() => bed.mock.focused).toContain(SEATS.imp.id);
});

test("a locked client says nothing, since its person cannot type", async ({ bed }) => {
  await open(bed);
  bed.mock.lockAll();
  await expect(bed.page.getByText(/Read only/i).first()).toBeVisible();
  await bed.page.evaluate(() => window.dispatchEvent(new Event("focus")));
  await bed.page.waitForTimeout(800);
  expect(bed.mock.focused).toEqual([]);
});
