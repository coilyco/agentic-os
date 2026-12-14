// COI-4921: every transcript entry says when, a tap or key swaps all to clock times, and
// a late arrival is marked. That it fits a phone's width is layout, not drawn in jsdom.
import { afterEach, expect, it, vi } from "vitest";
import { SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  vi.useRealTimers();
  await bed.stop();
});

const imp = SEATS.imp.id;
const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();

it.each(["desktop", "phone"] as const)("on a %s: each entry says when, and a late one says so", async (device) => {
  vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
  bed = await startBed({ device, transcript: true });
  bed.mock.setTranscript(imp, [
    { id: "p1", kind: "prompt", text: "Is the frame fixed?", at: ago(180), sent_at: ago(240), late: true },
    { id: "x1", kind: "peer", text: "Yes, it is.", from: { role: "eng-platform", identity: "Beetle-Ox" }, at: ago(4), sent_at: ago(284), late: true },
    { id: "t1", kind: "tool", tool: { name: "Bash", class: "shell", summary: "Ran the check", ok: true }, at: ago(3) },
    { id: "r1", kind: "reply", text: "Fixed.", complete: true, at: ago(1) },
  ]);
  await bed.openSeat(SEATS.imp);
  await bed.pickView("Default");
  const feed = await until(() => document.querySelector(".transcript .feed"), "the transcript");
  const buttons = () => [...feed.querySelectorAll<HTMLButtonElement>("button.when")];
  const words = () => buttons().map((each) => each.textContent?.trim());
  await until(() => buttons().length === 4, "a time on each entry");
  expect(words()).toEqual(["3h ago", "4m ago", "3m ago", "1m ago"]);
  expect(buttons().map((each) => each.tabIndex), "one stop, on the newest").toEqual([-1, -1, -1, 0]);
  expect(buttons()[0]!.title, "a hover gives the whole time").toMatch(/2\d{3}/);

  const late = feed.querySelectorAll(".late");
  // A composer send and a peer message are marked alike (COI-4922).
  expect([...late].map((each) => each.textContent), "only the daemon's late ones are marked").toEqual(["Delivered 1h late", "Delivered 4h late"]);

  vi.advanceTimersByTime(60_000);
  await until(() => words().at(-1) === "2m ago", "the time to move on");

  buttons().at(-1)!.click();
  await until(() => words().every((each) => !each!.endsWith("ago")), "every time as a clock");
  for (const mark of late) expect(mark.textContent, "a phone gets the send time without a hover").toMatch(/^Late, sent /);
  buttons()[0]!.click();
  await until(() => words().at(-1) === "2m ago", "back to relative");
});
