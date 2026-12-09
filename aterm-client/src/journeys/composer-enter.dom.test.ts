// COI-3514: on a touch device the keyboard's return key makes a newline and Send sends.
// A desktop keeps Enter to send and Shift+Enter for a newline.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, sentTo, startBed, typeInto, until, type Bed } from "./bed.ts";
import { SEATS } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());
const send = () => document.querySelector<HTMLButtonElement>("form.composer button.primary")!;

it("on a phone Enter makes a newline, and Send sends the lines", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  expect(composer().getAttribute("enterkeyhint"), "the return key still shows a send arrow").toBe("enter");
  typeInto(composer(), "line one\nline two\nline three");
  // Not prevented, so the field takes the newline itself.
  expect(fireEvent.keyDown(composer(), { key: "Enter" }), "Enter was taken from the field").toBe(true);
  expect(sentTo(bed), "Enter sent a half-written message").toBe("");
  await until(() => !send().disabled, "Send to take a tap");
  fireEvent.click(send());
  await until(() => sentTo(bed).includes("line one"), "the lines");
  expect(sentTo(bed)).toContain("line three");
  await until(() => composer().value === "", "the field to clear");
});

it("on a phone sends dictation that lands in chunks, whole", async () => {
  bed = await startBed({ device: "phone" });
  await bed.openSeat(SEATS.imp);
  for (const chunk of ["tell the seat ", "to run the gate ", "and report"]) typeInto(composer(), composer().value + chunk);
  await until(() => !send().disabled, "Send to take a tap");
  fireEvent.click(send());
  await until(() => sentTo(bed).includes("tell the seat to run the gate and report"), "the whole text");
});

it("on a desktop Enter sends and Shift+Enter makes a newline", async () => {
  bed = await startBed();
  await bed.openSeat(SEATS.imp);
  expect(composer().getAttribute("enterkeyhint")).toBe("send");
  typeInto(composer(), "first\nsecond");
  expect(fireEvent.keyDown(composer(), { key: "Enter", shiftKey: true }), "Shift+Enter was taken").toBe(true);
  expect(sentTo(bed)).toBe("");
  expect(fireEvent.keyDown(composer(), { key: "Enter" }), "Enter did not send").toBe(false);
  await until(() => sentTo(bed).includes("first"), "the message");
  expect(sentTo(bed)).toContain("second");
});
