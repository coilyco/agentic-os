// COI-4135: an icon button's words show to a mouse and a keyboard, and never to a finger.
import { afterEach, beforeEach, expect, it } from "vitest";
import { tip } from "./tip";

let button: HTMLButtonElement;
let action: ReturnType<typeof tip>;
const words = () => document.querySelector(".tip")?.textContent ?? null;
// jsdom has no PointerEvent, and the pointer's type is all the action reads.
const point = (type: string, pointerType: string, on: EventTarget = button) => on.dispatchEvent(Object.assign(new Event(type), { pointerType }));
const press = (key: string) => button.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true }));

beforeEach(() => {
  button = document.body.appendChild(document.createElement("button"));
  action = tip(button, "Reopen Dead-1");
});
afterEach(() => {
  action.destroy();
  button.remove();
});

it("shows its words under a mouse, hidden from a screen reader, and drops them on the way out", () => {
  point("pointerenter", "mouse");
  expect(words()).toBe("Reopen Dead-1");
  expect(document.querySelector(".tip")?.getAttribute("aria-hidden")).toBe("true");
  point("pointerleave", "mouse");
  expect(words()).toBeNull();
});

it("shows nothing to a finger, on the touch or on the focus that follows it", () => {
  point("pointerenter", "touch");
  point("pointerdown", "touch");
  button.focus();
  expect(words()).toBeNull();
});

it("stays quiet when something else focuses it after a click, as a dialog does on open", () => {
  const opener = document.body.appendChild(document.createElement("button"));
  point("pointerdown", "mouse", opener);
  button.focus();
  expect(words()).toBeNull();
  opener.remove();
});

it("shows its words on keyboard focus, and Escape or leaving takes them down", () => {
  press("Tab");
  button.focus();
  expect(words()).toBe("Reopen Dead-1");
  press("Escape");
  expect(words()).toBeNull();
  button.blur();
  button.focus();
  expect(words()).toBe("Reopen Dead-1");
  button.blur();
  expect(words()).toBeNull();
});

it("follows new words while shown, and leaves with its button", () => {
  point("pointerenter", "mouse");
  action.update("Copied");
  expect(words()).toBe("Copied");
  action.destroy();
  expect(words()).toBeNull();
});
