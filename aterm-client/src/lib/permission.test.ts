import { describe, expect, it } from "vitest";
import { clock, readPermission } from "./permission";

const RULE = "─".repeat(60);
const screen = (...body: string[]): string[] => [" earlier output", "", RULE, " Bash command", "", ...body, "", " Do you want to proceed?", " ❯ 1. Yes", "   2. No", "", " Esc to cancel"];

describe("readPermission", () => {
  it("keeps the script's lines, its reason and the harness's countdown apart (COI-6482)", () => {
    const rows = screen("   rm -rf old", "     echo done", "   Remove old things", "", " This shell -c script runs rm and could not be checked.", "", " Claude Code will automatically block this request in 1:13, to avoid", " holding up an unattended session");
    const view = readPermission(rows, 1000)!;
    expect(view.title).toBe("Bash command");
    expect(view.script).toEqual(["rm -rf old", "  echo done", "Remove old things"]);
    expect(view.reason).toBe("This shell -c script runs rm and could not be checked.");
    expect(view.ask).toBe("Do you want to proceed?");
    expect(view.secondsLeft).toBe(73);
    expect(view.readAt).toBe(1000);
  });

  it("reports no deadline when the screen prints none", () => {
    expect(readPermission(screen("   ls", "", " Needs a look."))?.secondsLeft).toBeNull();
  });

  it("still reads a dialog whose rule and heading scrolled off a short screen", () => {
    const view = readPermission(["   echo cleaned'", "   Remove old things", "", " This script runs rm.", "", " Do you want to proceed?", " ❯ 1. Yes", "   2. No"])!;
    expect(view.title).toBe("");
    expect(view.script).toEqual(["echo cleaned'", "Remove old things"]);
    expect(view.reason).toBe("This script runs rm.");
  });

  it("finds nothing without a numbered question", () => {
    expect(readPermission(["plain output"])).toBeNull();
  });
});

describe("clock", () => {
  it("writes minutes and padded seconds", () => {
    expect(clock(73)).toBe("1:13");
    expect(clock(5)).toBe("0:05");
  });
});
