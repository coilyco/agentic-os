import { describe, expect, it } from "vitest";
import { caretAfter, enrollCodeComplete, formatEnrollCode } from "./enroll-code";

describe("formatEnrollCode", () => {
  it("shows capitals with no dash as the printed form", () => {
    expect(formatEnrollCode("ABCD2345")).toBe("abcd-2345");
  });

  it("keeps the printed form as it is", () => {
    expect(formatEnrollCode("abcd-2345")).toBe("abcd-2345");
  });

  it("drops spaces and stray marks from a pasted code", () => {
    expect(formatEnrollCode("  Ab cd–23 45\n")).toBe("abcd-2345");
  });

  it("adds the dash once the fifth character arrives", () => {
    expect(formatEnrollCode("abc")).toBe("abc");
    expect(formatEnrollCode("abcd")).toBe("abcd");
    expect(formatEnrollCode("abcde")).toBe("abcd-e");
  });

  it("keeps a dash typed after four characters, and lets Backspace take it", () => {
    expect(formatEnrollCode("abcd-")).toBe("abcd-");
    expect(formatEnrollCode("abcd")).toBe("abcd");
  });

  it("stops at eight characters", () => {
    expect(formatEnrollCode("abcd2345zz")).toBe("abcd-2345");
  });
});

describe("enrollCodeComplete", () => {
  it("needs all eight characters, dash or not", () => {
    expect(enrollCodeComplete("abcd-234")).toBe(false);
    expect(enrollCodeComplete("ABCD2345")).toBe(true);
    expect(enrollCodeComplete("abcd-2345")).toBe(true);
  });
});

describe("caretAfter", () => {
  it("follows the characters, not the dash the field added", () => {
    expect(caretAfter("ABCDE", "abcd-e")).toBe(6);
    expect(caretAfter("AB", "abcd-2345")).toBe(2);
    expect(caretAfter("abcd-2", "abcd-2345")).toBe(6);
    expect(caretAfter("", "abcd")).toBe(0);
    expect(caretAfter("abcd-", "abcd-")).toBe(5);
  });
});
