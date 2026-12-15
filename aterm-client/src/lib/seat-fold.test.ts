import { describe, expect, it } from "vitest";
import { flipOpen, moreText, parseOpen, splitFold } from "./seat-fold";

describe("splitFold", () => {
  it("lists the kept seats in order and folds the rest in order", () => {
    const seats = ["a", "b", "c", "d"];
    expect(splitFold(seats, (seat) => seat === "b" || seat === "d")).toEqual({ shown: ["b", "d"], folded: ["a", "c"] });
  });

  it("folds everything when nothing is kept, and nothing when all are", () => {
    expect(splitFold(["a", "b"], () => false)).toEqual({ shown: [], folded: ["a", "b"] });
    expect(splitFold(["a", "b"], () => true)).toEqual({ shown: ["a", "b"], folded: [] });
  });
});

describe("open machines", () => {
  it("flips a machine open and closed", () => {
    expect(flipOpen("m", [])).toEqual(["m"]);
    expect(flipOpen("m", ["m", "n"])).toEqual(["n"]);
  });

  it("reads only a list of strings", () => {
    expect(parseOpen('["m",3,"n"]')).toEqual(["m", "n"]);
    expect(parseOpen("{}")).toEqual([]);
    expect(parseOpen("nope")).toEqual([]);
    expect(parseOpen(null)).toEqual([]);
  });

  it("words the count", () => {
    expect(moreText(37)).toBe("37 more");
  });
});
