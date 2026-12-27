// one tap on a choice-card option selects it. Kai needed two on her Pixel,
// which emulation never reproduced. jsdom has no touch, so this guards what a press does.
import { afterEach, expect, it } from "vitest";
import { card, fireEvent, openCard, SEATS, startBed, type Bed, until, within } from "./bed.ts";
import { ACCENT, ClaudeAsk } from "../testing/scenes.ts";

let bed: Bed;
afterEach(() => bed.stop());

const ask = {
  type: "ask",
  ask: {
    id: "tap-1",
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

async function seat(device: "desktop" | "phone") {
  bed = await startBed({ device });
  await bed.openSeat(SEATS.imp);
}
const option = async (name: RegExp) => within(await openCard()).getByRole("button", { name });

it.each(["desktop", "phone"] as const)("one press on a daemon card's option answers it, on a %s", async (device) => {
  await seat(device);
  bed.mock.push(ask);
  fireEvent.click(await option(/Behind a button/));
  await expect.poll(() => bed.mock.answers, { message: "the first press did not answer" }).toEqual([{ ask_id: "tap-1", picks: [1] }]);
  await until(() => !card(), "the card to go");
});

it("one press on a native question's option answers it", async () => {
  await seat("phone");
  const dialog = new ClaudeAsk([ACCENT]);
  bed.mock.setScene(SEATS.imp.id, dialog);
  fireEvent.click(await option(/Teal/));
  await expect.poll(() => dialog.phase, { message: "the first press did not answer" }).toBe("done");
  expect(dialog.answers).toEqual(["Teal"]);
});

// a press takes focus, the keyboard closes and the layout moves under the tap.
// The card holds the composer's focus by cancelling the press's mousedown.
it("a press on an option leaves focus in the composer, so the keyboard stays", async () => {
  await seat("phone");
  const composer = document.querySelector<HTMLElement>("#composer-input")!;
  bed.mock.push(ask);
  // Opening the card from the notice stack is a tap that moves focus into it.
  // The composer takes it back.
  await openCard();
  composer.focus();
  const behind = await option(/Behind a button/);
  expect(fireEvent.mouseDown(behind), "the press's focus move is cancelled").toBe(false);
  expect(document.activeElement, "focus is still in the composer").toBe(composer);
  fireEvent.click(behind);
  await expect.poll(() => bed.mock.answers).toHaveLength(1);
  expect(document.activeElement?.id).toBe("composer-input");
});
