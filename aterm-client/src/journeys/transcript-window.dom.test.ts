// COI-3648: the open seat holds a bounded window, not every item it has ever read. jsdom
// lays out no heights, so a feed never reads as full and reads back by itself until the
// window is held. What a scroll does, and the feed staying pinned, are dropped.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const HOLD = 400;
const item = (n: number) => ({ id: `r${n}`, kind: "reply", text: `Item number ${n}.`, complete: true });
const run = (from: number, count: number) => Array.from({ length: count }, (_, at) => item(from + at));

const feed = () => document.querySelector<HTMLElement>(".transcript .feed");
const rows = () => document.querySelectorAll(".transcript .feed > :is(.turn, .step, .note)").length;
const holds = (text: string) => until(() => feed()?.textContent?.includes(text), `the feed to hold ${text}`, 10_000);
const jump = () => screen.queryByRole("button", { name: /Jump to latest/ });

async function openVerbose() {
  await bed.openSeat(SEATS.imp);
  await bed.pickView("Focus");
  await bed.pickView("Verbose");
  await until(feed, "the feed");
}

it("reading far back holds the window and no more, and Jump to latest comes back to the newest", async () => {
  bed = await startBed({ transcript: true });
  bed.mock.setTranscript(imp, run(1, 700));
  await openVerbose();
  const button = await until(jump, "the way back to the newest rows", 15_000);
  expect(rows(), "reading back holds the window and no more").toBeLessThanOrEqual(HOLD);
  expect(feed()!.textContent, "the newest rows are gone, so the way back is offered").not.toContain("Item number 700.");
  fireEvent.click(button);
  await holds("Item number 700.");
}, 60_000);

it("a seat watched through hundreds of arrivals holds the window", async () => {
  bed = await startBed({ transcript: true });
  bed.mock.setTranscript(imp, run(1, 50));
  await openVerbose();
  let next = 51;
  for (let batch = 0; batch < 3; batch++) {
    bed.mock.appendTranscript(imp, run(next, 100));
    next += 100;
    await holds(`Item number ${next - 1}.`);
  }
  // The next 300 push the feed past the window, which then trims and offers the way back.
  bed.mock.appendTranscript(imp, run(next, 300));
  await until(jump, "the way back once the window is full", 15_000);
  expect(rows(), "600 items arrived, the window held").toBeLessThanOrEqual(HOLD);
}, 60_000);
