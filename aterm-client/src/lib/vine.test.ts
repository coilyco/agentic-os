import { describe, expect, it } from "vitest";
import { REACH, SWAY, vinePath } from "./vine";

const at = (transform: string) => {
  const [, x, y, angle] = /translate\(([-\d.]+) ([-\d.]+)\) rotate\(([-\d.]+)\)/.exec(transform)!;
  return { x: Number(x), y: Number(y), angle: Number(angle) };
};

describe("vinePath", () => {
  it("is the same vine for the same seed, and another for another", () => {
    expect(vinePath(7, 900)).toEqual(vinePath(7, 900));
    expect(vinePath(7, 900).stem).not.toBe(vinePath(8, 900).stem);
  });

  it("keeps the stem near the line and every leaf within reach", () => {
    const vine = vinePath(3898, 2000);
    for (const leaf of vine.leaves) {
      const { x } = at(leaf.transform);
      expect(Math.abs(x - 12)).toBeLessThanOrEqual(SWAY);
      const length = Number(/Q[-\d.]+ [-\d.]+ ([-\d.]+) 0/.exec(leaf.d)![1]);
      expect(SWAY + length).toBeLessThanOrEqual(REACH);
    }
  });

  it("puts every leaf on the right for an edge with text on its left", () => {
    for (const leaf of vinePath(8983, 2000, "end").leaves) {
      const { angle } = at(leaf.transform);
      expect(Math.cos((angle * Math.PI) / 180)).toBeGreaterThan(0);
    }
  });

  it("spaces its leaves unevenly, so it never reads as a stripe", () => {
    const ys = vinePath(3898, 2000, "end").leaves.map((leaf) => at(leaf.transform).y);
    const gaps = new Set(ys.slice(1).map((y, i) => Math.round(y - ys[i]!)));
    expect(ys.length).toBeGreaterThan(20);
    expect(gaps.size).toBeGreaterThan(10);
  });
});
