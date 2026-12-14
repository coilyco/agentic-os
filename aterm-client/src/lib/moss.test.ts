// COI-4120: the moss is the same on every load, and a taller strip keeps what was drawn.
// How it looks is read on screen, not here.
import { expect, it } from "vitest";
import { mossStars, ROOT } from "./moss";

it("grows the same moss from the same seed, and other moss from another", () => {
  expect(mossStars(390, 128, 7)).toEqual(mossStars(390, 128, 7));
  expect(mossStars(390, 128, 7)).not.toEqual(mossStars(390, 128, 8));
});

it("only adds stars as the strip grows, so typing a new line redraws none", () => {
  const short = mossStars(390, 128, 7);
  expect(mossStars(390, 256, 7).slice(0, short.length)).toEqual(short);
});

it("covers the strip from edge to edge, and no star is cut by its top", () => {
  const stars = mossStars(320, 128, 7);
  expect(Math.min(...stars.map((each) => each.x))).toBeLessThan(0);
  expect(Math.max(...stars.map((each) => each.x))).toBeGreaterThan(320);
  expect(Math.max(...stars.map((each) => each.y))).toBeGreaterThan(128);
  expect(Math.min(...stars.map((each) => each.y - each.r))).toBeGreaterThanOrEqual(0);
  // Solid from ROOT down: the first row reaches it everywhere it is drawn over.
  expect(Math.min(...stars.map((each) => each.y))).toBeLessThan(ROOT);
});
