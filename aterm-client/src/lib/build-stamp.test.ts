import { describe, expect, it } from "vitest";
import { reserveStampRow, stampText, stampTime, STAMP_ROW } from "./build-stamp";

describe("the build stamp (COI-4028, COI-4087)", () => {
  it("names the client, the daemon and the commit time, and drops what it does not know", () => {
    expect(stampText("5cea433", "aos-v0.721.0", "2026-11-30 16:58Z")).toBe("5cea433 // aos-v0.721.0 // 2026-11-30 16:58Z");
    expect(stampText("5cea433", undefined, "2026-11-30 16:58Z")).toBe("5cea433 // 2026-11-30 16:58Z");
    expect(stampText("dev", undefined)).toBe("dev");
  });

  it("shows a commit time in UTC to the minute, whatever offset git wrote it in", () => {
    expect(stampTime("2026-11-30T08:58:41-08:00")).toBe("2026-11-30 16:58Z");
    expect(stampTime("2026-01-01T00:00:00Z")).toBe("2026-01-01 00:00Z");
    for (const bad of ["", "not a date"]) expect(stampTime(bad)).toBe("");
  });

  it("reserves the stamp's row only while the stamp shows", () => {
    const style = new Map<string, string>();
    const root = { style: { setProperty: (name: string, value: string) => style.set(name, value) } };
    reserveStampRow(root, true);
    expect(style.get("--stamp-row")).toBe(STAMP_ROW);
    reserveStampRow(root, false);
    expect(style.get("--stamp-row")).toBe("0px");
  });
});
