import { describe, expect, it } from "vitest";
import { hostNameProblem } from "./host-name";

describe("hostNameProblem", () => {
  it("takes a plain name, one character, and 64 characters", () => {
    expect(hostNameProblem("build box")).toBeNull();
    expect(hostNameProblem("a")).toBeNull();
    expect(hostNameProblem("x".repeat(64))).toBeNull();
  });

  it("counts characters, not bytes", () => {
    expect(hostNameProblem("é".repeat(64))).toBeNull();
    expect(hostNameProblem("🌳".repeat(64))).toBeNull();
  });

  it("refuses empty, too long, control characters, and a space at either end", () => {
    expect(hostNameProblem("")).toMatch(/at least one/);
    expect(hostNameProblem("x".repeat(65))).toMatch(/at most 64/);
    expect(hostNameProblem("a\tb")).toMatch(/control/);
    expect(hostNameProblem("a\u0000")).toMatch(/control/);
    expect(hostNameProblem(" box")).toMatch(/space/);
    expect(hostNameProblem("box ")).toMatch(/space/);
  });
});
