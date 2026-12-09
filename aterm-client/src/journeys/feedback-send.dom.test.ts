// COI-3434: Feedback works on a real host, and says "newer" only of an older one.
import { afterEach, expect, it } from "vitest";
import { attachFile, fireEvent, screen, SEATS, startBed, until, within, type Bed, type Device } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const DEVICES: Device[] = ["desktop", "phone"];
// Over a seat the entry is in the seat sidebar on every width (COI-4088).
async function entry(): Promise<HTMLElement> {
  const panel = await bed.sidebar();
  return within(panel).getByRole("button", { name: /Send feedback/ });
}
const dialog = () => document.querySelector<HTMLElement>("dialog")!;
const send = () => within(dialog()).getByRole("button", { name: "Send", exact: true });

async function start(device: Device, options: Parameters<typeof startBed>[0] = {}): Promise<void> {
  bed = await startBed({ device, ...options });
  await bed.openSeat(SEATS.imp);
}

it.each(DEVICES)("sends a note with a screenshot and names the record the host kept, on a %s", async (device) => {
  await start(device, { feedback: true, version: "aos-v0.578.0" });
  fireEvent.click(await entry());
  fireEvent.input(await screen.findByLabelText("What should change on this screen?"), { target: { value: "the send button is cut off" } });
  await attachFile(dialog().querySelector<HTMLInputElement>('input[type="file"]')!, "shot.png");
  await until(() => screen.queryByRole("button", { name: "Remove screenshot 1" }), "the screenshot chip");
  fireEvent.click(send());

  await until(() => /^2026-11-11-0000-0001$/.test(dialog().querySelector("code.mono")?.textContent ?? ""), "the record's name");
  expect(bed.mock.feedbacks, "the host kept one report").toHaveLength(1);
  const kept = bed.mock.feedbacks[0]!;
  expect(kept.text).toBe("the send button is cut off");
  expect(kept.images[0]!.length, "the screenshot's own bytes").toBeGreaterThan(0);
  expect(Object.keys(kept.screen), "the screen is under its own key, with the fields the daemon reads").toEqual(expect.arrayContaining(["view", "host", "viewport", "build", "app", "at"]));
  expect(bed.mock.feedbackFrames).toEqual(["feedback_image", "feedback"]);
});

it.each(DEVICES)("keeps the screenshot sent after a refused note, and the retry sends only the closing frame, on a %s", async (device) => {
  await start(device, { feedback: true, version: "aos-v0.578.0" });
  fireEvent.click(await entry());
  fireEvent.input(await screen.findByLabelText("What should change on this screen?"), { target: { value: "again" } });
  await attachFile(dialog().querySelector<HTMLInputElement>('input[type="file"]')!, "shot.png");
  await until(() => screen.queryByRole("button", { name: "Remove screenshot 1" }), "the screenshot chip");
  bed.mock.refuseFeedbackOnce("session_descendant");
  fireEvent.click(send());
  await until(() => dialog().querySelector("[role=alert]")?.textContent?.includes("does not take feedback from inside a seat"), "the refusal");
  fireEvent.click(send());
  await until(() => dialog().querySelector("code.mono"), "the record's name");
  expect(bed.mock.feedbackFrames, "the picture went up once").toEqual(["feedback_image", "feedback", "feedback"]);
});

it.each(DEVICES)("says a really older host needs a newer Treehouse, and cannot send, on a %s", async (device) => {
  await start(device, { version: "aos-v0.517.0" });
  const button = await entry();
  await until(() => screen.queryAllByText("This host needs a newer Treehouse.").length > 0, "the note");
  expect(button.getAttribute("aria-disabled"), "the entry stays, and says it cannot send").toBe("true");
});

it.each(DEVICES)("does not tell anyone to update when a current host has nowhere to keep feedback, on a %s", async (device) => {
  await start(device, { version: "aos-v0.578.0" });
  const button = await entry();
  await until(() => screen.queryAllByText("This host has nowhere to keep feedback.").length > 0, "the note");
  expect(button.textContent, "the entry says to update").not.toMatch(/newer Treehouse/);
});
