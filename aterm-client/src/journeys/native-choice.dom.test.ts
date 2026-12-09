// Claude Code draws its own AskUserQuestion menu and the client makes a card.
import { afterEach, expect, it } from "vitest";
import { ACCENT, ClaudeAsk, MULTI } from "../../testbed/scenes.ts";
import { card, fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const press = async (name: RegExp | string, exact = false) =>
  fireEvent.click(await until(() => card() && within(card()!).queryByRole("button", { name, exact }), `the ${name} button`));
const heading = (name: RegExp) => until(() => card() && within(card()!).queryByRole("heading", { name }), `the ${name} heading`);
const text = (words: string | RegExp) => until(() => card() && within(card()!).queryByText(words), `"${words}"`);

async function ask(questions: ConstructorParameters<typeof ClaudeAsk>[0]): Promise<ClaudeAsk> {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  const dialog = new ClaudeAsk(questions);
  bed.mock.setScene(SEATS.imp.id, dialog);
  await until(card, "the card");
  return dialog;
}

it("answers one native question", async () => {
  const dialog = await ask([ACCENT]);
  await press(/Teal/);
  await until(() => dialog.phase === "done", "the answer to reach the seat");
  expect(dialog.answers).toEqual(["Teal"]);
  await until(() => !card(), "the card to go");
});

it("types something on a native question", async () => {
  const dialog = await ask([ACCENT]);
  await press(/Something else/);
  const own = await screen.findByLabelText("Your own answer");
  fireEvent.input(own, { target: { value: "Cedar" } });
  await until(() => !(within(card()!).getByRole("button", { name: "Answer" }) as HTMLButtonElement).disabled, "Answer to take a tap");
  await press("Answer");
  await until(() => dialog.phase === "done", "the answer to reach the seat");
  expect(dialog.answers).toEqual(["Cedar"]);
});

// COI-3243 bugs 2 and 3: three questions, a multi-select with a Next row, then Submit.
// Every screen on the way must stay a card.
it("answers three native questions to the end", async () => {
  const dialog = await ask(MULTI);
  await press(/Teal/);
  await heading(/routes/);
  await press(/Qwen/);
  await press(/^Next$/);
  await heading(/name/);
  await press(/Fern/);
  await press(/Submit answers/);
  await until(() => dialog.phase === "done", "the answers to reach the seat");
  expect(dialog.answers).toEqual(["Teal", "Qwen", "Fern"]);
});

it("opens a text box for something else in a multi-select", async () => {
  await ask(MULTI);
  await press(/Purple/);
  await heading(/routes/);
  await press(/Something else/);
  await screen.findByLabelText("Your own answer");
});

// Kai, 2026-11-04: the dialog's tab bar is plain text, and she expects real buttons.
it("shows the question tabs as buttons, and says which question it is", async () => {
  await ask(MULTI);
  for (const header of ["Accent", "Routes", "Name", "Submit"]) {
    await until(() => within(card()!).queryByRole("button", { name: new RegExp(header) }), `${header} as a button`);
  }
  await text("Question 1 of 3");
});

it("goes to a question and back from its tab, and Submit goes to the review", async () => {
  await ask(MULTI);
  const tab = (name: RegExp) => within(within(card()!).getByRole("group", { name: "Questions" })).getByRole("button", { name });
  fireEvent.click(tab(/Routes/));
  await heading(/routes/);
  await text("Question 2 of 3");
  expect(tab(/Routes/).getAttribute("aria-current")).toBe("step");
  fireEvent.click(tab(/Accent/));
  await text("Question 1 of 3");
  fireEvent.click(tab(/Submit/));
  await text("Review");
  await until(() => within(card()!).queryByRole("button", { name: /Submit answers/ }), "Submit answers");
  fireEvent.click(tab(/Name/));
  await text("Question 3 of 3");
});

it("marks an answered question on its tab", async () => {
  await ask(MULTI);
  await press(/Teal/);
  await text("Question 2 of 3");
  await until(() => within(card()!).queryByRole("button", { name: "Accent, answered" }), "the Accent tab, answered");
  expect(within(card()!).getByRole("button", { name: "Routes", exact: true })).toBeTruthy();
});
