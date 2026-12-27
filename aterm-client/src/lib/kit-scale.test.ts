import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

// The controls take the core kit scale, read from the pinned manifest (COI-5575).
// check-kit-tokens runs the same drift check at commit time.
const read = (name: string) => readFileSync(new URL(`../brand/${name}`, import.meta.url), "utf8");
const manifest = JSON.parse(read("kit-manifest.json")) as { tokens: Record<string, string> };
const css = read("controls.css").replace(/\/\*[\s\S]*?\*\//g, "");
const root = /:root\s*\{([^{}]*)\}/.exec(css)![1]!;
const rest = css.replace(/:root\s*\{[^{}]*\}/, "");

const SPACE = ["gap", "padding", "padding-right", "margin"];
const px = (value: string) => [...value.matchAll(/(?<![\w.-])(\d+(?:\.\d+)?)px/g)].map((m) => `${m[1]}px`);
const literals = (props: string[]) =>
  [...rest.matchAll(/(?<![\w-])([a-z-]+)\s*:\s*([^;{}]+)/g)].filter(([, prop]) => props.includes(prop!)).flatMap(([, , value]) => px(value!));
const scale = (prefix: string) => Object.entries(manifest.tokens).filter(([name]) => name.startsWith(prefix)).map(([, value]) => value);

describe("controls.css on the core kit scale (COI-5575)", () => {
  it("vendors only kit tokens whose values are the manifest's", () => {
    const vendored = [...root.matchAll(/(--k-[\w-]+)\s*:\s*([^;]+);/g)].map(([, name, value]) => [name!, value!.trim()]);
    expect(vendored.length).toBeGreaterThan(0);
    expect(vendored.filter(([name, value]) => manifest.tokens[name!] !== value)).toEqual([]);
  });

  it("writes no space on the scale as a literal, so it reads the token", () => {
    expect(literals(SPACE).filter((value) => scale("--k-s-").includes(value))).toEqual([]);
    expect(literals(["border-radius"]).filter((value) => scale("--k-r-").includes(value))).toEqual([]);
  });

  // Space, in px, that has no step on the scale. A new entry here is a gap in the kit
  // to take upstream, so the list only shrinks.
  const OFF_SCALE_SPACE = ["2px", "6px", "10px", "14px", "18px", "40px"];
  it("holds no off-scale space beyond the listed gaps", () => {
    expect([...new Set(literals(SPACE))].filter((value) => !OFF_SCALE_SPACE.includes(value))).toEqual([]);
  });
});
