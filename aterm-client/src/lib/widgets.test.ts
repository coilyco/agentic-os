import { describe, expect, it } from "vitest";
import { MAX_ROWS, MAX_VALUE, WIDGET_FORMAT, bind, decodeWidget, decodeWidgets, drawWidget, widgetStatus, type Widget } from "./widgets";

const local = (day: number, hour: number, minute: number) => new Date(2026, 11, day, hour, minute).getTime();
const NOW = local(14, 15, 0);
const iso = (time: number) => new Date(time).toISOString();

function frame(entry: Record<string, unknown> = {}, definition: Record<string, unknown> = {}) {
  return {
    id: "wg_1",
    definition: {
      format: WIDGET_FORMAT,
      title: "Open pull requests",
      source: { kind: "url", url: "https://example.com/prs.json" },
      every: "30m",
      blocks: [{ type: "stat", label: "Open", value: "{count}" }],
      ...definition,
    },
    data: { count: 3 },
    data_at: iso(local(14, 14, 45)),
    session: "frontend-eng-vivid-imp",
    ...entry,
  };
}

const widget = (entry?: Record<string, unknown>, definition?: Record<string, unknown>): Widget => decodeWidget(frame(entry, definition))!;
const words = (entry?: Record<string, unknown>, definition?: Record<string, unknown>) => widgetStatus(widget(entry, definition), NOW).words;

describe("status, worst state first", () => {
  it("says a newer build is needed for another format or only unknown blocks", () => {
    expect(words({}, { format: "treehouse.widget.v9" })).toBe("This widget needs a newer Treehouse");
    expect(words({}, { blocks: [{ type: "hologram" }] })).toBe("This widget needs a newer Treehouse");
  });

  it("names a widget that never got data", () => {
    const none = { data: undefined, data_at: undefined };
    expect(words(none)).toBe("Waiting for first data");
    expect(words({ ...none, failed_at: iso(NOW) })).toBe("Could not update // no data yet");
    expect(words({ ...none, seat_ended: true }, { source: { kind: "push" } })).toBe("Seat ended // no data arrived");
    expect(drawWidget(widget(none))).toEqual([]);
  });

  it("keeps the last good data and dates it when a refresh fails", () => {
    expect(words({ failed_at: iso(NOW) })).toBe("Could not update // as of 14:45");
    expect(drawWidget(widget({ failed_at: iso(NOW) }))).toEqual([{ type: "stat", label: "Open", value: "3" }]);
    expect(words({ failed_at: iso(local(14, 14, 0)) })).toBe("as of 14:45");
  });

  it("says when the daemon may no longer read, which is not the same as a failed read", () => {
    const refused = { failed_at: iso(NOW), error: "not_allowed" };
    expect(words(refused)).toBe("Not allowed to update // as of 14:45");
    expect(words({ ...refused, data: undefined, data_at: undefined })).toBe("Not allowed to update // no data yet");
    expect(words({ failed_at: iso(NOW), error: "off" })).toBe("Updates are off on this host // as of 14:45");
    expect(words({ failed_at: iso(NOW), error: "constructor" })).toBe("Could not update // as of 14:45");
  });

  it("stops a pushed widget with its seat, and not one the daemon reads itself", () => {
    expect(words({ seat_ended: true }, { source: { kind: "push" } })).toBe("Seat ended, no new data // as of 14:45");
    expect(words({ seat_ended: true })).toBe("as of 14:45");
    expect(words({ seat_ended: true }, { source: { kind: "mcp", server: "eco", tool: "get_market" } })).toBe("as of 14:45");
  });

  it("marks data past twice its interval, with the day when it is not today", () => {
    expect(words({ data_at: iso(local(14, 13, 59)) })).toBe("Old // as of 13:59");
    expect(words({ data_at: iso(local(12, 9, 5)) })).toBe("Old // as of Dec 12 09:05");
    expect(words({ data_at: iso(local(12, 9, 5)) }, { every: undefined })).toBe("as of Dec 12 09:05");
  });
});

describe("bindings", () => {
  it("draws a dash for anything it cannot print, and never reads past own keys", () => {
    const data = { list: [1], nothing: null, deep: { name: "a" } };
    for (const path of ["gone", "list", "nothing", "deep", "constructor", "deep.__proto__", "list.length"]) {
      expect(bind(`{${path}}`, data)).toBe("-");
    }
    expect(bind("{deep.name} of {n}, {ok}", { ...data, n: 2, ok: false })).toBe("a of 2, no");
  });

  it("flattens fetched words to one capped line", () => {
    expect(bind("{v}", { v: "one\ntwo‮eerht" })).toBe("one two eerht");
    expect(Array.from(bind("{v}", { v: "🌳".repeat(MAX_VALUE + 5) }))).toHaveLength(MAX_VALUE);
  });
});

describe("blocks", () => {
  it("caps rows, counts the rest, and reads a plain list with a dot", () => {
    const items = Array.from({ length: MAX_ROWS + 3 }, (_, n) => `branch ${n}`);
    const [rows] = drawWidget(widget({ data: { items } }, { blocks: [{ type: "rows", each: "items", title: "{.}", max: 99 }] }));
    expect(rows).toMatchObject({ type: "rows", more: 3 });
    expect(rows).toHaveProperty("rows.0", { title: "branch 0", detail: "" });
  });

  it("clamps a progress bar and draws none when the numbers are not there", () => {
    const blocks = [{ type: "progress", label: "Done", value: "{done}", of: "{all}" }];
    const fraction = (data: unknown) => {
      const [bar] = drawWidget(widget({ data }, { blocks }));
      return bar?.type === "progress" ? bar.fraction : undefined;
    };
    expect(fraction({ done: 1, all: 4 })).toBe(0.25);
    expect(fraction({ done: 9, all: 4 })).toBe(1);
    expect(fraction({ done: 1, all: 0 })).toBeNull();
    expect(fraction({ all: 4 })).toBeNull();
  });

  it("opens only a plain https link", () => {
    expect(widget({}, { link: "https://example.com/prs" }).link).toBe("https://example.com/prs");
    for (const link of ["http://example.com", "javascript:alert(1)", "https://kai:pw@example.com", 7]) {
      expect(widget({}, { link }).link).toBeUndefined();
    }
  });

  it("drops an entry it cannot hold and keeps the rest", () => {
    expect(decodeWidgets([null, { definition: {} }, frame()]).map((it) => it.id)).toEqual(["wg_1"]);
    expect(decodeWidgets("nope")).toEqual([]);
  });
});
