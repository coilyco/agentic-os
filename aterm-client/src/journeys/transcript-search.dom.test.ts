// COI-3797: search a seat's whole transcript, at every size, and jump to a match the
// client had not loaded. That a match is in view, and the field's place over the count,
// are scroll and layout, so a match is checked as a row held in the feed.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const LENGTH = 1200;
// One phrase near the start, a dozen spread through, and filler everywhere else.
const item = (n: number) => {
  if (n === 3) return { id: `i${n}`, kind: "prompt", text: "Check the lighthouse migration before lunch." };
  if (n % 100 === 50) return { id: `i${n}`, kind: "tool", tool: { name: "Bash", class: "shell", summary: `Ran just gate ${n}`, output: "ok", ok: true } };
  return { id: `i${n}`, kind: "reply", text: `Item number ${n}.`, complete: true };
};
const transcript = Array.from({ length: LENGTH }, (_, at) => item(at + 1));

const field = () => screen.queryByRole("searchbox", { name: "Search this seat's transcript" }) as HTMLInputElement;
const status = () => document.querySelector(".transcript .search [role=status]")?.textContent;
const row = (id: string) => document.querySelector(`.transcript [data-row="${id}"]`);
const feed = () => document.querySelector(".transcript .feed");
const says = (text: string) => until(() => status() === text, `the count ${text}`);
const search = (value: string) => {
  field().value = value;
  fireEvent.input(field());
};
const key = (name: string, shift = false) => fireEvent.keyDown(field(), { key: name, shiftKey: shift });

async function openSearch(device: "desktop" | "phone") {
  bed = await startBed({ device, transcript: true, transcriptSearch: true });
  // Default shows the transcript at every size, where a desktop opens on its screen.
  localStorage.setItem("aterm.seat-view-default.v1", "default");
  bed.mock.setTranscript(imp, transcript);
  await bed.reload();
  await bed.openSeat(SEATS.imp);
  await until(() => feed()?.textContent?.includes(`Item number ${LENGTH}.`), "the newest item");
  if (device === "desktop") fireEvent.keyDown(feed()!, { key: "f", ctrlKey: true });
  else fireEvent.click(await screen.findByRole("button", { name: "Search transcript" }));
  await until(() => field() && document.activeElement === field(), "the field to take focus");
}

it.each(["desktop", "phone"] as const)("no match, one match from early in a long transcript, and many with older and newer, on a %s", async (device) => {
  await openSearch(device);

  search("zebra");
  await says("No matches");

  // Item 3 of 1,200: the client holds the newest 50, so the host finds it.
  search("LIGHTHOUSE");
  await says("1 of 1");
  await until(() => row("i3")?.textContent?.includes("lighthouse migration"), "the match's row");
  await screen.findByRole("button", { name: /Jump to latest/ });
  expect(bed.mock.transcriptCalls.some((call) => call.before === "10"), "the match's page was asked for by its cursor").toBe(true);

  // Twelve tool lines say gate. Newest first, Enter steps older.
  search("gate");
  await says("1 of 12");
  await until(() => row("i1150"), "the newest match");
  key("Enter");
  await says("2 of 12");
  await until(() => row("i1050"), "the second match");
  fireEvent.click(screen.getByRole("button", { name: "Older match" }));
  await says("3 of 12");
  await until(() => row("i950"), "the third match");
  fireEvent.click(screen.getByRole("button", { name: "Newer match" }));
  await says("2 of 12");
  key("Enter", true);
  key("Enter", true);
  await says("12 of 12");
  await until(() => row("i50"), "the oldest match, past the wrap");

  key("Escape");
  await until(() => !field(), "the field to go");
  fireEvent.click(await screen.findByRole("button", { name: /Jump to latest/ }));
  await until(() => feed()?.textContent?.includes(`Item number ${LENGTH}.`), "the newest item again");
  expect(bed.mock.searchCalls.map((call) => call.query)).toEqual(expect.arrayContaining(["zebra", "LIGHTHOUSE", "gate"]));
}, 40_000);
