// COI-3533: the words in a seat's message box outlive a closed app, per seat, for a day.
import { afterEach, expect, it } from "vitest";
import { composer, pause, SEATS, startBed, typeAndKeep, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

it("brings back the words typed to a seat after the page is reopened", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  await typeAndKeep(composer(), "Ask Beetle-Ox whether the gate is green");
  await bed.reopenSeat(SEATS.imp);
  await until(() => composer().value === "Ask Beetle-Ox whether the gate is green", "the draft waiting in its seat");
});

it("keeps a draft with its seat, and an emptied box stays empty", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  await typeAndKeep(composer(), "for Imp only");
  await bed.reopenSeat(SEATS.imp);
  await until(() => composer().value === "for Imp only", "the draft");
  await typeAndKeep(composer(), "");
  await bed.reopenSeat(SEATS.imp);
  await pause(300);
  expect(composer().value, "an emptied box is not brought back").toBe("");
  await typeAndKeep(composer(), "still for Imp");
  await bed.switchSeat(SEATS.beetle);
  await until(() => document.querySelector(".session h1")?.textContent?.includes(SEATS.beetle.name), "the other seat");
  expect(composer().value, "another seat starts empty").toBe("");
  await bed.switchSeat(SEATS.imp);
  await until(() => composer().value === "still for Imp", "the first seat's words");
});

it("does not bring back a draft more than a day old, since its seat name may be another seat's", async () => {
  bed = await startBed();
  const old = Date.now() - 25 * 60 * 60 * 1000;
  localStorage.setItem("aterm.drafts.v1", JSON.stringify({ [`local/${SEATS.imp.id}`]: { text: "stale words", at: old } }));
  await bed.openSeat(SEATS.imp);
  await pause(300);
  expect(composer().value).toBe("");
});
