import { describe, expect, it } from "vitest";
import { decodePreview, previewUrls, PREVIEW_MAX } from "./link-preview";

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
  it(`stops at ${PREVIEW_MAX}`, () => {
    expect(previewUrls("https://a.example https://b.example https://c.example https://d.example")).toHaveLength(PREVIEW_MAX);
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
