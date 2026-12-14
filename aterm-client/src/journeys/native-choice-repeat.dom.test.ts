// COI-4462: Claude Code 2.1.341's three-question dialog on the card. Each question is
// asked once, and one tap or one Cancel ends it. The scene draws the real captures.
import { afterEach, expect, it } from "vitest";
import { ClaudeAsk341, TRIO } from "../testing/scenes.ts";
import { card, fireEvent, pause, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
let watch: MutationObserver | undefined;
afterEach(() => {
  watch?.disconnect();
  return bed.stop();
});

const imp = SEATS.imp.id;
const heading = (): string => (card() ? (within(card()!).queryByRole("heading")?.textContent ?? "") : "");
const asking = (name: RegExp) => until(() => name.test(heading()), `the ${name} question`);
const button = (name: RegExp, what: string) => until(() => card() && within(card()!).queryByRole("button", { name }), what);

/** Each time a question comes up on the card, in order. A returned card counts again. */
function appearances(): string[] {
  const seen: string[] = [];
  let up = "";
  const note = () => {
    const now = /banner/.test(heading()) ? "colour" : /river/.test(heading()) ? "rivers" : /airship/.test(heading()) ? "cargo" : /Purple|After/.test(heading()) ? "review" : "";
    if (now !== up && now !== "") seen.push(now);
    up = now;
  };
  watch = new MutationObserver(note);
  watch.observe(document.body, { subtree: true, childList: true, characterData: true });
  return seen;
}

async function open(): Promise<{ dialog: ClaudeAsk341; seen: string[] }> {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  const seen = appearances();
  const dialog = new ClaudeAsk341(TRIO);
  bed.mock.setScene(imp, dialog);
  await asking(/new banner/);
  return { dialog, seen };
}

it("shows each question once, the typed answer included", async () => {
  const { dialog, seen } = await open();
  fireEvent.click(await button(/Purple/, "Purple"));
  await asking(/river on the sample map/);
  fireEvent.click(await button(/something else/i, "the typed row"));
  // The old card sent Enter at the empty row, vanished, and asked again 3 seconds later.
  const box = () => card() && (within(card()!).queryByRole("textbox") as HTMLInputElement | null);
  await until(() => box() || seen.filter((each) => each === "rivers").length > 1, "a text box, or the question again");
  expect(seen).toEqual(["colour", "rivers"]);
  fireEvent.input(box()!, { target: { value: "both, later" } });
  fireEvent.submit(box()!.closest("form")!);
  await asking(/airship/);
  fireEvent.click(await button(/After launch/, "After launch"));
  const submit = await button(/Submit answers/, "Submit answers");
  expect(within(card()!).getAllByRole("button", { name: /Cancel/ })).toHaveLength(1);
  fireEvent.click(submit);
  await until(() => !card(), "the card to go");
  // Past the 3 seconds an unanswered card takes to come back.
  await pause(3500);
  expect(card()).toBeNull();
  expect(dialog.answers).toEqual(["Purple", "both, later", "After launch"]);
  expect(seen).toEqual(["colour", "rivers", "cargo", "review"]);
}, 20_000);

it("names the question's place in the dialog, without the tab bar in its words", async () => {
  await open();
  await until(() => within(card()!).queryByText("Question 1 of 3"), "the progress line");
  expect(heading()).not.toMatch(/Ask|Submit|│/);
  fireEvent.click(await button(/Purple/, "Purple"));
  await until(() => card() && within(card()!).queryByText("Question 2 of 3"), "the second place");
  expect(within(card()!).getByRole("button", { name: "Colour, answered" })).toBeTruthy();
});

it("ends the card with one Cancel", async () => {
  const { dialog, seen } = await open();
  fireEvent.click(await button(/^Cancel$/, "Cancel"));
  await until(() => !card(), "the card to go");
  await pause(3500);
  expect(card()).toBeNull();
  expect(dialog.phase).toBe("cancelled");
  expect(seen).toEqual(["colour"]);
}, 20_000);

// COI-4794: a filled typed row reads as a new menu, so only the wait keeps the card away.
/** Opens the rivers question, with every later key landing through `link`. */
async function toTypedRow(link: (land: () => void, data: string) => void) {
  const { dialog } = await open();
  fireEvent.click(await button(/Purple/, "Purple"));
  await asking(/river on the sample map/);
  const land = dialog.input.bind(dialog);
  dialog.input = (data) => {
    link(() => void (land(data) && bed.mock.setScene(imp, dialog)), data);
    return false;
  };
  fireEvent.click(await button(/something else/i, "the typed row"));
  const box = await until(() => card() && (within(card()!).queryByRole("textbox") as HTMLInputElement | null), "a text box");
  fireEvent.input(box, { target: { value: "both, later" } });
  fireEvent.submit(box.closest("form")!);
  return dialog;
}

it("keeps a typed answer's card away while a slow link draws the keys", async () => {
  const dialog = await toTypedRow((land) => void setTimeout(land, 1500));
  const returned: string[] = [];
  watch = new MutationObserver(() => {
    if (/river/.test(heading())) returned.push(heading());
  });
  await until(() => !card(), "the card to go");
  watch.observe(document.body, { subtree: true, childList: true, characterData: true });
  await asking(/airship/);
  expect(returned, "the answered question came back").toEqual([]);
  expect(dialog.answers.slice(0, 2)).toEqual(["Purple", "both, later"]);
}, 20_000);

it("brings the card back when the typed answer's Enter never lands", async () => {
  await toTypedRow((land, data) => void (data === "\r" || land()));
  await until(() => !card(), "the card to go");
  await pause(3500);
  expect(heading()).toMatch(/river/);
  expect(within(card()!).getByRole("button", { name: /both, later/ })).toBeTruthy();
}, 20_000);
