import { describe, expect, it } from "vitest";
import { seatSummary, type SummaryParts } from "./seat-summary";

const all: SummaryParts = { failure: "did not start", blocked: "usage limit", said: { text: "Running the gate", old: "3h ago" }, lastReply: "Done.", state: "idle 5m" };

describe("seatSummary", () => {
  it("takes the most pressing thing there is, one at a time", () => {
    expect(seatSummary(all)).toEqual({ text: "did not start", old: "", tone: "danger" });
    expect(seatSummary({ ...all, failure: undefined })).toEqual({ text: "usage limit", old: "", tone: "warn" });
    expect(seatSummary({ ...all, failure: undefined, blocked: undefined })).toEqual({ text: "Running the gate", old: "3h ago", tone: "said" });
    expect(seatSummary({ lastReply: "Done.", state: "idle 5m" })).toEqual({ text: "Done.", old: "", tone: "said" });
    expect(seatSummary({ state: "idle 5m" })).toEqual({ text: "idle 5m", old: "", tone: "quiet" });
  });

  it("reads a markdown reply as one plain line", () => {
    expect(seatSummary({ lastReply: "**Live**\n\n* `just test` passed", state: "idle" }).text).toBe("Live * just test passed");
  });
});
