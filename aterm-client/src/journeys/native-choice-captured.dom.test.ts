// Replay each real Claude Code capture and ask if it becomes a card, one test a screen.
// A capture is fixed width and does not reflow. The 134 and 120 column ones need a
// terminal that reports its width, which no layout means is not here.
import { afterEach, expect, it } from "vitest";
import { captured } from "../testing/scenes.ts";
import { card, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

async function show(file: string, version = "2.1.318"): Promise<void> {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(SEATS.imp.id, captured(`claude-${version}-${file}`));
}
const heading = (name: RegExp) => until(() => card() && within(card()!).queryByRole("heading", { name }), `the ${name} heading`);
const button = (name: RegExp, what: string) => until(() => card() && within(card()!).queryByRole("button", { name }), what);

it("makes a card of the first question of three", async () => {
  await show("72-01-q1");
  await heading(/accent color/);
});

it("makes a card of a single question", async () => {
  await show("72-20-single-q");
  await heading(/accent color/);
});

it("gives a multi-select its Next button, and knows it is a multi-select", async () => {
  await show("72-03-after-enter-q2");
  await button(/^Next$/, "Next on the card");
  await until(() => card() && within(card()!).queryByText(/Pick any/), "the card to know it is a multi-select");
});

it("keeps the card when the cursor reaches Next", async () => {
  await show("72-05-q2-cursor-on-next");
  await until(card, "the card");
});

it("shows Submit answers on the review screen, which has no footer", async () => {
  await show("72-09-after-q3-enter");
  await button(/Submit answers/, "Submit answers");
});

// COI-4044: a question with previews draws a box beside its options, on the same rows.
it("makes a card of a question with previews, focus on Chat about this", async () => {
  await show("80-preview-chat-row", "2.1.332");
  await heading(/blip is in flight/);
  await button(/^Hold, then send \(Recommended\)$/, "the recommended option");
});

// COI-4419: 2.1.341 prints its footer in lowercase, and it has to stay a card.
it.each([
  ["80-single", "2.1.340", /Which store/],
  ["80-single", "2.1.341", /Which store/],
  ["44-multi-select", "2.1.341", /Which fruit/],
])("makes a card with Cancel of %s from %s", async (file, version, question) => {
  await show(file, version);
  await heading(question);
  await button(/^Cancel$/, "Cancel on the card");
});
