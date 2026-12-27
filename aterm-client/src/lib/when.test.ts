import { describe, expect, it } from "vitest";

import { decodeItem, peerMessage, rowsFor } from "./transcript";
import { clockTime, lateText } from "./when.svelte";

const at = (hours: number, minutes: number, day = 14) => new Date(2026, 11, day, hours, minutes).getTime();

describe("lateText", () => {
  it("says how long after it was sent it arrived", () => {
    expect(lateText(at(10, 0), at(14, 40))).toBe("Delivered 4h late");
    expect(lateText(at(10, 0), at(10, 6))).toBe("Delivered 6m late");
  });

  it("still says late when no send time came with it", () => {
    expect(lateText(undefined, at(10, 0))).toBe("Delivered late");
  });
});

describe("clockTime", () => {
  const today = at(20, 0);

  it("leaves the day off today, and names it otherwise", () => {
    const short = { hour: "numeric", minute: "2-digit" } as const;
    expect(clockTime(at(9, 5), today)).toBe(new Date(at(9, 5)).toLocaleTimeString([], short));
    expect(clockTime(at(9, 5, 12), today)).toContain("12");
    expect(clockTime(at(9, 5, 12), today).length).toBeGreaterThan(clockTime(at(9, 5), today).length);
  });
});

describe("a peer message's times", () => {
  const item = { id: "x", kind: "peer", at: "2026-12-14T20:15:00Z", text: "hi", from: { role: "game-dev", identity: "Resolute Whale" } };
  const row = (extra: object) => rowsFor([decodeItem({ ...item, ...extra })!], "default")[0];

  it("carries the send time and the daemon's late mark", () => {
    expect(row({ sent_at: "2026-12-14T15:35:00Z", late: true })).toMatchObject({ sentAt: Date.parse("2026-12-14T15:35:00Z"), late: true });
  });

  it("claims nothing when the host sends neither", () => {
    expect(row({})).not.toHaveProperty("sentAt");
    expect(row({})).not.toHaveProperty("late");
  });

  it("is never late by the client's own reckoning", () => {
    expect(row({ sent_at: "2026-12-14T15:35:00Z" })).not.toHaveProperty("late");
  });

  it("keeps the sender's name whole when the stamp goes on to say when", () => {
    const text = "[from game-dev Resolute Whale@ser8, sent 15:35Z, 4h40m ago, late] The gate moved.";
    expect(peerMessage({ id: "s", kind: "peer", text })).toEqual({ from: { role: "game-dev", identity: "Resolute Whale@ser8" }, text: "The gate moved." });
  });
});
