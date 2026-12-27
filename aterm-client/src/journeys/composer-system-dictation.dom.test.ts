// System dictation (the Mac's, a phone keyboard's mic) types into the box as an input
// method does: composition events around input events, with no mic of our own.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, pressSend, SEATS, sentTo, startBed, typeInto, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

async function start(): Promise<void> {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  composer().focus();
}

/** Writes `words` at the caret, revising them in place as speech is heard. */
function dictate(heard: string[]): void {
  const box = composer();
  const from = box.selectionStart;
  const before = box.value.slice(0, from);
  const after = box.value.slice(box.selectionEnd);
  fireEvent.compositionStart(box);
  for (const words of heard) {
    box.value = before + words + after;
    box.setSelectionRange(from + words.length, from + words.length);
    fireEvent.input(box, { inputType: "insertCompositionText", data: words, isComposing: true });
  }
  fireEvent.compositionEnd(box, { data: heard.at(-1) });
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

it("keeps the draft and the cursor where dictation puts them, mid-sentence", async () => {
  await start();
  typeInto(composer(), "run the now");
  composer().setSelectionRange(8, 8);
  dictate(["gay", "gate ", "gate "]);
  await settle();
  expect(composer().value).toBe("run the gate now");
  expect(composer().selectionStart).toBe(13);
  expect(composer().selectionEnd).toBe(13);
  expect(document.activeElement).toBe(composer());
});

it("sends what was dictated once, and leaves the box empty", async () => {
  await start();
  dictate(["report", "report back when the gate is green"]);
  await pressSend();
  await until(() => sentTo(bed).includes("report back when the gate is green"), "the message");
  expect(sentTo(bed).split("report back").length - 1).toBe(1);
  await until(() => composer().value === "", "the field to clear");
});

it("does not send on an Enter that belongs to the input method", async () => {
  await start();
  typeInto(composer(), "still composing");
  fireEvent.keyDown(composer(), { key: "Enter", isComposing: true });
  // WebKit, the Mac app's engine, ends the composition first and then sends this keydown.
  fireEvent.keyDown(composer(), { key: "Enter", keyCode: 229 });
  await settle();
  expect(sentTo(bed)).toBe("");
  expect(composer().value).toBe("still composing");
});
