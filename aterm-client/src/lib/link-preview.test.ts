import { describe, expect, it } from "vitest";
import { cardWords, decodePreview, isStockCard, pageAddress, pageAddresses, previewUrls, PREVIEW_MAX } from "./link-preview";

const PAGE = "pg_na46knbsq4tovobkcia2";
const DAEMON = "dmn_abcdefghij0123";

describe("previewUrls", () => {
  it("takes https addresses, bare or labelled, once each and in order", () => {
    expect(previewUrls("See https://a.example/x and [the other](https://b.example/y), then https://a.example/x.")).toEqual(["https://a.example/x", "https://b.example/y"]);
  });
  it("leaves code, plain http and an address that carries a sign-in", () => {
    expect(previewUrls("`https://a.example` http://b.example https://user:pw@c.example\n\n```\nhttps://d.example\n```")).toEqual([]);
  });
  it("leaves an address that already has a ref row", () => {
    const patterns = [{ source: "tracker", pattern: "https://tracker\\.example/issue/ABC-\\d+" }];
    expect(previewUrls("https://tracker.example/issue/ABC-1 https://a.example", patterns)).toEqual(["https://a.example"]);
  });
  it(`stops at ${PREVIEW_MAX}, a bound on the daemon's fetches`, () => {
    const many = Array.from({ length: PREVIEW_MAX + 3 }, (_, n) => `https://a${n}.example`).join(" ");
    expect(previewUrls(many)).toHaveLength(PREVIEW_MAX);
  });
  it("takes a bare address in a sentence, a list and a quote, never one in code", () => {
    expect(previewUrls("- one https://a.example/1\n\n> two https://b.example/2 (and `https://c.example`).")).toEqual(["https://a.example/1", "https://b.example/2"]);
  });
  it("leaves a page address to the local card, never the daemon", () => {
    expect(previewUrls(`https://app.example/?page=${PAGE} https://a.example`)).toEqual(["https://a.example"]);
  });
});

describe("isStockCard", () => {
  const card = (url: string, title: string) => isStockCard({ url, title, state: "ok" });
  it("is claude.ai's one card for every artifact, and nothing else", () => {
    expect(card("https://claude.ai/artifact/abc", "Claude Artifact")).toBe(true);
    expect(card("https://claude.ai/artifact/abc", "Release plan")).toBe(false);
    expect(card("https://pages.example/post", "Claude Artifact")).toBe(false);
  });
});

describe("pageAddress", () => {
  it("reads the page and the machine from the address the client builds", () => {
    expect(pageAddress(`https://app.example/?page=${PAGE}&host=${DAEMON}`)).toEqual({ href: `https://app.example/?page=${PAGE}&host=${DAEMON}`, page: PAGE, host: DAEMON });
    expect(pageAddress(`http://127.0.0.1:7777/?page=${PAGE}`)?.host).toBeNull();
  });
  it("is named by its own path", () => {
    expect(pageAddress(`https://app.example/p/${PAGE}`)).toEqual({ href: `https://app.example/p/${PAGE}`, page: PAGE, host: null });
    expect(pageAddress(`https://app.example/p/${PAGE}/a-title`)?.page).toBe(PAGE);
    expect(previewUrls(`https://app.example/p/${PAGE} https://a.example`)).toEqual(["https://a.example"]);
  });

  it.each(["https://app.example/?page=pg_short", "https://app.example/?page=x", "https://app.example/", "ftp://app.example/?page=" + PAGE, "not a url"])("is not a page: %s", (href) => {
    expect(pageAddress(href)).toBeNull();
  });
  it("drops a machine id that is not one", () => {
    expect(pageAddress(`https://app.example/?page=${PAGE}&host=nope`)?.host).toBeNull();
  });
});

describe("pageAddresses", () => {
  it("finds each page once, bare or labelled, and not one in code", () => {
    const a = `https://app.example/?page=${PAGE}`;
    expect(pageAddresses(`See ${a} and [it again](${a}), and \`${a.replace("na46", "zz46")}\`.`).map((each) => each.page)).toEqual([PAGE]);
  });
});

describe("decodePreview", () => {
  const url = "https://a.example/";
  it("builds a data address from a picture's bytes", () => {
    expect(decodePreview(url, { state: "ok", title: "A", image: { type: "image/png", data: "iVBORw0=" } }).image).toBe("data:image/png;base64,iVBORw0=");
  });
  it.each([
    { type: "image/svg+xml", data: "PHN2Zz4=" },
    { type: "image/png", data: "https://tracker.example/pixel.png" },
    "https://tracker.example/pixel.png",
  ])("draws no picture it would have to fetch or run: %j", (image) => {
    expect(decodePreview(url, { state: "ok", title: "A", image }).image).toBeUndefined();
  });
  it("reads an odd answer as no answer", () => {
    expect(decodePreview(url, undefined)).toEqual({ url, state: "unavailable" });
  });
});

describe("cardWords", () => {
  const card = { url: "https://a.example/x", state: "ok" as const, title: "A title", description: "About it.", site: "Site" };
  it("spells out the site name and the description on a wide card", () => {
    expect(cardWords(card, "a.example", false)).toEqual({ site: "Site // a.example", title: "A title", about: "About it." });
  });
  it("keeps only the title and the real host on a compact card", () => {
    expect(cardWords(card, "a.example", true)).toEqual({ site: "a.example", title: "A title" });
  });
  it("shows the host alone when a wide card has no site name or description", () => {
    expect(cardWords({ ...card, site: undefined, description: "" }, "a.example", false)).toEqual({ site: "a.example", title: "A title", about: undefined });
  });
});
