import { describe, expect, it } from "vitest";
import { toSession } from "./daemon-host";
import { limitText, localClock, toUsageLimit } from "./usage-limit";

// The reset in the real rollout the daemon's fixture is cut from: 1:50 PM Pacific.
const reset = Date.parse("2026-11-29T21:50:37Z");
const pacific = (at: number, now: number) => localClock(at, now, "America/Los_Angeles");

describe("limitText", () => {
  it("says until when the reset is ahead, in the device's local time", () => {
    expect(limitText(toUsageLimit({ until: "2026-11-29T21:50:37Z" }), reset - 60_000, pacific)).toMatch(/^⚠ limit until 1:50\sPM$/);
  });

  it("switches to over once the reset time passes, with no new frame", () => {
    expect(limitText({ until: reset }, reset, pacific)).toMatch(/^⚠ limit over at 1:50\sPM$/);
  });

  it("names the weekday for a reset a day or more away", () => {
    expect(limitText({ until: reset }, reset - 3 * 86_400_000, pacific)).toMatch(/^⚠ limit until Sun 1:50\sPM$/);
  });

  it("still marks the seat when the reset time is unknown", () => {
    expect(limitText(toUsageLimit({}), reset)).toBe("⚠ usage limit");
  });
});

describe("the session frame", () => {
  const view = { name: "a", role: "r", identity: "I", seat: "codex", ready: true, bracketed_paste: false, kai_drafting: false, pending: 0 };

  it("carries the daemon's limit onto the session", () => {
    expect(toSession({ ...view, limit: { until: "2026-11-29T21:50:37Z", over: false } }).limit).toEqual({ until: reset });
  });

  it("leaves a seat that can run unmarked", () => {
    expect(toSession(view).limit).toBeUndefined();
  });
});
