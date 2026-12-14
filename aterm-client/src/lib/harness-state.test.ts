import { describe, expect, it } from "vitest";
import { toSession } from "./daemon-host";
import { harnessRows, toHarness } from "./harness-state";

const base = { name: "eng-platform-beetle-ox", role: "eng-platform", identity: "Beetle", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 };

describe("harness settings", () => {
  it("shows unknown for each setting the daemon did not read", () => {
    expect(harnessRows(toHarness({ mode: "bypassPermissions", model: " ", effort: 3 }))).toEqual([
      { label: "Permission mode", value: "bypassPermissions" },
      { label: "Model", value: "unknown" },
      { label: "Effort", value: "unknown" },
    ]);
    expect(harnessRows(undefined).every((row) => row.value === "unknown")).toBe(true);
  });

  it("puts them on the session, and nothing where none were read", () => {
    expect(toSession({ ...base, harness: { mode: "plan", model: "Sonnet 5.5" } }).harness).toEqual({ mode: "plan", model: "Sonnet 5.5" });
    expect(toSession(base).harness).toBeUndefined();
  });
});
