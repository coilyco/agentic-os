// a seat whose view is Focus opens in Focus on a cold start, with no switching.
import { afterEach, expect, it } from "vitest";
import { pause, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const transcript = [
  { id: "p1", kind: "prompt", text: "Why does the wrapped row hide the stripe?" },
  { id: "r1", kind: "reply", text: "The stripe was placed by row number.", complete: true },
];
const feed = () => document.querySelector(".transcript");
const fallback = () => document.querySelector(".fallback");

// A stored view of Focus: the device default.
async function start(): Promise<void> {
  bed = await startBed({ transcript: true });
  localStorage.setItem("aterm.seat-view-default.v1", "focus");
}

it("opens a Focus seat in Focus on a cold start", async () => {
  await start();
  bed.mock.setTranscript(imp, transcript);
  await bed.openSeat(SEATS.imp);
  await bed.reopenSeat(SEATS.imp);
  await until(async () => (await bed.seatMenu()) && screen.queryByRole("button", { name: "View: Focus. Change the view" }), "the Focus view");
  await bed.closeSidebar();
  await until(() => feed()?.textContent?.includes("The stripe was placed by row number."), "the transcript");
  expect(document.querySelector(".rawscreen")?.getAttribute("aria-hidden")).toBe("true");
});

it("does not strand the seat on its screen when a first read is refused for now", async () => {
  await start();
  bed.mock.setTranscript(imp, transcript);
  bed.mock.refuseTranscript(imp, "passkey_required");
  await bed.openSeat(SEATS.imp);
  await until(fallback, "the screen fallback");
  bed.mock.refuseTranscript(imp, null);
  bed.mock.unlockAll();
  await until(() => feed()?.textContent?.includes("The stripe was placed by row number."), "Focus to follow once the host answers", 8000);
  await until(() => !fallback(), "the fallback to go");
});

it("stays on the screen, and does not ask again, for a transcript the host cannot read", async () => {
  await start();
  bed.mock.refuseTranscript(imp, "unreadable_format");
  await bed.openSeat(SEATS.imp);
  await until(fallback, "the screen fallback");
  const asked = bed.mock.transcriptCalls.length;
  await pause(6500);
  expect(bed.mock.transcriptCalls.length, "a read after the first").toBe(asked);
  expect(feed()).toBeNull();
}, 30_000);
