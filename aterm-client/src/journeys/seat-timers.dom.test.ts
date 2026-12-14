// COI-4970: the seat sidebar lists a seat's daemon timers and cancels one after asking.
import { fireEvent } from "@testing-library/dom";
import { afterEach, expect, it } from "vitest";
import { SEATS, startBed, until, within, type Bed } from "./bed.ts";

const click = (element: Element) => fireEvent.click(element);
let bed: Bed;
afterEach(() => bed.stop());

const inAnHour = () => new Date(Date.now() + 3600_000 + 30_000).toISOString();

async function timersBlock(): Promise<HTMLElement> {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  const panel = await bed.seatMenu();
  return until(() => within(panel).queryByRole("region", { name: `${SEATS.imp.name} timers` }), "the Timers block");
}

it("says none, lists what the daemon sends, and cancels only after asking", async () => {
  const block = await timersBlock();
  await until(() => block.textContent?.includes("None pending"), "a seat with no timer to say so");
  bed.mock.patchSession(SEATS.imp.id, { timers: [{ id: "timer-1", due: inAnHour(), note: "merge it if CI is green" }] });
  await until(() => block.textContent?.includes("merge it if CI is green"), "the timer's first line");
  expect(block.textContent).toContain("in 1h");

  click(within(block).getByRole("button", { name: /^Cancel the timer due / }));
  const keep = await until(() => within(block).queryByRole("button", { name: "Keep" }), "the question");
  await until(() => document.activeElement === keep, "Keep to hold focus");
  click(keep);
  expect(block.textContent).toContain("merge it if CI is green");

  click(await until(() => within(block).queryByRole("button", { name: /^Cancel the timer due / }), "Cancel again"));
  click(await until(() => within(block).queryByRole("button", { name: "Cancel timer" }), "the question again"));
  await until(() => block.textContent?.includes("None pending"), "the row to go");
  expect(block.textContent).toContain("Timer cancelled.");
});

it("keeps the row and says why when the daemon refuses", async () => {
  const block = await timersBlock();
  bed.mock.patchSession(SEATS.imp.id, { timers: [{ id: "timer-2", due: inAnHour(), note: "recheck" }], refuse_timer_cancel: "only that seat cancels it" });
  click(await until(() => within(block).queryByRole("button", { name: /^Cancel the timer due / }), "Cancel"));
  click(await until(() => within(block).queryByRole("button", { name: "Cancel timer" }), "the question"));
  await until(() => block.textContent?.includes("Not cancelled. only that seat cancels it"), "the daemon's words");
  expect(block.textContent).toContain("recheck");
});
