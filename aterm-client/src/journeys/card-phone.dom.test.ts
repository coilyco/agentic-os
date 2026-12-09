// COI-3320 item 1: on a phone the card can fold to a bar. The share of the screen it
// leaves, the hint's fit and the card's width are layout, which jsdom does not draw.
import { afterEach, expect, it } from "vitest";
import { card, fireEvent, SEATS, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const long = "A description long enough to wrap to a second line on a phone, as Claude Code's often do.";
const ask = {
  type: "ask",
  ask: {
    id: "phone-1",
    session: SEATS.imp.id,
    header: "Accent",
    question: "Which accent color should the client use for the active seat?",
    options: ["Purple", "Teal", "Black", "Gold"].map((label) => ({ label, description: long })),
    allow_other: true,
    multi: false,
  },
};

async function shown(device: "desktop" | "phone") {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
  bed.mock.push(ask);
  return within(await until(card, "the card"));
}

it("Hide question folds the card to its question, and Show question brings it back", async () => {
  const open = await shown("phone");
  expect(open.getByRole("button", { name: /Purple/ })).toBeTruthy();
  fireEvent.click(open.getByRole("button", { name: "Hide question" }));
  await until(() => !open.queryByRole("button", { name: /Purple/ }), "the options to fold away");
  open.getByRole("heading", { name: /accent color/ });
  fireEvent.click(open.getByRole("button", { name: "Show question" }));
  await until(() => open.queryByRole("button", { name: /Purple/ }), "the options to come back");
});

it("a desktop card has no fold button", async () => {
  const open = await shown("desktop");
  expect(open.queryByRole("button", { name: /Hide question/ })).toBeNull();
});
