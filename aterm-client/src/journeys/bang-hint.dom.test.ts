// COI-3802: a line starting with "!" says where it runs, in the seat composer and in the
// shell beside the seat, and goes as soon as the line stops starting with "!".
// Where the hint floats, and that the PTY keeps its size, is layout and not checked.
import { afterEach, expect, it } from "vitest";
import { fireEvent, openSideTab, SEATS, startBed, until, type Bed } from "./bed.ts";
import type { Scene } from "../../testbed/scenes.ts";

let bed: Bed;
afterEach(() => bed.stop());

const SHELL = "Runs in a plain terminal. No agent sees it.";
const field = () => document.querySelector<HTMLTextAreaElement>("#composer-input")!;
const status = () => document.querySelector<HTMLElement>("#composer-bang");
const bubble = () => document.querySelector(".field .bubble");
const write = (value: string) => fireEvent.input(field(), { target: { value } });

it("the seat composer says a ! line runs in the seat's shell, says it once, and never blocks sending", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  expect(status(), "the status region is there before it has words").not.toBeNull();

  write("!");
  const line = "Runs in Imp-Dragonfly's shell. The seat sees the output.";
  await until(() => bubble()?.textContent === line, "the hint");
  expect(status()!.textContent, "announced from a region mounted all along").toBe(line);
  expect(field().getAttribute("aria-describedby"), "and read with the field").toMatch(/composer-bang/);
  write("! ls");

  write(" ls");
  await until(() => !bubble(), "the hint to go once the line no longer starts with !");
  expect(status()!.textContent).toBe("");

  write("! ls");
  await until(bubble, "the hint again");
  const send = document.querySelector<HTMLButtonElement>(".composer button[type=submit]")!;
  expect(send.disabled, "it never blocks sending").toBe(false);
  fireEvent.click(send);
  await expect.poll(() => bed.mock.typed(SEATS.imp.id).join(""), { message: "the line went to the seat" }).toContain("! ls");
  await until(() => !bubble(), "an empty field to have no hint");
});

it("a seat whose harness has no ! shell mode says the line goes as a message", async () => {
  bed = await startBed();
  bed.mock.patchSession(SEATS.beetle.id, { seat: "goose" });
  await bed.openSeat(SEATS.beetle);
  write("!pwd");
  await until(() => bubble()?.textContent === "Sent to Beetle-Ox as a message. goose has no ! shell mode.", "the message-instead hint");
});

// A plain shell: it echoes what it is typed, as a shell's line editor does.
const shell = (): Scene => {
  let text = "";
  return {
    render: () => [`$ ${text}`],
    input: (data) => {
      text = /[\r\n\x03]/.test(data) ? "" : text + data.replace(/\x7f/g, "");
      return true;
    },
  };
};

// Types as xterm takes text: an insert on its input, one character at a time.
const typeInto = (target: Element, text: string) => {
  for (const char of text) fireEvent(target, new InputEvent("input", { data: char, inputType: "insertText", bubbles: true }));
};
const press = (target: Element, key: string, keyCode: number) => {
  fireEvent.keyDown(target, { key, keyCode });
  fireEvent.keyUp(target, { key });
};

it("the shell beside the seat says a ! line runs in a plain terminal, and only while it starts with !", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.griffin);
  bed.mock.addTerminal(SEATS.griffin.id, shell());
  await openSideTab(bed, "Terminal");
  const input = await until(() => document.querySelector<HTMLTextAreaElement>(".pane .xterm-helper-textarea"), "the shell's input");
  input.focus();
  const hint = () => document.querySelector(".pane .bar .bang");
  const bar = () => document.querySelector(".pane .bar")!;

  typeInto(input, "! ls");
  await until(() => hint()?.textContent === SHELL, "the shell's label to say it");
  expect(bar().textContent, "in place of its name").not.toContain("Shell beside");
  expect(document.querySelector(`#bang-${SEATS.griffin.id}`)?.textContent, "announced").toBe(SHELL);
  expect(document.activeElement, "with focus left in the shell").toBe(input);

  for (let i = 0; i < 4; i++) press(input, "Backspace", 8);
  await until(() => !hint(), "the hint to go with the !");
  expect(bar().textContent, "and the name is back").toContain("Shell beside Griffin-Goose");
  typeInto(input, "ls");
  expect(hint(), "a line that does not start with ! has none").toBeNull();
  press(input, "Enter", 13);

  typeInto(input, "!");
  await until(hint, "the hint on a fresh !");
  press(input, "Enter", 13);
  await until(() => !hint(), "a run line to start a fresh one");

  // A recalled line is the shell's, not typed, so the hint stays off, not a guess.
  press(input, "ArrowUp", 38);
  typeInto(input, "!");
  expect(hint()).toBeNull();
});
