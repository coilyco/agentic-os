import { describe, expect, it } from "vitest";
import { mcpName, pairViews } from "./inline-views";
import type { View } from "./mcp-apps";
import type { Row } from "./transcript";

const step = (key: string, name: string): Row => ({ key, kind: "tool", name, summary: "", lines: [], hidden: 0, ok: true, cut: false });
const view = (id: string, server: string, tool: string): View => ({ id, session: "s", server, tool, resourceUri: "ui://x", html: "", toolInput: {} });

describe("mcpName", () => {
  it("splits a harness's MCP tool name", () => {
    expect(mcpName("mcp__chart__show")).toEqual({ server: "chart", tool: "show" });
    expect(mcpName("mcp__my-server__do__more")).toEqual({ server: "my-server", tool: "do__more" });
  });
  it("is nothing for a tool that is not MCP", () => {
    expect(mcpName("Bash")).toBeUndefined();
    expect(mcpName("mcp__chart")).toBeUndefined();
  });
});

describe("pairViews", () => {
  it("puts a view under the step that has its server and tool", () => {
    const paired = pairViews([step("a", "Bash"), step("b", "mcp__chart__show")], [view("v1", "chart", "show")]);
    expect([...paired.entries()].map(([key, v]) => [key, v.id])).toEqual([["b", "v1"]]);
  });

  it("pairs repeats in order, newest step with newest view", () => {
    const rows = [step("a", "mcp__chart__show"), step("b", "mcp__chart__show"), step("c", "mcp__chart__show")];
    const paired = pairViews(rows, [view("v1", "chart", "show"), view("v2", "chart", "show")]);
    // The transcript is a window and the older step predates the gateway's views.
    expect(paired.has("a")).toBe(false);
    expect(paired.get("b")?.id).toBe("v1");
    expect(paired.get("c")?.id).toBe("v2");
  });

  it("keeps different tools apart", () => {
    const paired = pairViews([step("a", "mcp__chart__show"), step("b", "mcp__chart__edit")], [view("v1", "chart", "edit")]);
    expect([...paired.keys()]).toEqual(["b"]);
  });

  it("leaves a view with no step unpaired, so the side panel keeps it", () => {
    expect(pairViews([step("a", "Bash")], [view("v1", "chart", "show")]).size).toBe(0);
  });
});
