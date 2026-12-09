// COI-3534: a seat opens on the transcript this device last read, then catches up, with a
// marker where new output starts. The host's answer is held so the first paint is seen.
import { afterEach, expect, it } from "vitest";
import { pause, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const said = (n: number) => ({ id: `r${n}`, kind: "reply", text: `Reply number ${n}.`, complete: true });
const seen = [{ id: "p1", kind: "prompt", text: "Why is the stripe wrong?" }, said(1), said(2)];
const feed = () => document.querySelector<HTMLElement>(".transcript")!;
const feedSays = (words: string) => until(() => feed()?.textContent?.includes(words), `"${words}" in the transcript`, 8000);
const source = () => within(feed()).queryAllByRole("status").at(-1);
const marker = () => within(feed()).queryAllByRole("separator");

// The write to IndexedDB is async, so a journey waits for it before it reopens the seat.
async function kept(): Promise<number> {
  return new Promise((resolve) => {
    const open = indexedDB.open("aterm.transcripts.v1");
    open.onerror = () => resolve(0);
    open.onsuccess = () => {
      const db = open.result;
      if (!db.objectStoreNames.contains("pages")) return (db.close(), resolve(0));
      const count = db.transaction("pages").objectStore("pages").count();
      count.onsuccess = () => (db.close(), resolve(count.result));
      count.onerror = () => (db.close(), resolve(0));
    };
  });
}

async function readOnce(): Promise<void> {
  bed = await startBed({ device: "phone", transcript: true });
  bed.mock.setTranscript(imp, seen);
  await bed.openSeat(SEATS.imp);
  await feedSays("Reply number 2.");
  for (let tries = 0; (await kept()) !== 1; tries++) {
    if (tries > 400) throw new Error("still waiting for the page to be kept");
    await pause(20);
  }
}

it("paints what this device read at once on reopening, says it is catching up, then marks what is new", async () => {
  await readOnce();
  // Focus shows a turn's last reply, so a new question is what the marker lands on.
  bed.mock.appendTranscript(imp, [{ id: "p2", kind: "prompt", text: "And the label?" }, said(3), said(4)]);
  bed.mock.holdTranscript(imp, 2500);
  await bed.reopenSeat(SEATS.imp);
  await feedSays("Reply number 2.");
  expect(feed().textContent, "the host answered before the old page painted").not.toContain("Reply number 3.");
  await until(() => source()?.textContent?.includes("Showing what this device read"), "the source line");
  expect(source()!.textContent).toContain("Catching up.");
  await feedSays("Reply number 4.");
  await until(() => marker()[0]?.textContent === "New since you were last here", "the marker", 8000);
  expect(marker()[0]!.nextElementSibling?.textContent, "the marker sits above the first new line").toContain("And the label?");
  await until(() => feed().getAttribute("data-phase") === "ready", "a current transcript");
  expect(feed().querySelector(".source"), "a current transcript says something").toBeNull();
});

it("has no marker when nothing is new, and clears it once the newest line has been in view a while", async () => {
  await readOnce();
  await bed.reopenSeat(SEATS.imp);
  await feedSays("Reply number 2.");
  await until(() => feed().getAttribute("data-phase") === "ready", "the transcript to be current");
  expect(marker()).toHaveLength(0);
  bed.mock.appendTranscript(imp, [said(3)]);
  await bed.reopenSeat(SEATS.imp);
  await until(() => marker().length === 1, "the marker");
  await until(() => marker().length === 0, "the marker to go, the person having seen it", 16_000);
});

it("leaves the kept page up and says so when the host does not answer", async () => {
  await readOnce();
  bed.mock.refuseTranscript(imp, null);
  bed.mock.holdTranscript(imp, 60_000);
  await bed.reopenSeat(SEATS.imp);
  await feedSays("Reply number 2.");
  await until(() => source()?.textContent?.includes("Catching up."), "the source line");
});

it("drops the kept page when the seat moved on past it, and marks everything shown as new", async () => {
  await readOnce();
  bed.mock.appendTranscript(imp, Array.from({ length: 60 }, (_, at) => said(100 + at)));
  await bed.reopenSeat(SEATS.imp);
  await feedSays("Reply number 159.");
  await until(() => marker()[0]?.textContent === "New since you were last here", "the marker");
  // An earlier turn may show above, but only as a read back from the host (COI-4142).
  if (feed().textContent?.includes("Why is the stripe wrong?")) {
    expect(bed.mock.transcriptCalls.some((call) => call.before !== undefined), "read from the host").toBe(true);
  }
});

it("falls back to the screen when the seat refuses the read, with a page kept", async () => {
  await readOnce();
  bed.mock.refuseTranscript(imp, "unreadable_format");
  await bed.reopenSeat(SEATS.imp);
  await until(() => screen.queryByText(/Showing the screen\./), "the fallback");
});
