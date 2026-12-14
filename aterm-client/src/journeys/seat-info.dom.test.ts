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

it("Info shows the permission mode, model and effort, and follows a change (COI-4117)", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  const panel = await bed.seatMenu();
  const block = await until(() => within(panel).queryByRole("region", { name: `${SEATS.imp.name} info` }), "the Info block");
  await until(() => block.textContent?.includes("unknown"), "a seat the daemon read nothing for to say unknown");
  bed.mock.patchSession(SEATS.imp.id, { harness: { mode: "bypassPermissions", model: "Opus 5.5", effort: "high" } });
  await until(() => block.textContent?.includes("bypassPermissions") && block.textContent.includes("Opus 5.5") && block.textContent.includes("high"), "the three settings");
  bed.mock.patchSession(SEATS.imp.id, { harness: { mode: "plan", model: "claude-sonnet-5-5" } });
  await until(() => block.textContent?.includes("claude-sonnet-5-5"), "the model to follow");
  expect(block.textContent).toContain("plan");
  expect(block.textContent).toContain("unknown");
});
