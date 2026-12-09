// COI-3362: a row in the Messages tab opens in place to the full text, and closes again.
// Opening only reads, so the waiting cue is untouched. How tall the text may grow and
// that it stays on the screen are layout, so not checked here.
import { afterEach, expect, it } from "vitest";
import { card, fireEvent, openSideTab, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const LONG = Array.from({ length: 40 }, (_, i) => `Step ${i + 1}: run the gate, read what it says, and tell the person which step is next.`).join("\n");
const SHORT = "Run the gate.";

const message = (id: string, text?: string) => ({
  type: "message",
  message: { id, from: "eng-platform Beetle-Ox", target: "frontend-eng", session: SEATS.imp.id, state: "delivered", ...(text === undefined ? {} : { text }) },
});
const rows = () => screen.queryAllByRole("button", { name: /Beetle-Ox/ });
const region = () => screen.queryAllByRole("region", { name: /Full text from Beetle-Ox/ })[0];

async function start(): Promise<void> {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
}

it("opens a long and a short message to their full text and closes them again", async () => {
  await start();
  bed.mock.push(message("long-1", LONG));
  bed.mock.push(message("short-1", SHORT));
  // A question waiting on the person, so the waiting cue is there to be left alone.
  bed.mock.push({ type: "ask", ask: { id: "wait-1", session: SEATS.imp.id, header: "Scope", question: "Ship it?", options: [{ label: "Yes", description: "Now." }, { label: "No", description: "Later." }], allow_other: false, multi_select: false } });
  await until(card, "the card");
  await openSideTab(bed, "Messages");
  await until(() => rows().length === 2, "both rows");
  const long = rows()[0]!;
  expect(long.getAttribute("aria-expanded"), "collapsed").toBe("false");
  expect(long.textContent, "the first line shows before it is opened").toContain("Step 1:");

  fireEvent.click(long);
  await until(() => long.getAttribute("aria-expanded") === "true", "the row to open");
  await until(() => region()?.textContent?.includes("Step 40:"), "the full text");
  fireEvent.click(long);
  await until(() => long.getAttribute("aria-expanded") === "false", "the row to close");
  expect(region(), "the text stayed").toBeUndefined();

  // The short one opens by keyboard.
  const short = rows()[1]!;
  short.focus();
  fireEvent.click(short);
  await until(() => short.getAttribute("aria-expanded") === "true", "the short row to open");
  await until(() => region()?.textContent?.includes(SHORT), "the short text");
  fireEvent.click(short);
  await until(() => short.getAttribute("aria-expanded") === "false", "the short row to close");

  // Reading answered nothing and left the question waiting.
  expect(card(), "opening a message cleared the waiting question").toBeTruthy();
  expect(bed.mock.answers, "opening a message answered something").toEqual([]);
});

it("says a host that sends no text did not, instead of showing an empty row", async () => {
  await start();
  bed.mock.push(message("old-1"));
  await openSideTab(bed, "Messages");
  fireEvent.click(await until(() => rows()[0], "the row"));
  await until(() => screen.queryByText(/did not send the text of this message/), "the note");
});

it("says a message the host cut was cut, under its text", async () => {
  await start();
  bed.mock.push({ type: "message", message: { ...message("cut-1", "The first part of a very long message.").message, text_cut: true } });
  await openSideTab(bed, "Messages");
  fireEvent.click(await until(() => rows()[0], "the row"));
  await until(() => screen.queryByText(/sent only the first 32 KiB/), "the cut note");
});
