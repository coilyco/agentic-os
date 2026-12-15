import { describe, expect, it } from "vitest";
import { qrShape } from "./qr-path";

describe("a QR code as a path", () => {
  it("draws the dark modules inside a four-module quiet zone", () => {
    const shape = qrShape("https://accounts.example/#add=ABCDE-FGHJK");
    expect(shape.size).toBeGreaterThan(8);
    expect(shape.path.startsWith("M")).toBe(true);
    const corners = [...shape.path.matchAll(/M(\d+) (\d+)h1v1h-1z/g)].map((match) => [Number(match[1] ?? 0), Number(match[2] ?? 0)] as const);
    expect(corners.length).toBeGreaterThan(50);
    expect(Math.min(...corners.map(([x]) => x))).toBe(4);
    expect(Math.max(...corners.map(([, y]) => y))).toBeLessThan(shape.size - 4);
  });

  it("gives different text a different code", () => {
    expect(qrShape("https://a.example/#add=AAAAA-AAAAA").path).not.toBe(qrShape("https://a.example/#add=BBBBB-BBBBB").path);
  });
});
