// An Enter that picks from the list over the composer only inserts. The next Enter sends.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, screen, sentTo, startBed, typeInto, until, SEATS, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it.each([
  { list: "Live sessions", typed: "ask @eng-pl", picked: `ask ${SEATS.beetle.id} ` },
  { list: "Emoji", typed: "done :sparkl", picked: "done ✨ " },
])("Enter on the $list list inserts and sends nothing", async ({ list, typed, picked }) => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  typeInto(composer(), typed);
  await until(() => screen.queryByRole("listbox", { name: list }), "the list");

  fireEvent.keyDown(composer(), { key: "Enter" });
  await until(() => composer().value === picked, "the pick in the field");
  expect(screen.queryByRole("listbox", { name: list })).toBeNull();
  expect(sentTo(bed), "the picking Enter sent the draft").toBe("");

  fireEvent.keyDown(composer(), { key: "Enter" });
  await until(() => sentTo(bed).includes(picked.trim()), "the message");
});
