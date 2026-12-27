import { describe, expect, it } from "vitest";
import { pageDocument } from "./artifact-pages";
import { LINK_SCRIPT, linkFrom, withLinkScript } from "./page-links";
import { bridgedDocument } from "./page-bridge";

describe("the address a frame asks to open", () => {
  it("takes an http or https address and returns it normalised", () => {
    expect(linkFrom({ treehouse: "open-link", url: "https://linear.app/coilyco/issue/COI-5431" })).toBe("https://linear.app/coilyco/issue/COI-5431");
    expect(linkFrom({ treehouse: "open-link", url: "http://example.com" })).toBe("http://example.com/");
  });

  it("drops any other scheme, a relative address, a long one, and any other message", () => {
    for (const url of ["javascript:alert(1)", "mailto:a@b.c", "file:///etc/passwd", "data:text/html,x", "/relative", "https://x.test/" + "a".repeat(2100)]) {
      expect(linkFrom({ treehouse: "open-link", url }), url).toBeNull();
    }
    expect(linkFrom({ treehouse: "selection", url: "https://x.test" })).toBeNull();
    expect(linkFrom({ treehouse: "open-link", url: 5 })).toBeNull();
    expect(linkFrom(null)).toBeNull();
    expect(linkFrom("https://x.test")).toBeNull();
  });
});

describe("the page the client frames", () => {
  it("carries the click reporter after its policy, in a plain page and a bridged one", () => {
    const html = "<!doctype html><html><head><title>T</title></head><body><a href='https://linear.app'>x</a></body></html>";
    for (const doc of [pageDocument(html), bridgedDocument(html, { id: "pg_abcdefghijklmnopqrst", title: "T" })]) {
      expect(doc).toContain(LINK_SCRIPT);
      expect(doc.indexOf("Content-Security-Policy")).toBeLessThan(doc.indexOf(LINK_SCRIPT));
      expect(doc.indexOf(LINK_SCRIPT)).toBeLessThan(doc.indexOf("<title>"));
    }
  });

  it("leaves a document with no policy as it was", () => {
    expect(withLinkScript("<p>x</p>")).toBe("<p>x</p>");
  });

  it("has no character that nginx or its template step would read as its own", () => {
    expect(LINK_SCRIPT).not.toMatch(/['$\n]/);
  });
});
