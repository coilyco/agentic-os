// A seat's question waits in the notice stack and the transcript, and takes neither
// the screen nor the keyboard until opened (COI-5442). Answering is one `answer` frame.
import { afterEach, expect, it } from "vitest";
import { fireEvent, openCard, screen, SEATS, startBed, until, within, type Bed, type Device } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const ask = {
  type: "ask",
  ask: {
    id: "ask-1",
    session: imp,
    header: "Scope",
    question: "Should the seat list keep its alerts pinned, or put them behind one button?",
    options: [
      { label: "Pinned", description: "Always visible, takes space." },
      { label: "Behind a button", description: "One tap away." },
    ],
    allow_other: true,
    multi: false,
  },
};

const notice = () => screen.queryByRole("region", { name: `${SEATS.imp.name} is asking` });
const inline = () => document.querySelector<HTMLElement>(".asking section.card");
// Over the terminal below the split, pinned atop the side panel beside the seat.
const overlay = () => document.querySelector<HTMLElement>("[data-card='daemon'] section.card, aside.panel .question section.card");
const sheet = () => document.querySelector<HTMLElement>("[data-sheet='true']");
const asked = () => document.querySelector<HTMLElement>("[data-ask='ask-1']");

// One reply before the question and one dated far ahead, so the question sits between.
async function seat(device: Device): Promise<void> {
  bed = await startBed({ device, transcript: true });
  bed.mock.setTranscript(imp, [
    { id: "r1", kind: "reply", text: "Ready.", complete: true, at: "2026-12-09T18:00:00Z" },
    { id: "r2", kind: "reply", text: "Carrying on.", complete: true, at: "2999-01-01T00:00:00Z" },
  ]);
  await bed.openSeat(SEATS.imp);
  if (device === "desktop") await bed.pickView("Default");
  await until(() => screen.queryByText("Carrying on."), "the transcript");
}

it.each(["desktop", "phone"] as const)("on a %s: a new question takes neither the screen nor the keyboard", async (device) => {
  await seat(device);
  const composer = document.querySelector<HTMLElement>("#composer-input")!;
  composer.focus();
  bed.mock.push(ask);
  const entry = await until(notice, "the notice");
  expect(entry.textContent).toContain("Scope");
  expect(entry.textContent).toContain("Should the seat list keep its alerts pinned");
  expect(overlay(), "no card over the seat").toBeNull();
  expect(sheet(), "no full screen sheet").toBeNull();
  expect(document.activeElement, "focus stays where it was").toBe(composer);
  expect(inline(), "the question sits in the transcript").toBeTruthy();
  expect(within(inline()!).getByRole("button", { name: /Behind a button/ })).toBeTruthy();
});

it.each(["desktop", "phone"] as const)("on a %s: the Open button shows the full card, and the transcript's copy gives way", async (device) => {
  await seat(device);
  bed.mock.push(ask);
  const entry = await until(notice, "the notice");
  fireEvent.click(within(entry).getByRole("button", { name: /^Open the question from/ }));
  const card = await until(overlay, "the card");
  expect(card.textContent).toContain("Behind a button");
  if (device === "phone") expect(sheet(), "a phone's card takes the whole screen once opened").toBeTruthy();
  expect(notice(), "the notice has done its work").toBeNull();
  expect(inline(), "one card at a time").toBeNull();
});

it("answers from the transcript with the frame the card sends, and leaves the pick there", async () => {
  await seat("desktop");
  bed.mock.push(ask);
  const copy = await until(inline, "the question in the transcript");
  fireEvent.click(within(copy).getByRole("button", { name: /Behind a button/ }));
  await expect.poll(() => bed.mock.answers).toEqual([{ ask_id: "ask-1", picks: [1] }]);
  await until(() => !notice() && !inline(), "the notice and the question to go");
  const row = await until(asked, "the answered question");
  expect(row.textContent).toContain("Answered: Behind a button");
  // It stays where it was asked: after the earlier reply, before the later one.
  const before = screen.getByText("Ready.");
  const after = screen.getByText("Carrying on.");
  expect(before.compareDocumentPosition(row) & Node.DOCUMENT_POSITION_FOLLOWING, "after the earlier reply").toBeTruthy();
  expect(row.compareDocumentPosition(after) & Node.DOCUMENT_POSITION_FOLLOWING, "before the later one").toBeTruthy();
});

it("answers the opened card with the same frame", async () => {
  await seat("desktop");
  bed.mock.push(ask);
  const card = await openCard();
  fireEvent.click(within(card).getByRole("button", { name: /Behind a button/ }));
  await expect.poll(() => bed.mock.answers).toEqual([{ ask_id: "ask-1", picks: [1] }]);
  await until(() => !overlay() && !notice(), "the card and the notice to go");
  expect((await until(asked, "the answered question")).textContent).toContain("Answered: Behind a button");
});

it("clears the notice and the transcript's copy when another device answers, and shows its pick", async () => {
  await seat("desktop");
  bed.mock.push(ask);
  await until(notice, "the notice");
  bed.mock.push({ type: "asked", ask_id: "ask-1", state: "answered", picks: [0] });
  await until(() => !notice() && !inline(), "the notice and the question to go");
  expect((await until(asked, "the answered question")).textContent).toContain("Answered: Pinned");
});

it("says so when a question is cancelled", async () => {
  await seat("desktop");
  bed.mock.push(ask);
  await until(notice, "the notice");
  bed.mock.push({ type: "asked", ask_id: "ask-1", state: "cancelled" });
  expect((await until(asked, "the ended question")).textContent).toContain("Cancelled.");
});

it("keeps a call's next question in the card she is answering", async () => {
  await seat("desktop");
  const first = { ...ask, ask: { ...ask.ask, position: 1, total: 2 } };
  bed.mock.push(first);
  const card = await openCard();
  fireEvent.click(within(card).getByRole("button", { name: /Pinned/ }));
  await until(() => !overlay(), "the first card to go");
  bed.mock.push({ ...ask, ask: { ...ask.ask, id: "ask-2", question: "Merge now?", position: 2, total: 2 } });
  await until(() => overlay()?.textContent?.includes("Merge now?"), "the second question, already in the card");
  expect(notice(), "no second notice").toBeNull();
});
