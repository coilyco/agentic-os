import { describe, expect, it } from "vitest";
import { brandedDocument, brandSheet, tokenMaps, tokenSheet } from "./brand-sheet";

const FIXTURE = `
:root {
  /* a comment, with a colon: and a semicolon; */
  --ground: #111111;
  --brand: #22cc66;
  --ansi-red: #ee0000;
  --safe-top: env(safe-area-inset-top, 0px);
  --font-body: "IBM Plex Sans", system-ui, sans-serif;
  color-scheme: dark;
}
:root[data-theme="light"] {
  --ground: #f0f0f0;
  --ansi-red: #aa0000;
  color-scheme: light;
}
`;

describe("tokenMaps", () => {
  it("keeps colours and fonts, and drops the shell's own tokens", () => {
    const { dark } = tokenMaps(FIXTURE);
    expect(dark).toEqual({ "--ground": "#111111", "--brand": "#22cc66", "--font-body": '"IBM Plex Sans", system-ui, sans-serif', "color-scheme": "dark" });
  });
  it("lays the light tokens over the dark ones", () => {
    const { light } = tokenMaps(FIXTURE);
    expect(light["--ground"]).toBe("#f0f0f0");
    expect(light["--brand"]).toBe("#22cc66");
  });
  it("gives nothing for a file with no blocks", () => expect(tokenMaps("a { color: red; }")).toEqual({ dark: {}, light: {} }));
});

describe("tokenSheet", () => {
  it("writes the dark block, then only what the light theme changes", () => {
    const sheet = tokenSheet(FIXTURE);
    expect(sheet).toContain(":root{--ground:#111111;--brand:#22cc66;");
    expect(sheet).toContain(':root[data-theme="light"]{--ground:#f0f0f0;color-scheme:light}');
    expect(sheet).not.toContain("--ansi-red");
    expect(sheet).not.toContain("--safe-top");
  });
});

describe("brandedDocument", () => {
  const policy = '<meta http-equiv="Content-Security-Policy" content="x">';
  const sheet = brandSheet(FIXTURE, ".th-button{}");

  it("puts the sheet right after the policy and ahead of the page's own style", () => {
    const doc = brandedDocument(`<html><head>${policy}<style>p{}</style></head></html>`, sheet, "dark");
    expect(doc.indexOf(policy)).toBeLessThan(doc.indexOf("<style data-th-brand>"));
    expect(doc.indexOf("<style data-th-brand>")).toBeLessThan(doc.indexOf("<style>p{}"));
  });
  it("marks the light theme on the root, once", () => {
    expect(brandedDocument(`<html lang="en"><head>${policy}</head>`, sheet, "light")).toContain('<html data-theme="light" lang="en">');
    expect(brandedDocument(`<html data-theme="dark"><head>${policy}</head>`, sheet, "light")).toContain('<html data-theme="dark">');
  });
  it("leaves a document with no policy alone, so nothing is added to a page the frame would refuse", () => {
    expect(brandedDocument("<p>x</p>", sheet, "dark")).toBe("<p>x</p>");
  });
});
