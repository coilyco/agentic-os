import { describe, expect, it } from "vitest";
import { pageStep, pageTo } from "./seat-paging";

const keys = (over: Partial<KeyboardEvent>) => ({ key: "", code: "", ctrlKey: false, metaKey: false, shiftKey: false, altKey: false, ...over });

describe("pageStep", () => {
  it("reads Ctrl+Tab forward and Ctrl+Shift+Tab back", () => {
    expect(pageStep(keys({ key: "Tab", ctrlKey: true }))).toBe(1);
    expect(pageStep(keys({ key: "Tab", ctrlKey: true, shiftKey: true }))).toBe(-1);
  });

  it("reads Cmd+Shift+] and [ by the physical key, since Shift types } and {", () => {
    expect(pageStep(keys({ key: "}", code: "BracketRight", metaKey: true, shiftKey: true }))).toBe(1);
    expect(pageStep(keys({ key: "{", code: "BracketLeft", metaKey: true, shiftKey: true }))).toBe(-1);
  });

  it("leaves plain Shift+Tab, Tab, Cmd+[ (Back) and Alt chords alone", () => {
    expect(pageStep(keys({ key: "Tab", shiftKey: true }))).toBeNull();
    expect(pageStep(keys({ key: "Tab" }))).toBeNull();
    expect(pageStep(keys({ key: "[", code: "BracketLeft", metaKey: true }))).toBeNull();
    expect(pageStep(keys({ key: "Tab", ctrlKey: true, altKey: true }))).toBeNull();
  });
});

describe("pageTo", () => {
  const order = ["a", "b", "c"];
  it("steps and wraps at both ends", () => {
    expect(pageTo(order, "a", 1)).toBe("b");
    expect(pageTo(order, "c", 1)).toBe("a");
    expect(pageTo(order, "a", -1)).toBe("c");
  });
  it("from the Seats view, forward opens the first and back the last", () => {
    expect(pageTo(order, null, 1)).toBe("a");
    expect(pageTo(order, null, -1)).toBe("c");
  });
  it("a seat no longer listed starts from the ends, and no seats is nowhere", () => {
    expect(pageTo(order, "gone", 1)).toBe("a");
    expect(pageTo([], "a", 1)).toBeNull();
  });
});
