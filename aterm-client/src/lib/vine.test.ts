import { describe, expect, it } from "vitest";
import { HALFWAY, JASMINE, POTHOS, blend, grow } from "./vine";

const cos = (degrees: number) => Math.cos((degrees * Math.PI) / 180);

describe("grow", () => {
  it("is the same vine for the same seed, and another for another", () => {
    expect(grow({ seed: 7, length: 900 })).toBe(grow({ seed: 7, length: 900 }));
    expect(grow({ seed: 7, length: 900 }).stems[0]!.d).not.toBe(grow({ seed: 8, length: 900 }).stems[0]!.d);
  });

  it("keeps every leaf inside the room on its side", () => {
    for (const seed of [1, 2, 3, 128558]) {
      const vine = grow({ seed, length: 2000, reach: 13, reachStart: 11 });
      for (const leaf of vine.leaves) {
        const tip = leaf.x + leaf.length * cos(leaf.angle);
        expect(tip).toBeLessThanOrEqual(13.5);
        expect(tip).toBeGreaterThanOrEqual(-11.5);
      }
    }
  });

  it("puts every leaf on one side when the other has text", () => {
    for (const leaf of grow({ seed: 8983, length: 2000, sides: "end" }).leaves) expect(cos(leaf.angle)).toBeGreaterThan(0);
    for (const leaf of grow({ seed: 8983, length: 2000, sides: "start" }).leaves) expect(cos(leaf.angle)).toBeLessThan(0);
  });

  it("spaces its leaves unevenly and varies their size, so it never reads as a stripe", () => {
    const leaves = grow({ seed: 3898, length: 2000, sides: "end" }).leaves;
    const ys = leaves.map((leaf) => Math.round(leaf.y));
    expect(leaves.length).toBeGreaterThan(40);
    expect(new Set(ys.slice(1).map((y, i) => y - ys[i]!)).size).toBeGreaterThan(10);
    const lengths = leaves.map((leaf) => leaf.length);
    expect(Math.max(...lengths) / Math.min(...lengths)).toBeGreaterThan(1.8);
  });

  it("grows lime new growth only toward the tip", () => {
    for (const leaf of grow({ seed: 41, length: 1200 }).leaves) if (leaf.at < 0.7) expect(leaf.young).toBe(0);
  });

  it("sits between the pothos and the jasmine", () => {
    const half = blend(POTHOS, JASMINE, 0.5);
    expect(half.internode[0]).toBe((POTHOS.internode[0] + JASMINE.internode[0]) / 2);
    expect(half.leaf[1]).toBe((POTHOS.leaf[1] + JASMINE.leaf[1]) / 2);
    expect(HALFWAY.cord).toBeGreaterThan(JASMINE.cord);
    expect(HALFWAY.cord).toBeLessThan(POTHOS.cord);
  });
});
