import { describe, expect, it } from "vitest";
import { toSession } from "./daemon-host";
import { dueText, toTimers } from "./seat-timers";

const base = { name: "eng-platform-beetle-ox", role: "eng-platform", identity: "Beetle", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 };
const at = Date.parse("2026-12-14T12:00:00Z");

describe("seat timers", () => {
  it("reads them soonest first and drops one with no id or time", () => {
    expect(
      toTimers([
        { id: "timer-b", due: "2026-12-14T13:00:00Z", note: "later" },
        { id: "", due: "2026-12-14T12:00:00Z" },
        { id: "timer-x", due: "soon" },
        { id: "timer-a", due: "2026-12-14T12:30:00Z" },
      ]),
    ).toEqual([
      { id: "timer-a", due: at + 30 * 60_000, note: "" },
      { id: "timer-b", due: at + 60 * 60_000, note: "later" },
    ]);
    expect(toSession(base).timers).toBeUndefined();
  });

  it("words how far off a timer is", () => {
    const words = [-5, 30, 90, 3600, 3660, 90_000, 172_800].map((seconds) => dueText(at + seconds * 1000, at));
    expect(words).toEqual(["due now, not delivered yet", "in under a minute", "in 1m", "in 1h", "in 1h 1m", "in 1d 1h", "in 2d"]);
  });
});
