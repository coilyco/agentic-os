// COI-3705: a send of only pictures leaves a pending entry and a history entry with its
// images, so a swallowed one can be recalled and sent again.
import { afterEach, expect, it, vi } from "vitest";
import { fireEvent, pause, screen, SEATS, startBed, until, within, type Bed, type Device } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  await bed.stop();
  vi.useRealTimers();
});

const imp = SEATS.imp.id;
const PIXEL = Uint8Array.from(atob("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="), (c) => c.charCodeAt(0));
const field = () => document.querySelector<HTMLTextAreaElement>("#composer-input")!;
const send = () => document.querySelector<HTMLButtonElement>("form.composer button.primary")!;
const sendingRow = () => document.querySelector<HTMLElement>('[data-row^="sending-"]');
const chip = () => screen.queryByRole("button", { name: "Remove image 1" });

async function start(device: Device): Promise<void> {
  bed = await startBed({ device, images: true, transcript: true });
  bed.mock.setTranscript(imp, [{ id: "p1", kind: "prompt", text: "an earlier message", at: "2026-11-10T21:00:00Z" }]);
  await bed.openSeat(SEATS.imp);
  if (device === "desktop") await bed.pickView("Focus");
  await until(() => document.querySelector(".transcript")?.textContent?.includes("an earlier message"), "the transcript");
}

async function attach(name: string): Promise<void> {
  const input = await until(() => document.querySelector<HTMLInputElement>('form.composer input[type="file"]'), "the file input");
  Object.defineProperty(input, "files", { value: [new File([PIXEL], name, { type: "image/png" })], configurable: true });
  fireEvent.change(input);
  await until(chip, "the picture's chip");
}

async function sendPicture(): Promise<void> {
  await attach("shot.png");
  await until(() => !send().disabled, "Send to take a tap");
  fireEvent.click(send());
}

/** Brings the last send back: ArrowUp at a desk, the Recent sends list on a phone. */
async function recall(device: Device): Promise<void> {
  if (device === "desktop") return void fireEvent.keyDown(field(), { key: "ArrowUp" });
  fireEvent.click(await until(() => screen.queryByRole("button", { name: "Recent sends" }), "Recent sends"));
  const list = await until(() => screen.queryByRole("list", { name: "Recent sends" }), "the list");
  await until(() => list.textContent?.includes("1 image"), "the picture in the list");
  fireEvent.click(within(list).getAllByRole("button")[0]!);
}

it.each(["desktop", "phone"] as const)("shows a picture-only send as pending, resolves it, and recalls the picture, on a %s", async (device) => {
  await start(device);
  await sendPicture();
  await until(() => sendingRow()?.textContent?.includes("An image sent"), "a pending entry for the picture");
  await until(() => !chip(), "the picture to leave the field");

  bed.mock.appendTranscript(imp, [{ id: "p2", kind: "prompt", text: "[Image #1]", at: new Date().toISOString() }]);
  await until(() => !sendingRow(), "the pending entry to resolve", 8000);
  expect(document.querySelectorAll('[data-row="p2"]')).toHaveLength(1);

  // The seat did not take it: the picture is still in the history, and comes back.
  await recall(device);
  await until(chip, "the picture back in the field");
  expect(field().value).toBe("");
  await until(() => !send().disabled, "Send to be on with a picture to send");
});

it.each(["desktop", "phone"] as const)("keeps the picture in the history after the app is reopened, on a %s", async (device) => {
  await start(device);
  await sendPicture();
  await expect.poll(() => bed.mock.uploads.length).toBe(1);
  await bed.reload();
  fireEvent.click(await until(() => bed.entry(SEATS.imp), "the seat"));
  await until(() => document.querySelector("#composer-input"), "the composer");
  // The history reads back from storage after the mount, so wait on it, not on the clock.
  await until(() => {
    if (device === "desktop") fireEvent.keyDown(field(), { key: "ArrowUp" });
    return device === "phone" || chip();
  }, "the history");
  if (device === "phone") await recall(device);
  await until(chip, "the picture back in the field");
});

it("says a picture the seat never takes is not in the transcript", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, toFake: ["setTimeout", "clearTimeout", "setInterval", "clearInterval", "Date", "performance"] });
  await start("desktop");
  await sendPicture();
  await until(sendingRow, "the pending entry");
  await vi.advanceTimersByTimeAsync(31_000);
  for (let tries = 0; tries < 60 && sendingRow()?.dataset.state !== "unsent"; tries++) {
    await vi.advanceTimersByTimeAsync(1000);
    await pause(15);
  }
  expect(sendingRow()?.textContent).toContain("An image sent");
  await until(() => within(sendingRow()!).queryByRole("alert")?.textContent?.includes("Not in the transcript yet"), "the warning");
});

it("brings the draft's own picture back after walking up the history and down again", async () => {
  await start("desktop");
  fireEvent.input(field(), { target: { value: "an earlier send" } });
  await until(() => !send().disabled, "Send to take a tap");
  fireEvent.click(send());
  await until(() => field().value === "", "the field to clear");
  await attach("draft.png");
  fireEvent.keyDown(field(), { key: "ArrowUp" });
  await until(() => field().value === "an earlier send", "the earlier send");
  await until(() => !chip(), "the draft's picture to stay behind");
  fireEvent.keyDown(field(), { key: "ArrowDown" });
  await until(() => field().value === "", "the empty draft");
  await until(chip, "the draft's picture back");
});
