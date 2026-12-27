import { describe, expect, it } from "vitest";

import { splitUtc } from "./utc-times.js";
import { rowTimes } from "./terminal-utc";
import { pageDocument } from "./artifact-pages";
import { UTC_SCRIPT } from "./utc-page";

const west = { timeZone: "America/Los_Angeles", locale: "en-US" };
// Saturday 22:40 the evening before, out west.
const sent = Date.parse("2026-12-20T06:40:00Z");
const local = (text: string, anchor = sent, options = west) => splitUtc(text, anchor, options).flatMap((part) => (part.local ? [`${part.raw} = ${part.local}`] : []));

describe("splitUtc", () => {
  it("reads every form the record names", () => {
    expect(local("after 17:00Z, seen 06:35:24Z")).toEqual(["17:00Z = Sun 09:00 PST", "06:35:24Z = 22:35:24 PST"]);
    expect(local("2026-12-20 15:30Z and 2026-12-20T15:30:12.5Z")).toEqual(["2026-12-20 15:30Z = Sun 07:30 PST", "2026-12-20T15:30:12.5Z = Sun 07:30:12 PST"]);
    expect(local("on 12-20 15:30Z")).toEqual(["12-20 15:30Z = Sun 07:30 PST"]);
    expect(local("window 15:30-17:30Z.")).toEqual(["15:30-17:30Z = Sun 07:30-09:30 PST"]);
    expect(local("2026-12-20 15:30Z - 17:30Z")).toEqual(["2026-12-20 15:30Z - 17:30Z = Sun 07:30-09:30 PST"]);
  });

  it("keeps the words around a time, so the cut joins back to the text", () => {
    const text = "Restart at ~17:00Z, then `15:30–17:30Z`.";
    expect(splitUtc(text, sent, west).map((part) => part.raw).join("")).toBe(text);
  });

  it("names the day only when it is not the message's own", () => {
    const noon = Date.parse("2026-12-20T20:00:00Z");
    expect(local("17:00Z", noon)).toEqual(["17:00Z = 09:00 PST"]);
    expect(local("2026-12-27 15:30Z", noon)).toEqual(["2026-12-27 15:30Z = Dec 27 07:30 PST"]);
    expect(local("2027-12-20 15:30Z", noon)).toEqual(["2027-12-20 15:30Z = Dec 20, 2027 07:30 PST"]);
  });

  it("moves a bare time across midnight only when its message's date puts it far off", () => {
    const late = Date.parse("2026-12-20T23:50:00Z");
    expect(local("by 00:10Z", late, { timeZone: "Asia/Tokyo", locale: "en-US" })).toEqual(["00:10Z = 09:10 GMT+9"]);
    expect(local("17:00Z", Date.parse("2026-12-20T01:00:00Z"), { timeZone: "Europe/London", locale: "en-GB" })).toEqual(["17:00Z = 17:00 GMT"]);
  });

  it("says both days and both abbreviations when a range crosses them", () => {
    expect(local("07:00-09:00Z")).toEqual(["07:00-09:00Z = Sat 23:00-Sun 01:00 PST"]);
    expect(local("2026-03-08 09:30-10:30Z", Date.parse("2026-03-08T12:00:00Z"))).toEqual(["2026-03-08 09:30-10:30Z = 01:30 PST-03:30 PDT"]);
    expect(local("23:00-01:00Z", sent, { timeZone: "Europe/London", locale: "en-GB" })).toEqual(["23:00-01:00Z = Sun 23:00-Mon 01:00 GMT"]);
  });

  it("leaves what is not a UTC time", () => {
    const left = ["17:00", "25:00Z", "2026-02-30 10:00Z", "17:00Zulu", "v1:00Z", "backup-2026-12-20T15:30:00Z.tar", "logs/17:00Z", "https://x.test/?since=2026-12-20T15:30:00Z", "2026-12-20T15:30:00+00:00"];
    for (const text of left) expect(local(text), text).toEqual([]);
  });

  it("converts nothing for a reader already in UTC", () => {
    expect(local("17:00Z", sent, { timeZone: "UTC", locale: "en-US" })).toEqual([]);
  });
});

// A wide character takes a second, empty cell. `+` marks a row the PTY wrapped onto.
const screen = (rows: string[], cols = 40) => ({
  getLine: (at: number) => {
    const row = rows[at];
    if (row === undefined) return undefined;
    const text = row.replace(/^\+/, "");
    const cells: { getChars(): string; getWidth(): number }[] = [];
    for (const chars of text) {
      const wide = chars === "✅";
      cells.push({ getChars: () => chars, getWidth: () => (wide ? 2 : 1) });
      if (wide) cells.push({ getChars: () => "", getWidth: () => 0 });
    }
    return { isWrapped: row.startsWith("+"), translateToString: () => text, getCell: (x: number) => (x < cols ? (cells[x] ?? { getChars: () => "", getWidth: () => 1 }) : undefined) };
  },
});

describe("rowTimes", () => {
  const found = (rows: string[], cols = 40) => rowTimes(screen(rows, cols), 0, rows.length - 1, cols, sent, west);
  const places = (rows: string[], cols = 40) => found(rows, cols).map(({ row, col, cells, room }) => ({ row, col, cells, room }));

  it("has the rest of a row that ends on the time", () => {
    expect(places(["done 17:00Z"])).toEqual([{ row: 0, col: 5, cells: 6, room: 35 }]);
  });

  it("has only the blanks before the next words, less one to part them", () => {
    expect(places(["17:00Z    │"])).toEqual([{ row: 0, col: 0, cells: 6, room: 9 }]);
    expect(places(["17:00Z done"])).toEqual([{ row: 0, col: 0, cells: 6, room: 6 }]);
  });

  it("counts cells, not characters, past a wide one", () => {
    expect(found(["✅ 17:00Z"])[0]).toMatchObject({ col: 3, at: 2, room: 37 });
  });

  it("reads a date the PTY cut in two as one date, and leaves a time cut in two", () => {
    // Cut inside the date: the time keeps that date's day, not today's.
    expect(found(["see 2026-12-2", "+7 15:30Z"], 13)).toEqual([]);
    expect(found(["x 17:", "+00Z"], 5)).toEqual([]);
    expect(found(["ran a long", "+one 17:00Z"], 10).map((time) => [time.row, time.at])).toEqual([[1, 4]]);
  });

  it("leaves a time whose date or range start the harness broke onto the row above", () => {
    expect(found(["freeze on 2026-12-27", "  15:30Z"])).toEqual([]);
    expect(found(["│ window 15:30-     │", "│ 17:30Z            │"])).toEqual([]);
    expect(found(["all done", "  15:30Z"])).toHaveLength(1);
  });

  it("reads only the rows asked for", () => {
    expect(rowTimes(screen(["17:00Z", "18:00Z", "19:00Z"]), 1, 1, 40, sent, west).map((time) => time.raw)).toEqual(["18:00Z"]);
  });
});

describe("a page frame's script", () => {
  it("is in the page after the policy, and runs as written", () => {
    const doc = pageDocument("<html><head></head><body><p>17:00Z</p></body></html>");
    expect(doc.indexOf("Content-Security-Policy")).toBeLessThan(doc.indexOf("__thu"));
    expect(UTC_SCRIPT).not.toContain("</script");
    expect(UTC_SCRIPT).not.toMatch(/^\s*export /m);
  });
});
