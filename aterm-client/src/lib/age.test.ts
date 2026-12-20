import { describe, expect, it } from "vitest";
import { ageText, quietSince, stalledAtStart, stalledText, stateWithAge } from "./age";

describe("ageText", () => {
  it("says nothing for a moment that is not worth a number", () => {
    expect(ageText(0)).toBe("");
    expect(ageText(9)).toBe("");
  });

  it("counts seconds, minutes, hours and days, rounding down", () => {
    expect(ageText(10)).toBe("10s");
    expect(ageText(59)).toBe("59s");
    expect(ageText(60)).toBe("1m");
    expect(ageText(725)).toBe("12m");
    expect(ageText(3600)).toBe("1h");
    expect(ageText(7300)).toBe("2h");
    expect(ageText(90000)).toBe("1d");
  });
});

describe("quietSince", () => {
  const received = 1_000_000;

  it("backdates the daemon's reading from when it arrived", () => {
    expect(quietSince(120, received, undefined)).toBe(received - 120_000);
  });

  it("moves forward when this client saw the seat write after the reading", () => {
    expect(quietSince(120, received, received + 5_000)).toBe(received + 5_000);
  });

  it("ignores output older than the reading, which the reading already counts", () => {
    expect(quietSince(120, received, received - 500_000)).toBe(received - 120_000);
  });

  it("uses what this client saw when the daemon sent no reading, and nothing otherwise", () => {
    expect(quietSince(undefined, received, received + 1_000)).toBe(received + 1_000);
    expect(quietSince(undefined, received, undefined)).toBeUndefined();
  });
});

describe("stateWithAge", () => {
  const now = 10_000_000;
  const quiet = (seconds: number) => now - seconds * 1000;

  it("says how long an idle seat has been quiet", () => {
    expect(stateWithAge("idle", quiet(725), now)).toBe("idle 12m");
  });

  it("leaves a fresh idle seat alone", () => {
    expect(stateWithAge("idle", quiet(4), now)).toBe("idle");
  });

  it("flags a working seat that has gone silent, as a way to spot a stuck one", () => {
    expect(stateWithAge("working", quiet(190), now)).toBe("working, quiet 3m");
  });

  it("leaves a working seat that is writing alone", () => {
    expect(stateWithAge("working", quiet(12), now)).toBe("working");
  });

  it("says how long someone has been waiting on a finished seat", () => {
    expect(stateWithAge("done, your turn", quiet(180), now)).toBe("done, your turn 3m");
  });

  it("changes nothing without a reading", () => {
    expect(stateWithAge("idle", undefined, now)).toBe("idle");
  });
});

describe("stalledAtStart", () => {
  const now = 10_000_000;
  const since = (seconds: number) => now - seconds * 1000;

  it("holds a seat that has had no input box past the daemon's grace, as at the launcher's update prompt", () => {
    expect(stalledAtStart({ state: "working", starting: true, stateSince: since(180) }, now)).toBe(true);
    expect(stalledAtStart({ state: "working", starting: true, stateSince: since(21 * 3600) }, now)).toBe(true);
  });

  it("leaves a seat that is still within an ordinary start alone", () => {
    expect(stalledAtStart({ state: "working", starting: true, stateSince: since(179) }, now)).toBe(false);
  });

  it("holds a seat the daemon found at the update prompt at the daemon's held grace, and names it", () => {
    const parked = { state: "working", tui: "update_prompt", starting: true, stateSince: since(45) };
    expect(stalledAtStart(parked, now)).toBe(true);
    expect(stalledAtStart({ ...parked, stateSince: since(44) }, now)).toBe(false);
    expect(stalledText(parked)).toBe("waiting at the update prompt");
    expect(stalledText({ ...parked, tui: "starting" })).toBe("waiting at its start screen");
    expect(stalledAtStart({ ...parked, tui: "starting", stateSince: since(100) }, now)).toBe(false);
  });

  it("never holds a seat that started, has no reading, or failed", () => {
    expect(stalledAtStart({ state: "working", stateSince: since(900) }, now)).toBe(false);
    expect(stalledAtStart({ state: "working", starting: true }, now)).toBe(false);
    expect(stalledAtStart({ state: "failed", starting: true, stateSince: since(900) }, now)).toBe(false);
  });
});
