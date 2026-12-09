// COI-3614: reopening a seat draws what its terminal held at once and asks the host only
// for what came after, by offset. The mock counts its stream, and sends nothing for it.
import { afterEach, expect, it } from "vitest";
import { screenText, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it("shows the screen a reopened seat held though the host sent nothing, and names its offset", async () => {
  bed = await startBed({ offsets: true });
  await bed.openSeat(SEATS.imp);
  await until(() => screenText().includes("Churning"), "the first seat's screen");
  await bed.switchSeat(SEATS.beetle);
  await until(() => screenText().includes("The gate is green"), "the second seat's screen");
  const before = bed.mock.attachCalls.length;
  await bed.switchSeat(SEATS.imp);
  await until(() => screenText().includes("Churning"), "the screen drawn from what the client held");
  const again = bed.mock.attachCalls.slice(before).filter((call) => call.session === SEATS.imp.id && call.replay);
  expect(again.length, "the seat was attached again").toBeGreaterThan(0);
  expect(again[0]!.offset, "and the host was told where to go on from").toBeGreaterThan(0);
  const first = bed.mock.attachCalls.find((call) => call.session === SEATS.imp.id && call.replay);
  expect(first, "the first open asked for the whole screen").not.toHaveProperty("offset");
});
