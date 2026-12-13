// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { dropPage, keepPage, keptPage, pageFromLocation, pageId } from "./page-link";

const PAGE = "pg_abcdefghijklmnopqrst";

describe("a page link", () => {
  it("names a page only by an id the pages service could mint", () => {
    expect(pageFromLocation(`?page=${PAGE}`)).toBe(PAGE);
    expect(pageFromLocation("?page=../../x")).toBeNull();
    expect(pageFromLocation("?seat=s")).toBeNull();
    expect(pageId(7)).toBeNull();
  });

  it("holds the page across a redirect until it is dropped", () => {
    keepPage(PAGE);
    expect(sessionStorage.getItem("treehouse.openPage.v1")).toBe(PAGE);
    expect(keptPage()).toBe(PAGE);
    dropPage();
    expect(keptPage()).toBeNull();
  });
});
