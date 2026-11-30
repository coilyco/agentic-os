import { describe, expect, it } from "vitest";
import { harnessRows, toHarness, toNotices } from "./harness-state";
import { toSession } from "./daemon-host";

const base = { name: "eng-platform-beetle-ox", role: "eng-platform", identity: "Beetle", seat: "claude", ready: true, bracketed_paste: true, kai_drafting: false, pending: 0 };

describe("harness notices and settings", () => {
  it("reads the daemon's notices and drops one it cannot place in time", () => {
    expect(toNotices([
      { text: "1 MCP server needs authentication · run /mcp", since: "2026-11-30T20:14:01Z" },
      { text: "", since: "2026-11-30T20:14:01Z" },
      { text: "no time", since: "soon" },
    ])).toEqual([{ text: "1 MCP server needs authentication · run /mcp", since: Date.parse("2026-11-30T20:14:01Z") }]);
  });

  it("shows unknown for each setting the daemon did not read", () => {
    expect(harnessRows(toHarness({ mode: "bypassPermissions", model: " ", effort: 3 }))).toEqual([
      { label: "Permission mode", value: "bypassPermissions" },
      { label: "Model", value: "unknown" },
      { label: "Effort", value: "unknown" },
    ]);
    expect(harnessRows(undefined).every((row) => row.value === "unknown")).toBe(true);
  });

  it("puts both on the session, and neither from an older daemon", () => {
    const session = toSession({ ...base, notices: [{ text: "warn", since: "2026-11-30T20:00:00Z" }], harness: { mode: "plan", model: "Sonnet 5.5" } });
    expect(session.notices).toEqual([{ text: "warn", since: Date.parse("2026-11-30T20:00:00Z") }]);
    expect(session.harness).toEqual({ mode: "plan", model: "Sonnet 5.5" });
    const old = toSession(base);
    expect(old.notices).toBeUndefined();
    expect(old.harness).toBeUndefined();
  });
});
