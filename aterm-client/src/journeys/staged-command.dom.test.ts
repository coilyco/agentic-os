// COI-3306: a seat stages a command on the shell beside it. The shell comes forward with
// the note over it, and the line goes when it is run. The daemon types the line itself.
import { afterEach, expect, it } from "vitest";
import type { Scene } from "../../testbed/scenes.ts";
import { fireEvent, screen, SEATS, startBed, until, openSideTab, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const BODY = "git push origin main";
const NOTE = "Push once the gate is green";

// A shell with the staged command already on its input line, as the daemon leaves it.
const shell = (line: string): Scene => {
  let text = line;
  return {
    render: () => [`$ ${text}`],
    input: (data) => {
      text = /[\r\n]/.test(data) ? "" : text + data;
      return true;
    },
  };
};

const note = (who: string) => screen.queryByRole("region", { name: `A command ${who} staged` });
const panel = () => document.querySelector<HTMLElement>("#side-panel");

it("a command staged for the seat on screen brings its shell forward, with the note, and Enter runs it", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.griffin);
  const terminal = bed.mock.addTerminal(SEATS.griffin.id, shell(BODY));
  bed.mock.push({ type: "staged", session: terminal, label: SEATS.griffin.id, body: BODY, text: NOTE });
  const staged = await until(() => note("Griffin-Goose"), "the staged note");
  expect(panel()?.getAttribute("data-tab"), "the Terminal tab is the one showing").toBe("terminal");
  expect(staged.textContent).toContain(BODY);
  expect(staged.textContent).toContain(NOTE);
  // The shell's own input takes the keys, so Enter is one key (xterm draws no text here).
  const input = await until(() => document.querySelector<HTMLTextAreaElement>(".pane .xterm-helper-textarea"), "the shell's input");
  expect(document.activeElement, "the cursor is in the shell").toBe(input);
  fireEvent.keyDown(input, { key: "Enter", keyCode: 13 });
  await until(() => bed.mock.typed(terminal).includes("\r"), "Enter to reach the shell");
  await until(() => !note("Griffin-Goose"), "the note to go with the line");
});

it("a command staged for another seat waits in its shell until that seat is opened", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.griffin);
  const terminal = bed.mock.addTerminal(SEATS.beetle.id, shell(BODY));
  bed.mock.push({ type: "staged", session: terminal, label: SEATS.beetle.id, body: BODY, text: "" });
  expect(panel()?.getAttribute("data-tab"), "the seat on screen keeps its own tab").not.toBe("terminal");
  await bed.switchSeat(SEATS.beetle);
  await openSideTab(bed, "Terminal");
  const staged = await until(() => note("Beetle-Ox"), "the staged note");
  expect(staged.textContent).toContain(BODY);
  expect(staged.querySelector(".why"), "no note, no empty line").toBeNull();
});

it("Ctrl+C clears the note too", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.griffin);
  const terminal = bed.mock.addTerminal(SEATS.griffin.id, shell(BODY));
  bed.mock.push({ type: "staged", session: terminal, label: SEATS.griffin.id, body: BODY, text: NOTE });
  await until(() => note("Griffin-Goose"), "the staged note");
  const input = await until(() => document.querySelector<HTMLTextAreaElement>(".pane .xterm-helper-textarea"), "the shell's input");
  fireEvent.keyDown(input, { key: "c", keyCode: 67, ctrlKey: true });
  await until(() => !note("Griffin-Goose"), "the note to go");
});
