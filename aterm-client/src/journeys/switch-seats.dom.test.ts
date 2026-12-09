// Journey: move between seats and see each one's own screen, never the last one's.
import { afterEach, expect, it } from "vitest";
import { screen, screenText, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it("switches seats", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  await until(() => screenText().includes("Churning"), "the first screen");
  await bed.switchSeat(SEATS.beetle);
  await until(() => screen.queryByRole("heading", { name: SEATS.beetle.name, level: 1 }), "the second seat's name");
  await until(() => screenText().includes("The gate is green"), "the second screen");
  expect(screenText()).not.toContain("Churning");
  await bed.switchSeat(SEATS.imp);
  await until(() => screenText().includes("Churning"), "the first screen again");
});
