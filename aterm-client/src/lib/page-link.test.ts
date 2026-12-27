// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { dropPage, keepPage, keptPage, pageFromLocation, pageId, pagePath } from "./page-link";

const PAGE = "pg_abcdefghijklmnopqrst";

describe("a page link", () => {
  it("names a page only by an id the pages service could mint", () => {
    expect(pageFromLocation(`?page=${PAGE}`)).toBe(PAGE);
    expect(pageFromLocation("?page=../../x")).toBeNull();
    expect(pageFromLocation("?seat=s")).toBeNull();
    expect(pageId(7)).toBeNull();
  });

  it("names a page by its own path, with or without a slug or a base", () => {
    expect(pageFromLocation("", `/p/${PAGE}`)).toBe(PAGE);
    expect(pageFromLocation("", `/aterm/p/${PAGE}/income-plan`)).toBe(PAGE);
    expect(pageFromLocation("", `/p/${PAGE}/`)).toBe(PAGE);
    expect(pageFromLocation("", "/p/pg_short")).toBeNull();
    expect(pageFromLocation("", `/x/${PAGE}`)).toBeNull();
    expect(pageFromLocation("", `/p/${PAGE}extra`)).toBeNull();
    expect(pagePath("/aterm/", PAGE)).toBe(`/aterm/p/${PAGE}`);
  });

  it("holds the page across a redirect until it is dropped", () => {
    keepPage(PAGE);
    expect(sessionStorage.getItem("treehouse.openPage.v1")).toBe(PAGE);
    expect(keptPage()).toBe(PAGE);
    dropPage();
    expect(keptPage()).toBeNull();
  });
});
