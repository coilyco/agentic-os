// A seat calls ask_choice, a card shows, a person answers it. The durable path.
import { afterEach, expect, it } from "vitest";
import { card, fireEvent, screen, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const ask = {
  type: "ask",
  ask: {
    id: "ask-1",
    session: SEATS.imp.id,
    header: "Scope",
    question: "Should the seat list keep its alerts pinned, or put them behind one button?",
    options: [
      { label: "Pinned", description: "Always visible, takes space." },
      { label: "Behind a button", description: "One tap away." },
    ],
    allow_other: true,
    multi: false,
  },
};

async function shown(): Promise<HTMLElement> {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  bed.mock.push(ask);
  return until(card, "the card");
}

it("answers a choice card, and the card goes", async () => {
  fireEvent.click(within(await shown()).getByRole("button", { name: /Behind a button/ }));
  await expect.poll(() => bed.mock.answers).toEqual([{ ask_id: "ask-1", picks: [1] }]);
  await until(() => !card(), "the card to go");
});

it("answers a choice card with typed text", async () => {
  const open = await shown();
  fireEvent.click(within(open).getByRole("button", { name: /Something else/ }));
  fireEvent.input(await screen.findByLabelText("Your own answer"), { target: { value: "Behind a button, with a count on it" } });
  const answer = await until(() => within(open).queryByRole<HTMLButtonElement>("button", { name: "Answer" }), "Answer");
  await until(() => !answer.disabled, "Answer to take a tap");
  fireEvent.click(answer);
  await expect.poll(() => bed.mock.answers.at(0)?.text).toBe("Behind a button, with a count on it");
  await until(() => !card(), "the card to go");
});
