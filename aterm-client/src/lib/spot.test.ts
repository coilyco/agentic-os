import { describe, expect, it } from "vitest";
import { parseSpot, sameSpot, SPOT_MAX_AGE_MS } from "./spot";

const NOW = 1_800_000_000_000;
const PAGE = `pg_${"c".repeat(20)}`;
const text = (value: unknown) => JSON.stringify(value);

describe("parseSpot", () => {
  it("reads a page with its machine and scroll", () => {
    expect(parseSpot(text({ kind: "page", page: PAGE, host: "dmn_0123456789ab", scroll: 412.6, at: NOW - 5 }), NOW)).toEqual({ kind: "page", page: PAGE, host: "dmn_0123456789ab", scroll: 413, at: NOW - 5 });
  });
  it("drops a machine id of the wrong shape and a scroll that is not a number", () => {
    expect(parseSpot(text({ kind: "page", page: PAGE, host: "../x", scroll: "far", at: NOW }), NOW)).toEqual({ kind: "page", page: PAGE, host: null, scroll: 0, at: NOW });
  });
  it("reads a seat with its sidebar tab and sheet", () => {
    expect(parseSpot(text({ kind: "seat", seat: "s1", tab: "files", sheet: true, at: NOW }), NOW)).toEqual({ kind: "seat", seat: "s1", tab: "files", sheet: true, at: NOW });
    expect(parseSpot(text({ kind: "seat", seat: "s1", tab: "nope", at: NOW }), NOW)).toMatchObject({ tab: null, sheet: false });
  });
  it.each([
    ["nothing kept", null],
    ["text that is not JSON", "{"],
    ["a page id the pages service never mints", text({ kind: "page", page: "pg_1", at: NOW })],
    ["a seat with no id", text({ kind: "seat", seat: "", at: NOW })],
    ["an unknown kind", text({ kind: "settings", at: NOW })],
    ["a place older than the cap", text({ kind: "seat", seat: "s1", at: NOW - SPOT_MAX_AGE_MS - 1 })],
    ["a place from the future", text({ kind: "seat", seat: "s1", at: NOW + 3_600_000 })],
  ])("returns null for %s", (_name, raw) => {
    expect(parseSpot(raw, NOW)).toBeNull();
  });
});

it("names the same place by page or seat, whatever the scroll", () => {
  const page = { kind: "page", page: PAGE, host: null, scroll: 0, at: 1 } as const;
  expect(sameSpot(page, { ...page, scroll: 900, at: 2 })).toBe(true);
  expect(sameSpot(page, { kind: "seat", seat: PAGE, tab: null, sheet: false, at: 1 })).toBe(false);
});
