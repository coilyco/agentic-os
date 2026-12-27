import { describe, expect, it } from "vitest";
import { cellsIn } from "./steady-fit";

describe("cellsIn", () => {
  // Pixel and 320px: a 48 device pixel cell at 2.625, in a 494px room.
  it("keeps the row a float division lost on the boundary", () => {
    expect(Math.floor(494 / (Math.round((27 * 48) / 2.625) / 27))).toBe(26);
    expect(cellsIn(494, 48, 2.625, 1)).toBe(27);
  });

  it("gives up a row only when the room is short of it", () => {
    expect(cellsIn(493, 48, 2.625, 1)).toBe(26);
  });

  it("counts an exact fit and never goes under its floor", () => {
    expect(cellsIn(540, 54, 3, 1)).toBe(30);
    expect(cellsIn(0, 54, 3, 1)).toBe(1);
  });
});
