import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { mixHex } from "./brand";
import { tokenMaps } from "./brand-sheet";

// The controls' pairs are read from controls.css and the tokens from app.css, so a retune
// of either is checked and nothing here restates a colour (COI-5276).
const controls = readFileSync(new URL("../brand/controls.css", import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\//g, "");
const maps = tokenMaps(readFileSync(new URL("../app.css", import.meta.url), "utf8"));
// An app.css token may name a kit colour step, which controls.css holds (COI-1104).
const kit = Object.fromEntries([...controls.matchAll(/(--k-[\w-]+)\s*:\s*(#[0-9a-fA-F]{6})\s*;/g)].map(([, name, hex]) => [name!, hex!]));
const themes = [
  { name: "dark", tokens: { ...kit, ...maps.dark } },
  { name: "light", tokens: { ...kit, ...maps.light } },
];

const channel = (c: number) => (c / 255 <= 0.03928 ? c / 255 / 12.92 : ((c / 255 + 0.055) / 1.055) ** 2.4);
const luminance = (hex: string) => {
  const [r, g, b] = [1, 3, 5].map((at) => channel(parseInt(hex.slice(at, at + 2), 16)));
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
};
const contrast = (a: string, b: string) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi! + 0.05) / (lo! + 0.05);
};

/** A value as #rrggbb, following var() through the tokens. */
function hexOf(value: string, tokens: Record<string, string>): string {
  let text = value.trim();
  for (let hops = 0; hops < 8 && text.startsWith("var("); hops++) text = tokens[/var\((--[\w-]+)\)/.exec(text)![1]!] ?? "";
  if (!/^#[0-9a-f]{6}$/i.test(text)) throw new Error(`${value} does not resolve to #rrggbb`);
  return text.toLowerCase();
}

interface Rule {
  selector: string;
  vars: Record<string, string>;
  body: string;
}
const rules: Rule[] = [...controls.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(([, selector, body]) => ({
  selector: selector!.trim(),
  body: body!,
  vars: Object.fromEntries([...body!.matchAll(/(--btn-[\w-]+)\s*:\s*([^;]+);/g)].map(([, name, value]) => [name!, value!.trim()])),
}));
const base = rules.find((rule) => rule.selector === ":is(.th-button, .button)")!;
const buttonRules = rules.filter((rule) => rule.vars["--btn-bg"] !== undefined);
// A quiet button has no fill, so its ink must read on every step it can sit on.
const GROUNDS = ["--ground", "--surface", "--terminal", "--raised", "--frame"];

describe.each(themes)("the $name controls read at WCAG AA (COI-5276)", ({ tokens }) => {
  it("finds the button variants, so the check is not empty", () => {
    expect(buttonRules.length).toBeGreaterThanOrEqual(5);
  });
  it.each(buttonRules.map((rule) => [rule.selector, rule] as const))("%s: its ink reads on each of its states at 4.5:1", (_selector, rule) => {
    const own = { ...base.vars, ...rule.vars };
    const disabled = rule.selector.includes(":disabled");
    const fills = [["rest", own["--btn-bg"]!, own["--btn-fg"]!]];
    if (!disabled) {
      const hoverInk = own["--btn-fg-hover"] ?? own["--btn-fg"]!;
      fills.push(["hover", own["--btn-bg-hover"]!, hoverInk], ["active", own["--btn-bg-active"]!, hoverInk]);
    }
    for (const [state, fill, ink] of fills) {
      const under = fill === "transparent" ? GROUNDS.map((ground) => hexOf(`var(${ground})`, tokens)) : [hexOf(fill!, tokens)];
      for (const ground of under) expect(contrast(hexOf(ink!, tokens), ground), `${state} ${ink} on ${fill}`).toBeGreaterThanOrEqual(4.5);
    }
  });
  it("draws a field's edge and a focus ring at 3:1 against the field and what it sits on", () => {
    for (const edge of ["--field-line", "--brand"]) {
      for (const against of ["--field", "--ground", "--surface"]) {
        expect(contrast(hexOf(`var(${edge})`, tokens), hexOf(`var(${against})`, tokens)), `${edge} on ${against}`).toBeGreaterThanOrEqual(3);
      }
    }
  });
  it("reads field text and its placeholder on the field at 4.5:1", () => {
    for (const ink of ["--text", "--muted"]) expect(contrast(hexOf(`var(${ink})`, tokens), hexOf("var(--field)", tokens))).toBeGreaterThanOrEqual(4.5);
  });
  it("reads text on every tinted fill the sheet mixes", () => {
    const mixes = [...controls.matchAll(/color-mix\(in srgb, var\((--[\w-]+)\) (\d+)%, var\((--[\w-]+)\)\)/g)];
    expect(mixes.length).toBeGreaterThan(0);
    for (const [, top, share, under] of mixes) {
      const fill = mixHex(hexOf(`var(${top})`, tokens), hexOf(`var(${under})`, tokens), Number(share) / 100);
      for (const ink of ["--text", "--text-soft", "--brand-text"]) expect(contrast(hexOf(`var(${ink})`, tokens), fill), `${ink} on ${top} ${share}% over ${under}`).toBeGreaterThanOrEqual(4.5);
    }
  });
});

describe("the touch targets", () => {
  const minimum = (selector: string, property: string) => {
    const rule = rules.find((each) => each.selector === selector)!;
    return Number(new RegExp(`${property}:\\s*(\\d+)px`).exec(rule.body)?.[1]);
  };
  it.each([
    [":is(.th-button, .button)", "min-height"],
    [":is(.th-icon-button, .icon-button)", "height"],
    [":is(.th-icon-button, .icon-button)", "width"],
    [":is(.th-input, .th-textarea, .th-select)", "min-height"],
    [".th-option", "min-height"],
  ])("%s is 44px or more on %s", (selector, property) => {
    expect(minimum(selector, property)).toBeGreaterThanOrEqual(44);
  });
});

describe("one version of each control (COI-5418)", () => {
  // A kit token reads as the px its :root declares.
  const kit = Object.fromEntries([...controls.matchAll(/(--k-[\w-]+)\s*:\s*([^;]+);/g)].map(([, name, value]) => [name!, value!.trim()]));
  const inPx = (body: string) =>
    body
      .replace(/var\((--k-[\w-]+)\)/g, (_, name: string) => kit[name] ?? "")
      .replace(/(\d+(?:\.\d+)?)rem/g, (_, rem: string) => `${Number(rem) * 16}px`);
  const rule = (selector: string) => inPx(rules.find((each) => each.selector === selector)!.body);
  const radius = (selector: string) => /border-radius:\s*(\d+)px/.exec(rule(selector))?.[1];
  it("has no second button size", () => {
    expect(controls).not.toMatch(/th-button--(sm|lg)/);
  });
  it("gives buttons, fields and option rows one corner, and cards and empty states another", () => {
    const boxes = [":is(.th-button, .button)", ":is(.th-input, .th-textarea, .th-select)", ".th-option"].map(radius);
    expect(new Set(boxes).size, `radii ${boxes}`).toBe(1);
    const panels = [".th-card", ".th-empty"].map(radius);
    expect(new Set(panels).size, `radii ${panels}`).toBe(1);
    expect(Number(panels[0])).toBeGreaterThan(Number(boxes[0]));
  });
  it("has one heading scale, with a large and a small step off the page heading", () => {
    const size = (selector: string) => Number(/font(?:-size)?:\s*(?:\d+\s+)?(\d+)px/.exec(rule(selector))?.[1]);
    expect(size(".th-heading--lg")).toBeGreaterThan(size(".th-heading"));
    expect(size(".th-heading--sm")).toBeLessThan(size(".th-heading"));
    expect(size(".th-heading--sm")).toBe(size(".th-card__title"));
  });
  it("carries the footer and empty state the pages reach for", () => {
    expect(rule(".th-footer")).toMatch(/border-top:\s*2px solid/);
    expect(rule(".th-empty")).toMatch(/border:\s*1px dashed/);
  });
});
