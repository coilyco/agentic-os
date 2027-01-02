import { describe, expect, it } from "vitest";
import { pageDocument } from "./artifact-pages";
import { bridgedDocument } from "./page-bridge";
import { matchingRefs } from "./link-refs";
import { MAX_REFS, REFS_SCRIPT, refsFrom, refsReply, withRefsScript } from "./page-refs";

const LINEAR = [{ source: "linear", pattern: "\\bCOI-\\d+\\b" }];

describe("the page the client frames", () => {
  it("carries the ref hydrator after its policy, in a plain page and a bridged one", () => {
    const html = "<!doctype html><html><head><title>T</title></head><body>COI-326</body></html>";
    for (const doc of [pageDocument(html), bridgedDocument(html, { id: "pg_abcdefghijklmnopqrst", title: "T" })]) {
      expect(doc).toContain(REFS_SCRIPT);
      expect(doc.indexOf("Content-Security-Policy")).toBeLessThan(doc.indexOf(REFS_SCRIPT));
      expect(doc.indexOf(REFS_SCRIPT)).toBeLessThan(doc.indexOf("<title>"));
    }
  });

  it("leaves a document with no policy as it was", () => {
    expect(withRefsScript("<p>COI-326</p>")).toBe("<p>COI-326</p>");
  });

  it("has no character that nginx or its template step would read as its own", () => {
    expect(REFS_SCRIPT).not.toMatch(/['$\n]/);
  });
});

describe("the refs a frame asked about", () => {
  it("keeps the words shaped like a ref, once each", () => {
    expect(refsFrom({ treehouse: "refs", refs: ["COI-326", "COI-326", "ABC-1"] })).toEqual(["COI-326", "ABC-1"]);
  });

  it("drops a word of any other shape, a long list's tail, and any other message", () => {
    expect(refsFrom({ treehouse: "refs", refs: ["coi-1", "COI-", "../../x", "COI-1234567", 5, null, "A-1"] })).toBeNull();
    const many = Array.from({ length: MAX_REFS + 20 }, (_, n) => `COI-${n + 1}`);
    expect(refsFrom({ treehouse: "refs", refs: many })).toHaveLength(MAX_REFS);
    expect(refsFrom({ treehouse: "open-link", refs: ["COI-1"] })).toBeNull();
    expect(refsFrom({ treehouse: "refs", refs: "COI-1" })).toBeNull();
    expect(refsFrom(null)).toBeNull();
    expect(refsFrom("COI-1")).toBeNull();
  });
});

describe("the words a host's patterns read as refs", () => {
  it("keeps a word the pattern spans whole and no other", () => {
    expect(matchingRefs(["COI-326", "ABC-1", "XCOI-326", "COI-326x"], LINEAR)).toEqual(["COI-326"]);
    expect(matchingRefs(["COI-326"], [])).toEqual([]);
  });
});

describe("what goes back to the frame", () => {
  const ok = { ref: "COI-326", source: "linear", state: "ok" as const, url: "https://linear.app/coilyco/issue/COI-326", title: "Ansible cannot converge", status: { name: "Backlog", type: "backlog" } };

  it("sends the title, status and https address of an answered ref", () => {
    expect(refsReply([ok])).toEqual({ treehouse: "refs-resolved", links: [{ ref: "COI-326", url: ok.url, title: ok.title, status: "Backlog" }] });
  });

  it("sends nothing for a ref the connector did not answer, or one without an https address", () => {
    const links = [
      { ...ok, ref: "COI-1", state: "not_found" as const },
      { ...ok, ref: "COI-2", state: "unavailable" as const },
      { ...ok, ref: "COI-3", url: "http://linear.app/x" },
      { ...ok, ref: "COI-4", url: "javascript:alert(1)" },
      { ...ok, ref: "COI-5", title: undefined },
    ];
    expect(refsReply(links).links).toEqual([]);
  });
});
