import { describe, expect, it } from "vitest";
import { parseInsets, startNativeInsets } from "./insets";

describe("the Android app's insets (COI-3907)", () => {
  it("reads four sides in CSS pixels and refuses anything else", () => {
    expect(parseInsets("24,0,48,0")).toEqual({ top: 24, right: 0, bottom: 48, left: 0 });
    expect(parseInsets("24.5,0,0,0")?.top).toBe(24.5);
    for (const bad of [null, "", "1,2,3", "a,0,0,0", "-1,0,0,0", 7]) expect(parseInsets(bad)).toBeNull();
  });

  it("sets the safe-area tokens from the bridge, and again when the app says they changed", () => {
    let raw = "32,0,20,0";
    const style = new Map<string, string>();
    const win = {
      TreehouseInsets: { get: () => raw },
      document: { documentElement: { style: { setProperty: (key: string, value: string) => style.set(key, value) } } },
    } as unknown as Window & { __treehouseInsets?: () => void };
    startNativeInsets(win);
    expect(style.get("--safe-top")).toBe("32px");
    expect(style.get("--safe-bottom")).toBe("20px");
    raw = "0,0,0,0";
    win.__treehouseInsets?.();
    expect(style.get("--safe-top")).toBe("0px");
  });

  it("leaves a browser on env() when there is no bridge", () => {
    const set: string[] = [];
    const win = { document: { documentElement: { style: { setProperty: (key: string) => set.push(key) } } } } as unknown as Window;
    startNativeInsets(win);
    expect(set).toEqual([]);
  });
});
