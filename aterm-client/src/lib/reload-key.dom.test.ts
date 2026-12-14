import { expect, it } from "vitest";
import { isReloadKey } from "./reload-key";

const press = (init: KeyboardEventInit, inside = "div") => {
  const host = document.createElement("div");
  host.className = inside;
  const event = new KeyboardEvent("keydown", { key: "r", ...init });
  Object.defineProperty(event, "target", { value: host });
  return isReloadKey(event);
};

it("takes Ctrl+R outside a terminal, and leaves Cmd+R to the menu", () => {
  expect(press({ metaKey: true })).toBe(false);
  expect(press({ ctrlKey: true })).toBe(true);
  expect(press({ ctrlKey: true }, "xterm"), "the shell's history search").toBe(false);
  expect(press({ ctrlKey: true, shiftKey: true })).toBe(false);
  expect(press({})).toBe(false);
});
