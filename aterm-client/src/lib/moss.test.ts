// COI-4120: the moss is the same on every load, and a taller strip keeps what was drawn.
// How it looks is read on screen, not here.
import { expect, it } from "vitest";
import { mossStrands, ROOT } from "./moss";

it("grows the same moss from the same seed, and other moss from another", () => {
  expect(mossStrands(390, 128, 7)).toEqual(mossStrands(390, 128, 7));
  expect(mossStrands(390, 128, 7)).not.toEqual(mossStrands(390, 128, 8));
});

it("only adds strands as the strip grows, so typing a new line redraws none", () => {
  const short = mossStrands(390, 128, 7);
  expect(mossStrands(390, 256, 7).slice(0, short.length)).toEqual(short);
});

it("covers the strip from edge to edge, and no stem rises past its top", () => {
  const strands = mossStrands(320, 128, 7);
  expect(Math.min(...strands.map((each) => each.x))).toBeLessThan(6);
  expect(Math.max(...strands.map((each) => each.x))).toBeGreaterThan(314);
  expect(Math.max(...strands.map((each) => each.base))).toBeGreaterThanOrEqual(128);
  expect(Math.min(...strands.map((each) => each.base - each.height - each.star))).toBeGreaterThan(-0.001);
  expect(Math.min(...strands.map((each) => each.base))).toBeGreaterThan(ROOT - 4);
});
