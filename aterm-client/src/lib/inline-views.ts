// Which transcript step a seat's MCP App belongs under (COI-3854).
import type { Row } from "./transcript";
import type { View } from "./mcp-apps";

/** `mcp__server__tool` as a harness names it, or nothing for any other tool. */
export function mcpName(name: string): { server: string; tool: string } | undefined {
  const match = /^mcp__([^_].*?)__(.+)$/.exec(name);
  return match?.[1] && match[2] ? { server: match[1], tool: match[2] } : undefined;
}

// Pairing rule and its limits: references/views-and-browser.md, "Where a view shows".
export function pairViews(rows: readonly Row[], views: readonly View[]): Map<string, View> {
  const paired = new Map<string, View>();
  const steps = new Map<string, string[]>();
  for (const row of rows) {
    if (row.kind !== "tool") continue;
    const name = mcpName(row.name);
    if (name) steps.set(`${name.server}\0${name.tool}`, [...(steps.get(`${name.server}\0${name.tool}`) ?? []), row.key]);
  }
  const byTool = new Map<string, View[]>();
  for (const view of views) byTool.set(`${view.server}\0${view.tool}`, [...(byTool.get(`${view.server}\0${view.tool}`) ?? []), view]);
  for (const [tool, keys] of steps) {
    const have = byTool.get(tool) ?? [];
    const count = Math.min(keys.length, have.length);
    for (let i = 1; i <= count; i++) {
      const key = keys[keys.length - i];
      const view = have[have.length - i];
      if (key && view) paired.set(key, view);
    }
  }
  return paired;
}
