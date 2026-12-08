import { readdirSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

// An Android WebView reports no inset under its gesture bar, so taps there miss.
const root = new URL("../", import.meta.url);
const files = readdirSync(root, { recursive: true, encoding: "utf8" }).filter((path) => /\.(svelte|css)$/.test(path) && path !== "app.css");

describe("bottom clearance", () => {
  it("routes every bottom inset through --bottom-clear", () => {
    const raw = files.filter((path) => readFileSync(new URL(path, root), "utf8").match(/safe-area-inset-bottom|--safe-bottom\b/));
    expect(raw).toEqual([]);
  });

  // The Android app sets --safe-*, as its WebView can report no inset (COI-3907).
  it("reads every inset through the --safe-* tokens", () => {
    const raw = files.filter((path) => readFileSync(new URL(path, root), "utf8").includes("env(safe-area-inset-"));
    expect(raw).toEqual([]);
  });

  // A tab or a phone with no cutout reports no top inset either (COI-4138).
  it("keeps a top floor for a held screen in app.css", () => {
    expect(readFileSync(new URL("app.css", root), "utf8")).toMatch(/--top-clear: max\(calc\(var\(--safe-top\) \+ var\(--stamp-row\)\), \d+px\)/);
  });

  it("keeps the token's floor in app.css", () => {
    expect(readFileSync(new URL("app.css", root), "utf8")).toMatch(/--safe-bottom: env\(safe-area-inset-bottom, 0px\);[\s\S]*--bottom-clear: max\(var\(--safe-bottom\), \d+px\)/);
  });
});
