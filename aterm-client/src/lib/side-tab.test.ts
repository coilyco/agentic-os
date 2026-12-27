import { describe, expect, it } from "vitest";
import { defaultSideTab, loadOverrides, parseOverrides, sideTabFor, storeOverride } from "./side-tab";

function memory(initial: Record<string, string> = {}) {
  const data = new Map(Object.entries(initial));
  return { getItem: (key: string) => data.get(key) ?? null, setItem: (key: string, value: string) => void data.set(key, value) };
}

describe("defaultSideTab", () => {
  it("opens the tab the host names for the role", () => {
    expect(defaultSideTab("terminal", { browser: true, views: true })).toBe("terminal");
    expect(defaultSideTab("views", { browser: true, views: false })).toBe("views");
    expect(defaultSideTab("browser")).toBe("browser");
  });

  it("opens the browser only while there is a page in it", () => {
    expect(defaultSideTab("browser", { browser: false, views: false })).toBe("terminal");
    expect(defaultSideTab("browser", { browser: false, views: true })).toBe("views");
  });

  it("opens on the views it has, else the terminal, when the host names nothing", () => {
    expect(defaultSideTab(undefined)).toBe("terminal");
    expect(defaultSideTab(undefined, { browser: false, views: true })).toBe("views");
  });

  it("falls back for a tab this client does not have, such as messages", () => {
    expect(defaultSideTab("messages", { browser: true, views: true })).toBe("views");
    expect(defaultSideTab("", { browser: true, views: false })).toBe("terminal");
  });
});

describe("side tab override", () => {
  it("wins over the role default, and only for the role it was set on", () => {
    const senior = { slug: "sysadmin-senior", opensOn: "terminal" };
    const access = { slug: "sysadmin-access", opensOn: "terminal" };
    expect(sideTabFor(senior, { "sysadmin-senior": "views" })).toBe("views");
    expect(sideTabFor(access, { "sysadmin-senior": "views" })).toBe("terminal");
  });

  it("is remembered across a reload, one role at a time", () => {
    const storage = memory();
    storeOverride("frontend-eng", "terminal", storage);
    storeOverride("sysadmin-senior", "views", storage);
    expect(loadOverrides(storage)).toEqual({ "frontend-eng": "terminal", "sysadmin-senior": "views" });
  });

  it("replaces an earlier pick for the same role", () => {
    const storage = memory();
    storeOverride("frontend-eng", "terminal", storage);
    storeOverride("frontend-eng", "views", storage);
    expect(loadOverrides(storage)).toEqual({ "frontend-eng": "views" });
  });

  it("falls back to the defaults when storage is empty, missing, or throws", () => {
    expect(loadOverrides(memory())).toEqual({});
    expect(loadOverrides({ getItem: () => { throw new Error("blocked"); } })).toEqual({});
    expect(() => storeOverride("frontend-eng", "terminal", { getItem: () => null, setItem: () => { throw new Error("full"); } })).not.toThrow();
  });
});

describe("parseOverrides", () => {
  it("drops tabs this client does not know, such as one a later build wrote", () => {
    expect(parseOverrides(JSON.stringify({ a: "terminal", b: "sidebar", c: 3, d: null, e: "messages" }))).toEqual({ a: "terminal" });
  });

  it("returns nothing for text that is not an object", () => {
    for (const raw of ["not json", "[]", "7", "null", ""]) expect(parseOverrides(raw)).toEqual({});
  });
});
