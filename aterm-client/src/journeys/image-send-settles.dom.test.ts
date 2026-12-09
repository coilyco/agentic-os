// COI-3964: a picture the seat took settles its pending entry, with no "Not in the
// transcript yet" warning. The prompts are the shape a real claude transcript holds.
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { attachImage, composer, pause, pressSend, screen, SEATS, startBed, typeInto, until, type Bed } from "./bed.ts";

let bed: Bed;
beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
});
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

const imp = SEATS.imp.id;
const sendingRow = () => document.querySelector<HTMLElement>('[data-row^="sending-"]');

/** Moves fake time on, letting the mock's replies arrive in real time between steps. */
async function advance(ms: number): Promise<void> {
  for (let left = ms; left > 0; left -= 1000) {
    await vi.advanceTimersByTimeAsync(Math.min(left, 1000));
    await pause(15);
  }
}

async function send(words: string): Promise<string> {
  bed = await startBed({ images: true, transcript: true });
  bed.mock.setTranscript(imp, [{ id: "p1", kind: "prompt", text: "an earlier message", at: "2026-11-10T21:00:00Z" }]);
  await bed.openSeat(SEATS.imp);
  await bed.pickView("Focus");
  await until(() => document.querySelector(".transcript")?.textContent?.includes("an earlier message"), "the transcript");
  await attachImage("shot.png");
  await until(() => screen.queryByRole("button", { name: "Remove image 1" }), "the chip");
  if (words) typeInto(composer(), words);
  await pressSend();
  await until(sendingRow, "the pending row");
  await until(() => bed.mock.uploads.length === 1, "the upload");
  return `/tmp/aterm/images/${imp}-1/upload-1.png`;
}

/** The harness writes the prompt, then the clock runs past the unsent timeout. */
async function settles(id: string, text: string): Promise<void> {
  bed.mock.appendTranscript(imp, [{ id, kind: "prompt", text, at: new Date().toISOString() }]);
  await until(() => !sendingRow(), "the pending entry to go once the seat took it", 6000);
  await until(() => document.querySelector(`[data-row="${id}"]`), "the real entry");
  await advance(31_000);
  expect(screen.queryByText("Not in the transcript yet")).toBeNull();
}

it("settles a picture sent with no words on claude's marker and path", async () => {
  const path = await send("");
  await settles("p2", `[Image #6][Attached image: ${path}]`);
});

it("settles a picture sent with words on claude's marker, path and words", async () => {
  const path = await send("what is this icon");
  await settles("p3", `[Image #1][Attached image: ${path}] what is this icon`);
  expect(document.querySelector('.transcript .turn.me[data-row="p3"]')?.textContent).toContain("what is this icon");
});
