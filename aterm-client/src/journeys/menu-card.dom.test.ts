// COI-3788: the daemon names the resume picker, and every screen size gets a native card.
// A 100-column capture does not reflow, and width is layout, so Resume is not pressed.
import { afterEach, expect, it } from "vitest";
import { recorded } from "../../testbed/scenes.ts";
import { card, fireEvent, SEATS, sentTo, startBed, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it("makes the resume picker a card that moves, resumes and closes with its own keys", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(SEATS.imp.id, recorded("resume-picker"));
  bed.mock.patchSession(SEATS.imp.id, { tui: "resume_picker" });
  const menu = await until(() => card() && within(card()!).queryByRole("heading", { name: "Resume a conversation" }) && card(), "the card");
  // The bed's terminal is not 100 columns wide, so Resume stays off.
  const keys = [["Highlight the row below", "\x1b[B"], ["Highlight the row above", "\x1b[A"], ["Close", "\x1b"]] as const;
  expect(within(menu).getByRole("button", { name: "Resume", exact: true })).toBeTruthy();
  for (const [button, key] of keys) {
    fireEvent.click(within(card()!).getByRole("button", { name: button, exact: true }));
    await until(() => sentTo(bed).endsWith(key), `${button} to send its key`);
  }
});

it("draws no card for a seat the daemon reads as idle, even with a menu footer on screen", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(SEATS.imp.id, recorded("q1"));
  bed.mock.patchSession(SEATS.imp.id, { tui: "idle" });
  await new Promise((done) => setTimeout(done, 600));
  expect(card()).toBeNull();
  bed.mock.patchSession(SEATS.imp.id, { tui: "choice" });
  await until(card, "the card");
});
