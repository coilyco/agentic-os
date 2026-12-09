// A question with previews shows its box and takes a note (COI-4045).
// The dialog is the bed's emulation of Claude Code 2.1.334, so it reflows for a phone.
// The box being monospace is a stylesheet's, which no layout means is not checked here.
import { afterEach, expect, it } from "vitest";
import { ClaudePreviewAsk } from "../../testbed/scenes.ts";
import { card, fireEvent, screen, SEATS, sentTo, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

async function open(): Promise<ClaudePreviewAsk> {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  const dialog = new ClaudePreviewAsk();
  bed.mock.setScene(SEATS.imp.id, dialog);
  await until(() => card() && within(card()!).queryByRole("heading", { name: /blip is in flight/ }), "the card");
  return dialog;
}
const inCard = () => within(card()!);
const press = async (name: RegExp | string) => fireEvent.click(await until(() => card() && inCard().queryByRole("button", { name }), `the ${name} button`));
const preview = (label: RegExp | string) => card() && inCard().queryByLabelText(label);
const note = () => screen.getByLabelText("Note with your answer") as HTMLTextAreaElement;

it("shows the box of the highlighted option with it, and only that one", async () => {
  await open();
  const box = await until(() => preview(/^Preview of Hold, then send/), "the box");
  expect(box.textContent).toContain("[ Sending… ]");
  expect(preview(/^Preview of Keep refusing/), "only the highlighted option carries a box").toBeNull();
});

it("moves the seat's highlight on Preview, and the box follows, without answering or remaking the card", async () => {
  const dialog = await open();
  card()!.setAttribute("data-same-card", "yes");
  await press("Preview Disable Send briefly");
  const box = await until(() => preview("Preview of Disable Send briefly"), "the new box");
  expect(box.textContent).toContain("re-enables on finish");
  expect(preview(/^Preview of Hold/)).toBeNull();
  await until(() => sentTo(bed) === "\x1b[B\x1b[B", "the arrows");
  expect(dialog.phase, "a Preview press answered").toBe("asking");
  expect(card()!.getAttribute("data-same-card"), "the arrow remade the card").toBe("yes");
});

it("sends a note with the picked option, also the one the highlight is already on", async () => {
  const dialog = await open();
  await press("Add a note");
  await until(() => document.activeElement === note(), "focus in the note");
  fireEvent.input(note(), { target: { value: "Keep it quiet" } });
  await press(/^Hold, then send/);
  await until(() => dialog.phase === "done", "the answer");
  expect(dialog.answer, "the note replaced the pick").toBe("Hold, then send (Recommended)");
  expect(dialog.note).toBe("Keep it quiet");
});

it("sends a note with an option the highlight has to walk to", async () => {
  const dialog = await open();
  await press("Add a note");
  fireEvent.input(note(), { target: { value: "Thanks" } });
  await press(/^Disable Send briefly$/);
  await until(() => dialog.phase === "done", "the answer");
  expect([dialog.answer, dialog.note]).toEqual(["Disable Send briefly", "Thanks"]);
});

it("answers Chat about this plainly, and says it leaves the note behind", async () => {
  const dialog = await open();
  await press("Add a note");
  await until(() => inCard().queryByText(/except Chat about this/), "the warning");
  fireEvent.input(note(), { target: { value: "Not for chat" } });
  await press(/^Chat about this$/);
  await until(() => dialog.phase === "done", "the answer");
  expect([dialog.answer, dialog.note]).toEqual(["Chat about this", ""]);
});

it("keeps the pick to one tap when no note is typed", async () => {
  const dialog = await open();
  await press(/^Keep refusing, quieter$/);
  await until(() => sentTo(bed) === "\x1b[B\r", "the arrow and Enter");
  await until(() => dialog.phase === "done", "the answer");
  expect([dialog.answer, dialog.note]).toEqual(["Keep refusing, quieter", ""]);
});
