// COI-3681: while the open seat works, the composer shows the sidebar's spinner, from the
// same state value and stays typable. One burst drives both, and quiet clears both.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, pause, SEATS, startBed, typeInto, until, type Bed } from "./bed.ts";

let bed: Bed;
let pump: ReturnType<typeof setInterval> | undefined;
afterEach(async () => {
  clearInterval(pump);
  await bed.stop();
});

const ring = () => document.querySelector('.field[data-working="true"]');
const row = () => document.querySelector(`[id="tab-session-${SEATS.imp.id}"]`);
const spinning = async () => {
  await bed.openList();
  const working = (await until(row, "the seat's row")).getAttribute("data-activity") === "working";
  return working;
};

it.each(["desktop", "phone"] as const)("shows working in the composer and the sidebar row together, and clears both, on a %s", async (device) => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  // The worst state first: a quiet seat shows no ring in either place.
  expect(ring(), "an idle seat's field shows a ring").toBeNull();
  expect(composer().getAttribute("aria-describedby") ?? "").not.toMatch(/composer-working/);

  // Working is recent output, so keep it coming while the screen is read.
  pump = setInterval(() => bed.mock.push({ type: "output", session: SEATS.imp.id, data: btoa(".") }), 300);
  await until(ring, "the ring round the field while the seat is busy");
  expect(composer().disabled || composer().readOnly, "the field was locked while the seat is busy").toBe(false);
  expect(composer().getAttribute("aria-describedby")).toBe("composer-working");
  expect(document.querySelector("#composer-working")?.textContent).toMatch(/is working\. You can still type\./);
  typeInto(composer(), "queued while you work");
  expect(composer().value).toBe("queued while you work");
  expect(await spinning(), "the sidebar row is not working while the composer is").toBe(true);

  // Quiet clears the field's ring and the row's spinner on the same push.
  clearInterval(pump);
  await until(() => !ring(), "the ring to clear", 9000);
  await pause(100);
  expect(await spinning(), "the row still spins after the composer cleared").toBe(false);
});
