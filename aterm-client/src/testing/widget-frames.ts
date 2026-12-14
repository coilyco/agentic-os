// `widgets` frame entries as COI-4939 will send them, one for each state a tile has.
// For the dev preview and tests. The mock daemon scripts only what a daemon really sends.
import { WIDGET_FORMAT } from "../lib/widgets";

export function widgetFrames(now: number): unknown[] {
  const ago = (minutes: number) => new Date(now - minutes * 60_000).toISOString();
  const definition = (title: string, blocks: unknown[], more: Record<string, unknown> = {}) => ({
    format: WIDGET_FORMAT,
    title,
    source: { kind: "url", url: "https://example.com/data.json" },
    every: "30m",
    blocks,
    ...more,
  });
  return [
    {
      id: "wg_pulls",
      definition: definition(
        "Open pull requests",
        [
          { type: "stat", label: "Open", value: "{count}" },
          { type: "rows", each: "items", title: "{name}", detail: "{age}", max: 3 },
        ],
        { link: "https://example.com/pulls" },
      ),
      data: { count: 5, items: [{ name: "feat: decode a seat's widget and word its states", age: "2h" }, { name: "fix: keyboard flap on the choice card", age: "5h" }, { name: "docs: seat timers", age: "1d" }, { name: "chore: bump vite", age: "2d" }, { name: "test: share target", age: "3d" }] },
      data_at: ago(10),
      session: "eng-platform-tidy-beetle",
    },
    {
      id: "wg_review",
      definition: definition("Review pass", [{ type: "progress", label: "Records", value: "{done}", of: "{all}" }, { type: "text", text: "{note}" }], { source: { kind: "push" }, every: "1h" }),
      data: { done: 7, all: 12, note: "Next: the Android share target." },
      data_at: ago(20),
      session: "frontend-eng-vivid-imp",
    },
    {
      id: "wg_market",
      definition: definition("Market", [{ type: "stat", label: "Stores open", value: "{stores}" }], { source: { kind: "mcp", server: "eco", tool: "get_market", arguments: {} } }),
      data: { stores: 14 },
      data_at: ago(200),
      failed_at: ago(5),
      error: "not_allowed",
      session: "game-dev-warm-whale",
      seat_ended: true,
    },
    { id: "wg_new", definition: definition("Disk on the build box", [{ type: "stat", label: "Free", value: "{free}" }]), session: "sysadmin-senior-gentle-turtle" },
  ];
}
