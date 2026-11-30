import { describe, expect, it } from "vitest";
import { escapeHides } from "./sheet";

describe("escapeHides", () => {
  it("answers on the tab strip whatever tab is showing", () => {
    expect(escapeHides(true, true, "terminal", true)).toBe(true);
    expect(escapeHides(true, true, "browser", true)).toBe(true);
  });

  it("answers in the reading tabs", () => {
    expect(escapeHides(true, true, "messages", false)).toBe(true);
    expect(escapeHides(true, true, "views", false)).toBe(true);
  });

  it("leaves Escape to the shell and the remote page", () => {
    expect(escapeHides(true, true, "terminal", false)).toBe(false);
    expect(escapeHides(true, true, "browser", false)).toBe(false);
  });

  it("does nothing when there is no raised sheet", () => {
    expect(escapeHides(true, false, "messages", true)).toBe(false);
    expect(escapeHides(false, true, "messages", true)).toBe(false);
  });
});
