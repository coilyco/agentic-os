// COI-3865: beside the seat, a question is pinned atop the side panel, so the terminal is
// uncovered and a file the seat focused stays in view under it. One menu button picks
// the tab at every width (COI-4144). The host's frames are scripted here.
// Where the file sits under the question and what fits at 320px are layout, so not here.
import { readFileSync } from "node:fs";
import { afterEach, expect, it } from "vitest";
import { fireEvent, screen, SEATS, startBed, until, within, type Bed, type Device } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const picture = { name: "frame2.jpg", mime: "image/jpeg", kind: "image" as const, bytes: readFileSync(`${import.meta.dirname}/../../testbed/fixtures/media/frame2.jpg`) };
const ask = (id: string, question = "Which frame goes on the sticker?") => ({
  type: "ask",
  ask: { id, session: imp, header: "Sticker", question, options: [{ label: "This one", description: "" }, { label: "Another", description: "" }], allow_other: false, multi: false },
});
const QUESTION = "Which frame goes on the sticker?";
const pinned = () => document.querySelector<HTMLElement>("aside.panel .question");
const overTerminal = () => document.querySelector<HTMLElement>('.overlay[data-card="daemon"]');
const switcher = () => document.querySelector<HTMLElement>("#side-switch");

async function open(device: Device, options: Parameters<typeof startBed>[0] = {}): Promise<void> {
  bed = await startBed({ device, media: true, ...options });
  await bed.openSeat(SEATS.imp);
}

it("pins a question atop the side panel beside the seat, opening it, and leaves the terminal uncovered", async () => {
  await open("desktop");
  expect(document.querySelector("aside.panel")).toBeNull();
  bed.mock.push(ask("pinned"));
  await until(() => pinned()?.textContent?.includes(QUESTION), "the panel opened on the question");
  expect(overTerminal(), "a card over the terminal").toBeNull();
  fireEvent.click(within(pinned()!).getByRole("button", { name: /This one/ }));
  await until(() => bed.mock.answers.at(-1)?.ask_id === "pinned", "the answer");
  await until(() => !pinned(), "the question to go");
});

it("never hides a waiting question when the panel closes: it goes back over the terminal", async () => {
  await open("desktop");
  bed.mock.push(ask("closed"));
  await until(pinned, "the pinned question");
  fireEvent.click(screen.getByRole("button", { name: "Close the side panel" }));
  await until(() => overTerminal()?.textContent?.includes(QUESTION), "the card over the terminal");
});

it("keeps the file a seat focused in view under its question", async () => {
  await open("desktop");
  bed.mock.shareMedia(imp, picture, { focus: true });
  bed.mock.push(ask("with-file"));
  await until(() => pinned()?.textContent?.includes(QUESTION), "the question");
  const files = await until(() => screen.queryByRole("region", { name: "Files Imp-Dragonfly shared" }), "the files");
  await until(() => within(files).queryByRole("img", { name: "frame2.jpg" }), "the focused file");
  const [question, file] = [pinned()!, files];
  // The question comes first in the panel, the file after it.
  expect(question.compareDocumentPosition(file) & Node.DOCUMENT_POSITION_FOLLOWING, "the file under the question").toBeTruthy();
});

it("keeps a question's card over the terminal on a phone, with nothing pinned in the sheet", async () => {
  await open("phone");
  bed.mock.push(ask("phone"));
  await until(() => overTerminal()?.textContent?.includes(QUESTION), "the card");
  expect(pinned(), "a pinned question").toBeNull();
});

it("picks the tab from one menu the keyboard can drive, in a narrow panel beside the seat", async () => {
  bed = await startBed({ device: "desktop", media: true });
  localStorage.setItem("aterm.side-width.v1", "280");
  await bed.openSeat(SEATS.imp);
  bed.mock.shareMedia(imp, picture);
  bed.mock.push(ask("narrow"));
  await until(switcher, "the one menu button");
  expect(document.querySelectorAll("aside.panel [role=tab]"), "a row of tabs").toHaveLength(0);
  fireEvent.click(switcher()!);
  const menu = await until(() => screen.queryByRole("menu", { name: "Side panel views" }), "the menu");
  expect(within(menu).getAllByRole("menuitemradio")).toHaveLength(5);
  fireEvent.click(within(menu).getByRole("menuitemradio", { name: /Views/ }));
  await until(() => !screen.queryByRole("menu", { name: "Side panel views" }), "the menu to go");
  expect(switcher()!.textContent).toContain("Views");
  expect(document.querySelector("#side-panel")!.getAttribute("data-tab")).toBe("views");
  // The keyboard: Enter opens, Arrow moves, Enter picks, and focus returns to the button.
  switcher()!.focus();
  fireEvent.click(switcher()!);
  const again = await until(() => screen.queryByRole("menu", { name: "Side panel views" }), "the menu again");
  fireEvent.keyDown(again, { key: "ArrowDown" });
  // A native Enter on a focused item is a click.
  fireEvent.click(document.activeElement as HTMLElement);
  await until(() => document.querySelector("#side-panel")?.getAttribute("data-tab") === "browser", "the next tab");
  expect(document.activeElement, "focus returns to the menu button").toBe(switcher());
  fireEvent.click(switcher()!);
  const last = await until(() => screen.queryByRole("menu", { name: "Side panel views" }), "the menu once more");
  fireEvent.keyDown(last, { key: "Escape" });
  await until(() => !screen.queryByRole("menu", { name: "Side panel views" }), "Escape to put the menu away");
  expect(document.querySelector("aside.panel"), "the panel was left open").toBeTruthy();
});
