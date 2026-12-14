// COI-4955: on a phone a keyboard shrinks the box. A card up over the terminal must not
// pass that on to the PTY, since the harness redraws its menu into too few rows.
import { afterEach, expect, it, vi } from "vitest";
import { ACCENT, ClaudeAsk } from "../testing/scenes.ts";
import { card, fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(async () => {
  vi.restoreAllMocks();
  await bed.stop();
});

const TALL = { rows: 44, cols: 44 };
const KEYBOARD_UP = { rows: 12, cols: 44 };

/** Jsdom draws nothing, so the box and its observer are stood in. */
async function phoneWithBox() {
  bed = await startBed({ device: "phone" });
  const observers = new Set<() => void>();
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(private seen: () => void) {}
      observe() {
        observers.add(this.seen);
      }
      unobserve() {}
      disconnect() {
        observers.delete(this.seen);
      }
    },
  );
  let box = TALL;
  await bed.openSeat(SEATS.imp);
  // Imported after the app is, so this is the class the app's terminal was built from.
  const { SteadyFit } = await import("../lib/steady-fit");
  vi.spyOn(SteadyFit.prototype, "proposeDimensions").mockImplementation(() => box);
  return (next: typeof TALL) => {
    box = next;
    for (const seen of observers) seen();
  };
}

const rowsAsked = () => bed.mock.boxOf(SEATS.imp.id)?.rows;

it("keeps the card, its field and the PTY's rows while a keyboard is up", async () => {
  const resize = await phoneWithBox();
  bed.mock.setScene(SEATS.imp.id, new ClaudeAsk([ACCENT]));
  await until(card, "the card");
  resize(TALL);
  await until(() => rowsAsked() === TALL.rows, "the whole box asked for");

  fireEvent.click(within(card()!).getByRole("button", { name: /Something else/ }));
  const field = await until(() => card()!.querySelector<HTMLInputElement>("#choice-text"), "the text box");
  await until(() => document.activeElement === field, "the keyboard in the box");
  resize(KEYBOARD_UP);
  fireEvent.input(field, { target: { value: "E" } });
  // Longer than the redraw grace a card gets before it is taken to have closed.
  await new Promise((resolve) => setTimeout(resolve, 900));

  expect(rowsAsked(), "the harness is never redrawn smaller").toBe(TALL.rows);
  expect(card()?.querySelector("#choice-text"), "the same field").toBe(field);
  expect(document.activeElement, "still typing").toBe(field);
  expect(field.value).toBe("E");
});

const question = () => document.querySelector<HTMLElement>("[data-sheet='true']");

it("opens a question as a full-screen sheet on a phone, over a transcript it does not draw", async () => {
  bed = await startBed({ device: "phone", transcript: true });
  bed.mock.setTranscript(SEATS.imp.id, [{ id: "r1", kind: "reply", text: "Working.", complete: true }]);
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(SEATS.imp.id, new ClaudeAsk([ACCENT]));
  await until(card, "the card");
  const sheet = await until(question, "the sheet");
  expect(sheet.getAttribute("role")).toBe("dialog");
  for (const option of ACCENT.options) expect(sheet.textContent).toContain(option.description);
  const slot = document.querySelector<HTMLElement>(".transcript-slot")!;
  expect(slot.classList.contains("under"), "the transcript is not drawn").toBe(true);
  expect(slot.inert || slot.hasAttribute("inert")).toBe(true);
  expect(within(card()!).getByRole("button", { name: "Cancel" })).toBeTruthy();

  fireEvent.click(within(card()!).getByRole("button", { name: "Minimize" }));
  await until(() => !question(), "the sheet to go");
  expect(slot.classList.contains("under"), "the transcript is back").toBe(false);
  fireEvent.click(within(card()!).getByRole("button", { name: "Show question" }));
  await until(question, "the sheet again");
});

it("sizes the sheet to what the keyboard leaves showing", async () => {
  const view = Object.assign(new EventTarget(), { height: 780, offsetTop: 0 });
  bed = await startBed({ device: "phone" });
  vi.stubGlobal("visualViewport", view);
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(SEATS.imp.id, new ClaudeAsk([ACCENT]));
  const sheet = await until(question, "the sheet");
  expect(sheet.style.height).toBe("780px");
  Object.assign(view, { height: 410, offsetTop: 24 });
  view.dispatchEvent(new Event("resize"));
  expect([sheet.style.top, sheet.style.height]).toEqual(["24px", "410px"]);
});

it("a desktop's question is the card over the seat, as before", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(SEATS.imp.id, new ClaudeAsk([ACCENT]));
  await until(card, "the card");
  expect(question()).toBeNull();
  expect(within(card()!).queryByRole("button", { name: "Minimize" })).toBeNull();
});

it("names another waiting seat on the sheet, and goes to its question", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  const ask = (id: string, session: string, words: string) =>
    bed.mock.push({ type: "ask", ask: { id, session, header: "h", question: words, options: [{ label: "Yes", description: "" }], allow_other: false, multi: false } });
  ask("one", SEATS.imp.id, "Restart now?");
  await until(question, "the sheet");
  expect(within(question()!).queryByRole("button", { name: /waiting/ }), "alone, no button").toBeNull();
  ask("two", SEATS.beetle.id, "Merge now?");
  const also = await until(() => within(question()!).queryByRole("button", { name: `${SEATS.beetle.name} is waiting too` }), "the other asker");
  fireEvent.click(also);
  await until(() => question()?.textContent?.includes("Merge now?"), "its question, full screen");
  expect(within(question()!).getByRole("button", { name: `${SEATS.imp.name} is waiting too` })).toBeTruthy();
});
