// COI-3259: a dialog taller than the seat's screen. Real Claude Code 2.1.318 at 34 by 20.
// The top scrolls away for good and no scrollback keeps it. See the choices reference.
import { afterEach, expect, it } from "vitest";
import { captured } from "../../testbed/scenes.ts";
import { card, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const HIGHLIGHT_OFF = "claude-2.1.318-34x20-multi-highlight-off-screen";
const TOP_OFF = "claude-2.1.318-34x20-multi-top-off-screen";

const show = async (file: string, device: "desktop" | "phone") => {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  // A capture cannot redraw taller, so the PTY is held as a raw client holds it.
  bed.mock.capRows(SEATS.imp.id, bed.mock.boxOf(SEATS.imp.id)!.rows);
  bed.mock.setScene(SEATS.imp.id, captured(file));
};
const inCard = (find: (root: HTMLElement) => HTMLElement | null, what: string) => until(() => card() && find(card()!), what);
const button = (name: RegExp) => inCard((root) => within(root).queryByRole("button", { name }), `the ${name} button`);
const click = (element: HTMLElement) => element.click();

it.each(["desktop", "phone"] as const)("the highlight is above the screen: a card says so, on a %s", async (device) => {
  await show(HIGHLIGHT_OFF, device);
  await inCard((root) => (/first 2 options are off the top/.test(root.textContent ?? "") ? root : null), "the card to say options are off the top");
  await button(/Move highlight down/);
});

it("moving the highlight down is one arrow typed into the seat", async () => {
  await show(HIGHLIGHT_OFF, "desktop");
  click(await button(/Move highlight down/));
  await until(() => bed.mock.typed(SEATS.imp.id).join("") === "\x1b[B", "one down arrow");
});

it("the first options are off the screen: the card names how many and offers the rest", async () => {
  await show(TOP_OFF, "desktop");
  await inCard((root) => (/first 2 options are off the top/.test(root.textContent ?? "") ? root : null), "the card to say how many are off");
  await button(/Frontier/);
  expect(within(card()!).queryByRole("button", { name: /Qwen/ }), "an option nobody can read was invented").toBeNull();
});

it("ticking a visible option moves from the highlight and not from a guess", async () => {
  await show(TOP_OFF, "desktop");
  const frontier = await button(/Frontier/);
  expect(frontier.getAttribute("aria-pressed")).toBe("false");
  click(frontier);
  click(await button(/^Submit/));
  // The highlight is on Frontier: tick it in place, then Submit is two rows down.
  await until(() => JSON.stringify(bed.mock.typed(SEATS.imp.id)) === JSON.stringify(["\r", "\x1b[B\x1b[B", "\r"]), "the three keys");
});

it("a single-select whose highlight is above the screen answers by the number Claude printed", async () => {
  await show("claude-2.1.318-34x20-single-highlight-off-screen", "desktop");
  await inCard((root) => (/first option is/.test(root.textContent ?? "") ? root : null), "the card to say an option is off the screen");
  expect((await button(/Something else/)).hasAttribute("disabled"), "typing needs the highlight on the row").toBe(true);
  click(await button(/Black/));
  // Black is printed as 3. Claude Code answers on the digit wherever the highlight is.
  await until(() => JSON.stringify(bed.mock.typed(SEATS.imp.id)) === JSON.stringify(["3"]), "the digit 3");
  await until(() => !card(), "the answered card to close");
});
