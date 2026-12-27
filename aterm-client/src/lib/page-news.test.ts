import { describe, expect, it } from "vitest";
import { NEWS_WINDOW_MS, unseenPages, withSeen } from "./page-news";
import type { PageEntry } from "./treehouse-pages";

const NOW = Date.parse("2030-01-10T00:00:00Z");

function page(id: string, updated: string): PageEntry {
  return { page: id, title: id, files: 1, bytes: 1, created: updated, updated };
}

describe("page news", () => {
  const fresh = page("pg_new", "2030-01-09T00:00:00Z");
  const old = page("pg_old", new Date(NOW - NEWS_WINDOW_MS).toISOString());

  it("is a page not looked at, from the last week", () => {
    expect(unseenPages([fresh, old], {}, NOW)).toEqual([fresh]);
    expect(unseenPages([fresh], withSeen({}, [fresh]), NOW)).toEqual([]);
  });

  it("is news again once the page is replaced", () => {
    const replaced = page("pg_new", "2030-01-09T12:00:00Z");

    expect(unseenPages([replaced], withSeen({}, [fresh]), NOW)).toEqual([replaced]);
  });
});
