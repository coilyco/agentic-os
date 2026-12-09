// COI-3514: on a touch device the keyboard's return key makes a newline and Send sends.
// A desktop keeps Enter to send and Shift+Enter for a newline.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, screen, sentTo, startBed, typeInto, until, within, type Bed } from "./bed.ts";
import { SEATS } from "./bed.ts";
import { setEnterSends } from "../lib/enter-sends.svelte";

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

// COI-3515: a per-device switch on the Settings page lets the phone's return key send.
const SEATS_BUTTON = "Settings";
async function openSettings(): Promise<HTMLElement> {
  await bed.reload();
  fireEvent.click(await bed.host());
  const home = await screen.findByRole("region", { name: "Seats" });
  fireEvent.click(within(home).getByRole("button", { name: SEATS_BUTTON }));
  return until(() => screen.queryByRole("region", { name: "Settings" }), "the Settings page");
}

it("on a phone the Settings switch makes Enter send, is off by default, and a desktop has no switch", async () => {
  setEnterSends(false);
  bed = await startBed({ device: "phone" });
  let page = await openSettings();
  const box = () => within(page).getByRole("switch", { name: "Return key sends" }) as HTMLInputElement;
  expect(box().checked, "off until someone turns it on").toBe(false);
  fireEvent.click(box());
  await until(() => localStorage.getItem("aterm.enter-sends.v1") === "1", "the choice kept on this device");

  await bed.reload();
  await bed.openSeat(SEATS.imp);
  expect(composer().getAttribute("enterkeyhint"), "the return key shows a send arrow").toBe("send");
  typeInto(composer(), "sent by the return key");
  expect(fireEvent.keyDown(composer(), { key: "Enter" }), "Enter was taken to send").toBe(false);
  await until(() => sentTo(bed).includes("sent by the return key"), "the message");
  typeInto(composer(), "one\ntwo");
  expect(fireEvent.keyDown(composer(), { key: "Enter", shiftKey: true }), "Shift+Enter still makes a newline").toBe(true);

  page = await openSettings();
  fireEvent.click(box());
  await until(() => localStorage.getItem("aterm.enter-sends.v1") === null, "the choice cleared");
  setEnterSends(false);
  await bed.stop();

  bed = await startBed();
  page = await openSettings();
  expect(within(page).queryByRole("switch", { name: "Return key sends" }), "a desktop has no switch").toBeNull();
});
