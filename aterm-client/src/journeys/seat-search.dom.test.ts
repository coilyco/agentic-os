// COI-3797 slice 2: one search over every live seat, grouped by seat, and a tap opens
// that seat at the match. Whether the match is in view and the field's width are layout.
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString();
const filler = (seat: string, from: number, count: number) => Array.from({ length: count }, (_, at) => ({ id: `${seat}-${from + at}`, kind: "reply", text: `${seat} item ${from + at}.`, complete: true }));
const status = () => document.querySelector<HTMLElement>(".seat-search [role=status]");
const groups = () => [...document.querySelectorAll<HTMLElement>(".seat-search .seat")];
const groupOf = (name: string) => groups().find((group) => group.textContent?.includes(name));

it("groups results from two seats, and a tap opens the seat at its match", async () => {
  const early = [...filler("beetle", 1, 4), { id: "beetle-early", kind: "prompt", text: "Move the lighthouse backups first.", at: ago(2 * 24 * 60) }, ...filler("beetle", 6, 600)];
  const late = [...filler("imp", 1, 40), { id: "imp-late", kind: "reply", text: "The lighthouse page is done.", complete: true, at: ago(5) }, ...filler("imp", 42, 3)];
  bed = await startBed({ transcript: true, transcriptSearch: true, transcriptSearchAll: true });
  bed.mock.setTranscript(SEATS.beetle.id, early);
  bed.mock.setTranscript(SEATS.imp.id, late);
  bed.mock.setTranscript(SEATS.turtle.id, filler("turtle", 1, 20));
  localStorage.setItem("aterm.seat-view-default.v1", "default");
  await bed.load();
  fireEvent.click(await bed.host());
  const field = await screen.findByRole("searchbox", { name: "Search every seat's transcript" });
  fireEvent.input(field, { target: { value: "lighthouse" } });
  await until(() => status()?.textContent === "2 matches in 2 seats", "two matches in two seats");
  expect(groups()).toHaveLength(2);
  expect(groupOf(SEATS.beetle.name)!.textContent).toContain("Move the lighthouse backups first.");
  expect(groupOf(SEATS.imp.name)!.textContent).toContain("The lighthouse page is done.");
  expect(groupOf(SEATS.turtle.name), "a group for a seat with no match").toBeUndefined();
  expect(groupOf(SEATS.beetle.name)!.querySelector(".hit time")?.textContent, "when it was said").toBe("2d ago");
  expect(groupOf(SEATS.imp.name)!.querySelector(".hit time")?.textContent).toBe("5m ago");

  fireEvent.click(within(groupOf(SEATS.beetle.name)!).getByRole("button", { name: /lighthouse backups/ }));
  await until(() => document.querySelector('.transcript [data-row="beetle-early"]'), "the seat opened on its match");
  expect((screen.getByRole("searchbox", { name: "Search this seat's transcript" }) as HTMLInputElement).value).toBe("lighthouse");
  await until(() => document.querySelector(".transcript .search [role=status]")?.textContent === "1 of 1", "1 of 1");
});

it("says the count under the field as it changes, and a match with no time has no time element", async () => {
  bed = await startBed({ transcript: true, transcriptSearch: true, transcriptSearchAll: true });
  bed.mock.setTranscript(SEATS.imp.id, [{ id: "imp-late", kind: "reply", text: "The lighthouse page is done.", complete: true, at: ago(5) }]);
  // The host gave this match no time.
  bed.mock.setTranscript(SEATS.turtle.id, [{ id: "turtle-1", kind: "reply", text: "A lighthouse note, no time.", complete: true }]);
  localStorage.setItem("aterm.seat-view-default.v1", "default");
  await bed.load();
  fireEvent.click(await bed.host());
  const field = await screen.findByRole("searchbox", { name: "Search every seat's transcript" });
  expect(status()?.textContent, "room taken before a search").toBe("");
  fireEvent.input(field, { target: { value: "lighthouse" } });
  await until(() => status()?.textContent === "2 matches in 2 seats", "the count");
  expect(status()!.getAttribute("aria-live"), "announced as it changes").toBe("polite");
  await until(() => groupOf(SEATS.turtle.name) && groupOf(SEATS.imp.name), "both groups");
  expect(groupOf(SEATS.imp.name)!.querySelector(".hit time")?.textContent).toBe("5m ago");
  expect(groupOf(SEATS.turtle.name)!.querySelector(".hit time"), "a time element with no time").toBeNull();
});
