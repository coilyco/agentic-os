// COI-4376: a seat that has printed nothing says one whole sentence, with or without a
// name and a harness to put in it.
import { afterEach, expect, it, vi } from "vitest";
import { pause, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

const BARE = { name: "frontend-eng-bare", role: "frontend-eng", identity: "", seat: "", ready: false, bracketed_paste: true, kai_drafting: false, pending: 0, scene: "blank" };
const waiting = () => [...document.querySelectorAll(".screen [role=status]")].map((el) => el.textContent?.trim() ?? "").filter(Boolean);

async function advance(ms: number): Promise<void> {
  for (let spent = 0; spent < ms; spent += 500) {
    await vi.advanceTimersByTimeAsync(500);
    await pause(10);
  }
}

it("shows one whole waiting message at a time for a starting seat with no name or harness", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
  bed = await startBed();
  bed.mock.addSession(BARE as never);
  await bed.openSeat({ name: BARE.name, id: BARE.name } as never);
  const first = [`Starting ${BARE.name}. Its first screen shows here as soon as it has opened.`];
  await until(() => waiting().length > 0, "the waiting message");
  expect(waiting()).toEqual(first);

  // The first ask for the screen again: the same one message stands.
  await advance(3000);
  await until(() => bed.mock.attachCalls.filter((call) => call.session === BARE.name && call.replay).length > 1, "a second ask");
  expect(waiting()).toEqual(first);

  // The asks are spent, so the way to ask again takes its place.
  await advance(16_000);
  await until(() => waiting()[0]?.startsWith("This seat's screen has not arrived."), "the way to ask again");
  expect(waiting()).toEqual(["This seat's screen has not arrived. Select the seat again to ask once more."]);
});
