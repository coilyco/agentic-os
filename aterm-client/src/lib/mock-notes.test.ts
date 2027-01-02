import { expect, it } from "vitest";
import { mockNotes } from "./mock-notes";

it("leaves no notes unless the page asks for them", () => {
  const book = mockNotes("");
  expect(book.on).toBe(false);
  expect(book.list()).toEqual([]);
});

it("?notes=1 leaves a long note and a short one, and dismissing drops only that one", () => {
  const book = mockNotes("?notes=1");
  expect(book.list().map((each) => each.id)).toEqual(["n2", "n1"]);
  expect(book.list()[0]!.text.length).toBeGreaterThan(900);
  expect(book.dismiss("n2").map((each) => each.id)).toEqual(["n1"]);
});
