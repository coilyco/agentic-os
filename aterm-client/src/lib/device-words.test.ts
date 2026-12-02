import { describe, expect, it } from "vitest";
import { biometricNotice, deviceKeyFailure } from "./device-key";
import { deviceWords, MAC, PHONE } from "./device-words";

const MAC_APP = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko)";
const ANDROID_APP = "Mozilla/5.0 (Linux; Android 15; Pixel 9) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Mobile Safari/537.36";

describe("deviceWords", () => {
  it("names the Mac in the Mac app and the phone in the Android app", () => {
    expect(deviceWords(MAC_APP)).toBe(MAC);
    expect(deviceWords(ANDROID_APP)).toBe(PHONE);
  });

  it("never says phone on a Mac", () => {
    for (const line of Object.values(MAC)) expect(line.toLowerCase()).not.toContain("phone");
  });

  it("names no fingerprint and no wait on a Mac, since its key is software and built (COI-4189)", () => {
    for (const line of Object.values(MAC)) expect(line).not.toMatch(/fingerprint|\byet\b|for now/i);
  });

  it("words the Mac's refusals as the Mac", () => {
    expect(biometricNotice("unsupported", MAC)).toBe(MAC.unsupported);
    expect(deviceKeyFailure({ code: "lockout" }, MAC)).toBe(MAC.lockout);
    expect(deviceKeyFailure({ code: "other" }, MAC)).toBe("The Mac stopped the Touch ID prompt.");
    expect(deviceKeyFailure({ code: "other" }, PHONE)).toBe("The phone stopped the fingerprint prompt.");
  });
});
