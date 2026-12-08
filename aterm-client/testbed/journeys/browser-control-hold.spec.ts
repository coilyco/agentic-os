// COI-4097: a person who takes control of a seat's browser keeps it until they hand it
// back, and a click on a page the seat is driving visibly takes control, never silently.
import { expect, SEATS, test, type Bed, openSideTab } from "../harness.ts";

const JPEG = "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAoHBwgHBgoICAgLCgoLDhgQDg0NDh0VFhEYIx8lJCIfIiEmKzcvJik0KSEiMEExNDk7Pj4+JS5ESUM8SDc9Pjv/2wBDAQoLCw4NDhwQEBw7KCIoOzs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozs7Ozv/wAARCAAEAAQDASIAAhEBAxEB/8QAFQABAQAAAAAAAAAAAAAAAAAAAAf/xAAUEAEAAAAAAAAAAAAAAAAAAAAA/8QAFAEBAAAAAAAAAAAAAAAAAAAAAv/EABQRAQAAAAAAAAAAAAAAAAAAAAD/2gAMAwEAAhEDEQA/AK0ABP/Z";
const metadata = { offset_top: 0, page_scale_factor: 1, device_width: 390, device_height: 844, scroll_offset_x: 0, scroll_offset_y: 0, timestamp: 0 };

/** The seat's Browser tab on a page the seat is driving, one frame drawn. */
async function openPage(bed: Bed) {
  bed.mock.loadPage(SEATS.beetle.id, { url: "https://example.com/", title: "Example Domain" });
  await bed.openSeat(SEATS.beetle);
  await openSideTab(bed.page, "Browser");
  await expect.poll(() => bed.mock.browserCalls.some((call) => call.type === "browser_watch" && call.session === SEATS.beetle.id)).toBe(true);
  bed.mock.push({ type: "browser_frame", session: SEATS.beetle.id, data: JPEG, metadata, seq: 1 });
  const pane = bed.page.getByRole("application", { name: /Example Domain/ });
  await expect(pane.locator("img")).toBeAttached();
  return pane;
}

const handedBack = (bed: Bed) => bed.mock.browserCalls.filter((call) => (call.type === "browser_control" && call.take === false) || call.type === "browser_unwatch");

test("control taken stays taken for a minute while the seat keeps working", async ({ bed }) => {
  await bed.page.clock.install();
  await openPage(bed);
  await bed.page.getByRole("button", { name: "Take control" }).click();
  const bar = bed.page.getByRole("status").filter({ hasText: "You have control." });
  await expect(bar).toHaveCount(1);

  // Every 2s: the seat's line moves, its agent reaches for the page, a frame lands.
  let landed = 0;
  for (let tick = 1; tick <= 30; tick++) {
    bed.mock.patchSession(SEATS.beetle.id, { state: "busy", activity: `step ${tick}` });
    if (bed.mock.agentActs(SEATS.beetle.id, { url: `https://example.com/${tick}`, title: "Example Domain" })) landed++;
    bed.mock.push({ type: "browser_frame", session: SEATS.beetle.id, data: JPEG, metadata, seq: 1 + tick });
    await bed.page.clock.runFor(2000);
    await bed.page.waitForTimeout(10);
  }

  await expect(bar, "still held after 60 seconds").toHaveCount(1);
  expect(landed, "the agent's actions were refused, not landed").toBe(0);
  expect(handedBack(bed), "no hand back was sent by the page").toEqual([]);
  await expect(bed.page.getByRole("button", { name: /^Hand back to/ })).toBeVisible();
  await bed.step("held-60s", { compare: false });

  // Handing back is the person's act, and then the agent's action lands.
  await bed.page.getByRole("button", { name: /^Hand back to/ }).click();
  await expect(bed.page.getByRole("status").filter({ hasText: /is driving\./ })).toHaveCount(1);
  expect(bed.mock.agentActs(SEATS.beetle.id, { url: "https://example.com/after", title: "After" })).toBe(true);
});

test("a click on a page the seat is driving takes control, and the bar says so", async ({ bed }) => {
  const pane = await openPage(bed);
  await expect(bed.page.getByRole("status").filter({ hasText: /is driving\./ })).toHaveCount(1);
  await pane.click({ position: { x: 100, y: 100 } });
  await expect.poll(() => bed.mock.browserCalls.some((call) => call.type === "browser_control" && call.take === true)).toBe(true);
  await expect(bed.page.getByRole("status").filter({ hasText: "You have control." })).toHaveCount(1);
  await bed.step("click-takes-control", { compare: false });
});
