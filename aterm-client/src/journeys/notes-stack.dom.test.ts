// COI-5213, COI-5263: a note stays atop the column until put away, as do page cards.
// The notification area heads every view, never in or below a text entry.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const note = (name: string | RegExp) => screen.queryByRole("region", { name });
const dismiss = (who: string) => fireEvent.click(screen.getByRole("button", { name: `Dismiss the note from ${who}` }));
const LONG = `Line one\nLine two\n${"w".repeat(900)}`;
/** True when `later` follows `earlier` in the page, which is what "under" means. */
const under = (later: Element, earlier: Element) => !!(earlier.compareDocumentPosition(later) & Node.DOCUMENT_POSITION_FOLLOWING);

it("a note shows whole above the text entry, with who left it, and Dismiss puts it away for good", async () => {
  bed = await startBed({ notes: true });
  await bed.openSeat(SEATS.imp);
  bed.mock.addNote({ text: LONG, identity: "Beetle-Ox", role: "eng-platform" });
  const shown = await until(() => note(/^Note from Beetle-Ox/), "the note");
  expect(shown.querySelector(".text")!.textContent, "never cut, line breaks kept").toBe(LONG);
  expect(shown.textContent).toContain("Beetle-Ox, Platform Engineer");
  expect(shown.querySelector("time"), "when it was left").not.toBeNull();
  expect(under(composer(), shown), "above the text entry").toBe(true);

  dismiss("Beetle-Ox, Platform Engineer");
  await until(() => !note(/^Note from/), "the note to go");
  expect(bed.mock.notesNow(), "the daemon dropped it").toEqual([]);
});

it("on a seat the stack sits inside the header band, so it moves nothing below it", async () => {
  bed = await startBed({ notes: true });
  await bed.openSeat(SEATS.imp);
  const band = document.querySelector("header.banded")!;
  bed.mock.addNote({ text: "in the band", identity: "Beetle-Ox", role: "eng-platform" });
  const shown = await until(() => note(/^Note from Beetle-Ox/), "the note");
  expect(band.contains(shown), "inside the band").toBe(true);
  expect(document.querySelectorAll(".stack").length, "one stack, not two").toBe(1);
});

it("notes stack newest first, each with its own Dismiss, and focus moves on to the next one", async () => {
  bed = await startBed({ notes: true });
  await bed.openSeat(SEATS.imp);
  const earlier = new Date(Date.now() - 60_000).toISOString();
  bed.mock.addNote({ text: "older", identity: "Turtle-Ox", role: "sysadmin-senior", at: earlier });
  bed.mock.addNote({ text: "newer", identity: "Beetle-Ox", role: "eng-platform" });
  await until(() => note(/^Note from Turtle-Ox/) && note(/^Note from Beetle-Ox/), "both notes");
  const names = [...document.querySelectorAll("section[aria-label^='Note from']")].map((each) => each.getAttribute("aria-label"));
  expect(names).toEqual(["Note from Beetle-Ox, Platform Engineer", "Note from Turtle-Ox, Senior Sysadmin"]);

  dismiss("Beetle-Ox, Platform Engineer");
  await until(() => !note(/^Note from Beetle-Ox/), "the first note to go");
  expect(note(/^Note from Turtle-Ox/), "the other stays").not.toBeNull();
  await until(() => document.activeElement?.getAttribute("aria-label") === "Dismiss the note from Turtle-Ox, Senior Sysadmin", "focus on the next Dismiss");
});

it("a note left while no client was attached is there after a reload", async () => {
  bed = await startBed({ notes: true });
  bed.mock.addNote({ text: "while you were away", identity: "Beetle-Ox", role: "eng-platform" });
  await bed.reload();
  await bed.openSeat(SEATS.imp);
  expect(await until(() => note(/^Note from Beetle-Ox/), "the replayed note")).toBeTruthy();
});

it("the page cards sit above the text entry too, and a note leads when it is newer", async () => {
  bed = await startBed({ notes: true });
  await bed.openSeat(SEATS.imp);
  bed.mock.push({ type: "open_url", session: SEATS.beetle.id, url: "https://example.com/docs" });
  const opened = await until(() => screen.queryByRole("region", { name: "A seat opened a page" }), "the opened-page card");
  expect(under(composer(), opened), "an opened page is above the text entry").toBe(true);
  bed.mock.addNote({ text: "newest", identity: "Beetle-Ox", role: "eng-platform", at: new Date(Date.now() + 5_000).toISOString() });
  const shown = await until(() => note(/^Note from Beetle-Ox/), "the note");
  expect(under(opened, shown), "the newer note is above the older card").toBe(true);
});

it("with no seat open the stack heads the page in the flow, and a phone shows it the same", async () => {
  bed = await startBed({ notes: true, device: "phone" });
  await bed.load();
  await bed.pickHost();
  await screen.findByRole("heading", { name: "Seats", level: 1 });
  bed.mock.addNote({ text: "on the overview", identity: "Beetle-Ox", role: "eng-platform" });
  const shown = await until(() => note(/^Note from Beetle-Ox/), "the note");
  expect(under(screen.getByRole("heading", { name: "Seats", level: 1 }), shown), "never floating over the list (COI-5263)").toBe(true);
  expect(within(shown).getByRole("button", { name: /^Dismiss the note/ }).className).toContain("icon-button");
});

it("a daemon without notes shows none", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  bed.mock.addNote({ text: "nobody listens", identity: "Beetle-Ox", role: "eng-platform" });
  await new Promise((resolve) => setTimeout(resolve, 150));
  expect(note(/^Note from/)).toBeNull();
});
