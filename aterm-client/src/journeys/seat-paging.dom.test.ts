// COI-3946: Ctrl+Tab and Ctrl+Shift+Tab (Cmd+Shift+] and [ on a Mac) page through seats
// in the Seats view's order, wrapping. Shift+Tab stays the terminal's, and drafts stay.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, pause, screen, SEATS, sentTo, startBed, typeAndKeep, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const seats = () => screen.queryByRole("region", { name: "Seats" });
const heading = (name: string) => screen.queryByRole("heading", { level: 1, name });
const press = (init: KeyboardEventInit, target: Element = document.body) => fireEvent.keyDown(target, init);
const next = () => press({ key: "Tab", ctrlKey: true });
const back = () => press({ key: "Tab", ctrlKey: true, shiftKey: true });

/** The Seats view's order, read off its rows, so the journey never restates it. */
async function order(): Promise<string[]> {
  bed = await startBed();
  await bed.load();
  fireEvent.click(await bed.host());
  const home = await until(seats, "the overview");
  const rows = () => [...home.querySelectorAll(".row .name")].map((name) => name.textContent ?? "");
  await until(() => rows().length >= 3, "enough seats to wrap");
  // The host's list settles a moment after it connects, and the order moves with it.
  let seen = rows().join("|");
  for (let again = 0; again < 20; again++) {
    await pause(150);
    const now = rows().join("|");
    if (now === seen && again > 3) break;
    seen = now;
  }
  return rows();
}
const on = (name: string) => until(() => heading(name), `${name}'s seat`);

it("pages forward and back in the Seats order, wraps at both ends, and says where it landed", async () => {
  const names = await order();
  const last = names.length - 1;
  next();
  await on(names[0]!);
  await until(() => screen.queryAllByRole("status").some((s) => s.textContent?.includes(`${names[0]}, 1 of ${names.length}`)), "where it landed");
  next();
  await on(names[1]!);
  back();
  back();
  await on(names[last]!);
  press({ key: "}", code: "BracketRight", metaKey: true, shiftKey: true });
  await on(names[0]!);
  press({ key: "{", code: "BracketLeft", metaKey: true, shiftKey: true });
  await on(names[last]!);
});

it("pages from a focused terminal, and leaves Shift+Tab to the seat", async () => {
  const names = await order();
  next();
  await on(names[0]!);
  const field = await until(() => document.querySelector<HTMLElement>(".xterm-helper-textarea"), "the terminal's input");
  field.focus();
  press({ key: "Tab", code: "Tab", keyCode: 9, shiftKey: true }, field);
  const first = Object.values(SEATS).find((seat) => seat.name === names[0])!;
  await until(() => sentTo(bed, first).includes("\x1b[Z"), "the seat to get Shift+Tab");
  expect(heading(names[0]!), "Shift+Tab paged").toBeTruthy();
  next();
  await on(names[1]!);
  expect(sentTo(bed, first), "Ctrl+Tab reached the seat").not.toContain("\t");
});

it("keeps a draft with its seat across a page away and back", async () => {
  const names = await order();
  next();
  await on(names[0]!);
  await typeAndKeep(await until(composer, "the composer"), "half a thought");
  next();
  await on(names[1]!);
  expect(composer().value, "the next seat starts empty").toBe("");
  back();
  await on(names[0]!);
  await until(() => composer()?.value === "half a thought", "the draft to come back");
});
