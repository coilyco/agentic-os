import { readdirSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

// One version of each control (COI-5418). A component that restyles a plain button or
// field with its own radius, type or padding is a second variant, so it fails here.
const root = new URL("../", import.meta.url);
const walk = (dir: URL): URL[] =>
  readdirSync(dir, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory() ? walk(new URL(`${entry.name}/`, dir)) : entry.name.endsWith(".svelte") ? [new URL(entry.name, dir)] : [],
  );
const sources = walk(root).map((url) => ({ name: url.pathname.split("/src/")[1]!, text: readFileSync(url, "utf8") }));
const styles = (text: string) => [...text.matchAll(/<style>([\s\S]*?)<\/style>/g)].map((m) => m[1]!.replace(/\/\*[\s\S]*?\*\//g, "")).join("\n");

// Not kit controls: a segmented control, a switch's hidden input, a chip.
const OWN = [
  /\.stops\b/, // the Settings segmented control
  /\.tab\b/, /\.chip\b/, /\.badge\b/, // pills, not buttons
  /^input$|input:checked|input:focus/, // a switch's visually hidden checkbox
  /\.track\b/, /\.size\b/, /\.menu\b/, /\.names\b/, // menu rows, switch tracks, the terminal size steps
  /\.chip-remove|\.add-image|\.peek\b|\.view\b|\.toggle|\.handle|\.rail|\.avatar|\.fold-toggle|\.home\b|\.tool\b|\.hit\b|\.page\b|\.side\b|\.quiet|\.open-search|\.stale\b|\.jump/,
  /^textarea$|^\.composer/, // the composer, whose box grows with the draft
];
const CONTROL = /(^|[\s>+~,])(button|\.button|input|textarea|select)(\[[^\]]*\]|:[\w-]+(\([^)]*\))?)*$/;
const METRICS = /(^|[;\s])(border-radius|font-size|font|font-weight|padding|min-height)\s*:/;

describe("a component restyles no kit control", () => {
  const offenders = sources.flatMap(({ name, text }) =>
    [...styles(text).matchAll(/([^{}]+)\{([^{}]*)\}/g)]
      .map(([, selector, body]) => ({ name, selector: selector!.trim().replace(/\s+/g, " "), body: body! }))
      .filter(({ selector }) => selector.split(",").some((part) => CONTROL.test(part.trim()) && !OWN.some((own) => own.test(part.trim()))))
      .filter(({ body }) => METRICS.test(body))
      .map(({ name, selector }) => `${name}: ${selector}`),
  );
  it("sets no radius, type, padding or height on a plain button, input, textarea or select", () => {
    expect(offenders).toEqual([]);
  });
});
