// A seat's Plain terminal switch (COI-2839): the seat's own screen with no cards over it.
// Keeps per seat on the device. A held composer and a daemon ask stay.
import { afterEach, expect, it } from "vitest";
import { ACCENT, ClaudeAsk } from "../testing/scenes.ts";
import { card, composer, fireEvent, pause, SEATS, startBed, typeInto, until, within, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const imp = SEATS.imp.id;
const click = (element: Element) => fireEvent.click(element);
const row = async () => within(await bed.seatMenu()).getByRole("button", { name: "Plain terminal" });

async function flip(): Promise<void> {
  click(await row());
  await bed.closeSidebar();
}

async function pressed(): Promise<string | null> {
  const button = await row();
  const state = button.getAttribute("aria-pressed");
  await bed.closeSidebar();
  return state;
}

it.each(["desktop", "phone"] as const)("shows the harness menu itself in place of its card, and brings the card back, on a %s", async (device) => {
  bed = await startBed({ device, transcript: true });
  bed.mock.setTranscript(imp, [{ id: "p1", kind: "prompt", text: "Pick an accent." }]);
  await bed.openSeat(SEATS.imp);
  bed.mock.setScene(imp, new ClaudeAsk([ACCENT]));
  await until(card, "the dialog's card");
  expect(await pressed(), "off to begin with").toBe("false");

  await flip();
  await until(() => !card(), "the card to go");
  await pause(600);
  expect(card(), "the card stays away while the menu is still up").toBeNull();
  expect(document.querySelector(".rawscreen")?.getAttribute("aria-hidden"), "the screen is the view").not.toBe("true");
  expect(await pressed(), "the switch says so").toBe("true");

  await flip();
  await until(card, "the card to come back");
  expect(await pressed()).toBe("false");
});

it("holds the choice for the seat it was made on, across a reload, and not for another", async () => {
  bed = await startBed({ device: "phone", transcript: true });
  await bed.openSeat(SEATS.imp);
  await flip();
  expect(localStorage.getItem("aterm.seat-plain.v1")).toBe(JSON.stringify([imp]));

  await bed.reload();
  await bed.openSeat(SEATS.imp);
  expect(await pressed(), "still on after a reload").toBe("true");

  await bed.reopenSeat(SEATS.beetle);
  expect(await pressed(), "the next seat is untouched").toBe("false");
});

it("keeps the composer from typing into the menu while its card is away", async () => {
  bed = await startBed({ device: "phone", transcript: true });
  await bed.openSeat(SEATS.imp);
  await flip();
  bed.mock.setScene(imp, new ClaudeAsk([ACCENT]));
  typeInto(composer(), "hello while you ask");
  await until(() => document.querySelector("form.composer[data-held]"), "the form to say it holds");
  expect(card(), "no card").toBeNull();
  expect(bed.mock.typed(imp).join(""), "nothing typed into the menu").not.toContain("hello while you ask");
});
