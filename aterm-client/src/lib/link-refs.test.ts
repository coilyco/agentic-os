import { describe, expect, it } from "vitest";
import { findRefs } from "./link-refs";

const PATTERNS = [{ source: "tracker", pattern: "\\bABC-\\d+\\b" }];

describe("findRefs", () => {
  it("finds bare refs and refs inside a link's address, each once and in order", () => {
    const text = "See ABC-2, then [the plan](https://tracker.example/issue/ABC-7/the-plan) and ABC-2 again.\n\n* ABC-9\n\n| a |\n| - |\n| ABC-11 |";
    expect(findRefs(text, PATTERNS)).toEqual(["ABC-2", "ABC-7", "ABC-9", "ABC-11"]);
  });

  it("takes an issue's address whole, not also the ID inside it", () => {
    const patterns = [...PATTERNS, { source: "tracker", pattern: "https://tracker\\.example/issue/ABC-\\d+" }];
    const text = "ABC-3 and https://tracker.example/issue/ABC-7 here";
    expect(findRefs(text, patterns)).toEqual(["ABC-3", "https://tracker.example/issue/ABC-7"]);
  });

  it("leaves a ref in code alone, since it is being quoted", () => {
    expect(findRefs("Run `ABC-1` then:\n\n```\nABC-2\n```", PATTERNS)).toEqual([]);
  });

  it("finds nothing with no pattern, or one that does not compile", () => {
    expect(findRefs("ABC-1", [])).toEqual([]);
    expect(findRefs("ABC-1", [{ source: "tracker", pattern: "(" }])).toEqual([]);
  });
});
