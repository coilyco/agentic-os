// COI-4150: the seat header carries no state chip and no token count. The count is in the
// sidebar's Info block and follows the daemon's reading.
import { afterEach, expect, it } from "vitest";
import { pause, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it("has no state or token chip in the header, and Info shows the count live", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  expect(document.querySelectorAll("header .state, header .context, nav .switcher .state"), "a chip says working, idle or a token count").toHaveLength(0);
  const panel = await bed.seatMenu();
  const block = await until(() => within(panel).queryByRole("region", { name: `${SEATS.imp.name} info` }), "the Info block");
  expect(block.textContent).toContain("Context");
  expect(block.textContent).toMatch(/\d+k? tokens/);
  bed.mock.patchSession(SEATS.imp.id, { context: { tokens: 123_456, window: 200_000, source: "claude" } });
  await until(() => block.textContent?.includes("123k tokens // 62% of 200k"), "the reading to follow");
  bed.mock.patchSession(SEATS.imp.id, { context: undefined });
  await until(() => block.textContent?.includes("Not read yet"), "no reading to say so, never a bare 0");
  void screen; void pause;
});
