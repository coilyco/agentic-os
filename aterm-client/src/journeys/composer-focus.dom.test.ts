// COI-3500: with the keyboard up, a tap on Send, Add image or an image's remove button
// must not take focus from the field, or the keyboard closes and the first tap is lost.
// A browser takes focus on the pointer going down, so each control must cancel that.
import { afterEach, expect, it } from "vitest";
import { composer, fireEvent, screen, SEATS, startBed, typeInto, until, type Bed } from "./bed.ts";

let bed: Bed;
afterEach(() => bed.stop());

const PIXEL = Uint8Array.from(atob("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg=="), (c) => c.charCodeAt(0));
const keepsFocus = (control: Element) => fireEvent.mouseDown(control) === false;

async function typing(): Promise<void> {
  bed = await startBed({ device: "phone", images: true });
  await bed.openSeat(SEATS.imp);
  typeInto(composer(), "run the gate again");
}

it("keeps focus in the field when Send is pressed", async () => {
  await typing();
  await until(() => document.querySelector<HTMLButtonElement>("form.composer button.primary:enabled"), "Send");
  expect(keepsFocus(document.querySelector("form.composer button.primary")!), "Send takes focus, so the keyboard closes").toBe(true);
});

it("keeps focus in the field when Add image is pressed", async () => {
  await typing();
  expect(keepsFocus(await screen.findByRole("button", { name: "Add image" })), "Add image takes focus").toBe(true);
});

it("keeps focus in the field when an image's remove button is pressed", async () => {
  await typing();
  const input = await until(() => document.querySelector<HTMLInputElement>('form.composer input[type="file"]'), "the file input");
  Object.defineProperty(input, "files", { value: [new File([PIXEL], "a.png", { type: "image/png" })], configurable: true });
  fireEvent.change(input);
  const remove = await screen.findByRole("button", { name: /Remove image 1/ });
  expect(keepsFocus(remove), "Remove takes focus").toBe(true);
  fireEvent.click(remove);
  await until(() => !screen.queryByRole("button", { name: /Remove image 1/ }), "the chip to go");
});
